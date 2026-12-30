// Package headless runs one VirusAI hunt without the desktop shell
// (specs/022-headless-ci).
//
// The headless entry point is a front end, not a second engine: it parses the
// declared scope, refuses before any request when that declaration is missing
// or does not hold together, and then drives the same engine entry point the
// desktop app drives. Nothing here widens scope or skips a gate - FR-006 and
// FR-007 make a second hunt loop or a bypass flag a defect, not a design
// choice.
package headless

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"strings"

	"github.com/abdelrhmansilem/virusai/db"
	"gopkg.in/yaml.v3"
)

// ExitNoScope is the refusal code (FR-004): the run never started because the
// scope file was missing, unreadable, or did not declare what FR-001 requires.
// It sits above the four run outcomes on purpose - a pipeline that fed the run a
// bad declaration has a different problem from one whose run failed, and a
// single "error" code would make the two indistinguishable in a job log.
const ExitNoScope = 4

// Requirement names the clause a refused scope file failed to meet, so the
// message says which requirement to satisfy rather than only what is wrong.
const (
	// ReqScopeFile is FR-001's first half: a run needs a declared scope.
	ReqScopeFile = "FR-001 (scope file)"
	// ReqTargetList is FR-001's second half: a scope with nothing to hunt is
	// not a declaration of anything.
	ReqTargetList = "FR-001 (target list)"
)

// Refusal is a scope declaration the engine will not run against. It is
// returned before any target is touched, and the CLI maps it to ExitNoScope.
type Refusal struct {
	Requirement string // which clause the file failed, e.g. ReqScopeFile
	Detail      string // what was wrong, in one sentence
}

func (r *Refusal) Error() string {
	if r == nil {
		return "scope refused"
	}
	if r.Requirement == "" {
		return "scope refused: " + r.Detail
	}
	return fmt.Sprintf("scope refused (%s): %s", r.Requirement, r.Detail)
}

// refuse is the one constructor, so every refusal carries a requirement.
func refuse(requirement, format string, args ...any) *Refusal {
	return &Refusal{Requirement: requirement, Detail: fmt.Sprintf(format, args...)}
}

// Scope is one parsed scope file: what the run may analyze, what authorises it,
// and what is taken back out.
//
// Roots are held as the engine's own parsed scope entries rather than as a
// second vocabulary of strings, so a file and a company scope rule agree on
// what "example.com" means and on which networks are too broad to accept
// (db.ParseScopeLine carries those guardrails).
type Scope struct {
	Targets  []Target
	Roots    []db.ParsedScope
	Excluded []db.ParsedScope
}

// Target is one thing to hunt. Raw is the line as the file wrote it; Host is
// the name or address the engine will match against scope, so a URL target and
// a bare host target reach the same asset.
type Target struct {
	Raw  string
	Host string
}

// maxScopeFileBytes bounds what a scope file may cost to read. The file is
// small by nature (hosts and networks), and a pipeline that points the flag at
// a database dump should be told so instead of being read into memory.
const maxScopeFileBytes = 1 << 20

// scopeDocument is the file's shape. Both keys that matter are required by
// FR-001, and the exclusions are optional.
//
//	targets:
//	  - https://app.example.com
//	  - 198.51.100.10
//	scope:
//	  - example.com
//	  - 198.51.100.0/24
//	exclude:
//	  - staging.example.com
//
// YAML is parsed, and JSON is YAML's subset, so one reader accepts both without
// a second format or a second set of rules about what a host is.
type scopeDocument struct {
	Targets []string `yaml:"targets"`
	Scope   []string `yaml:"scope"`
	Exclude []string `yaml:"exclude"`
}

// LoadScopeFile reads and parses the scope file at path.
//
// An empty path is a refusal rather than a default: a run with no declared
// scope is exactly the run FR-001 exists to prevent, so there is no implicit
// "everything" to fall back to.
func LoadScopeFile(path string) (*Scope, error) {
	if strings.TrimSpace(path) == "" {
		return nil, refuse(ReqScopeFile, "no scope file was given; a run needs a declared scope file")
	}
	f, err := os.Open(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, refuse(ReqScopeFile, "scope file %s does not exist", path)
		}
		return nil, refuse(ReqScopeFile, "scope file %s could not be opened: %v", path, err)
	}
	defer f.Close()

	data, err := io.ReadAll(io.LimitReader(f, maxScopeFileBytes+1))
	if err != nil {
		return nil, refuse(ReqScopeFile, "scope file %s could not be read: %v", path, err)
	}
	if len(data) > maxScopeFileBytes {
		return nil, refuse(ReqScopeFile, "scope file %s is larger than %d bytes", path, maxScopeFileBytes)
	}
	scope, err := ParseScope(data)
	if err != nil {
		var r *Refusal
		if errors.As(err, &r) {
			r.Detail = path + ": " + r.Detail
		}
		return nil, err
	}
	return scope, nil
}

// ParseScope parses a scope declaration. Unknown keys are an error: a misspelt
// "exclude" that was silently ignored would leave a host in scope that the
// author believed they had taken out.
func ParseScope(data []byte) (*Scope, error) {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	var doc scopeDocument
	if err := dec.Decode(&doc); err != nil {
		if errors.Is(err, io.EOF) {
			return nil, refuse(ReqScopeFile, "the scope file is empty")
		}
		return nil, refuse(ReqScopeFile, "the scope file is not valid YAML or JSON: %v", err)
	}
	// A second document would be silently dropped by a single Decode, and a
	// file that says two different things is not a declaration to run against.
	var extra scopeDocument
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		return nil, refuse(ReqScopeFile, "the scope file holds more than one document")
	}

	roots, err := parseEntries("scope", doc.Scope)
	if err != nil {
		return nil, err
	}
	if len(roots) == 0 {
		return nil, refuse(ReqScopeFile, "the scope file declares no in-scope roots under \"scope\"")
	}
	excluded, err := parseEntries("exclude", doc.Exclude)
	if err != nil {
		return nil, err
	}
	targets, err := parseTargets(doc.Targets)
	if err != nil {
		return nil, err
	}
	if len(targets) == 0 {
		return nil, refuse(ReqTargetList, "the scope file declares no targets under \"targets\"")
	}

	scope := &Scope{Targets: targets, Roots: roots, Excluded: excluded}
	// A target the file does not cover is a contradiction, not a warning: the run
	// would either refuse it a moment later or, worse, touch it under a root its
	// author thought they had narrowed. Either way the file is wrong, and the
	// refusal names the target and the rule that decided (US3 scenario 1).
	if err := scope.checkTargets(); err != nil {
		return nil, err
	}
	return scope, nil
}

// checkTargets refuses the first target the declaration does not cover.
func (s *Scope) checkTargets() error {
	for _, t := range s.Targets {
		if ok, reason := s.Permits(t.Host); !ok {
			return refuse(ReqTargetList, "target %q is outside the declared scope: %s", t.Raw, reason)
		}
	}
	return nil
}

// parseEntries classifies one list of scope lines with the engine's own
// parser. Keywords and ICP values are deliberately not accepted here: a scope
// file is a statement about hosts and networks, and a line that is not one is
// more likely a typo than a keyword.
func parseEntries(field string, lines []string) ([]db.ParsedScope, error) {
	out := make([]db.ParsedScope, 0, len(lines))
	for i, line := range lines {
		entry, err := db.ParseScopeLine(line)
		if err != nil {
			return nil, refuse(ReqScopeFile, "%s[%d] %q is not a usable scope entry: %v", field, i, strings.TrimSpace(line), err)
		}
		out = append(out, entry)
	}
	return out, nil
}

// parseTargets turns each target line into the host the engine will match. A
// URL keeps its host and drops the rest, because scope is decided by host and
// path; a bare host or address is used as written.
func parseTargets(lines []string) ([]Target, error) {
	out := make([]Target, 0, len(lines))
	for i, line := range lines {
		raw := strings.TrimSpace(line)
		host, err := targetHost(raw)
		if err != nil {
			return nil, refuse(ReqTargetList, "targets[%d] %q is not a usable target: %v", i, raw, err)
		}
		if _, err := db.ParseScopeLine(host); err != nil {
			return nil, refuse(ReqTargetList, "targets[%d] %q is not a host or address: %v", i, raw, err)
		}
		out = append(out, Target{Raw: raw, Host: host})
	}
	return out, nil
}

// targetHost extracts the host from a target line, which may be a URL or a
// bare host/address.
func targetHost(raw string) (string, error) {
	if raw == "" {
		return "", errors.New("empty target")
	}
	if !strings.Contains(raw, "://") {
		return raw, nil
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", err
	}
	if u.Hostname() == "" {
		return "", fmt.Errorf("URL %q has no host", raw)
	}
	return u.Hostname(), nil
}

// Permits reports whether host is inside the declared scope, and when it is
// not, which rule decided so. Exclusions win over roots: a host an operator
// took out of scope stays out even when a root would have covered it.
func (s *Scope) Permits(host string) (bool, string) {
	if s == nil {
		return false, "no scope was declared"
	}
	h := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(host), "."))
	if h == "" {
		return false, "empty host"
	}
	for _, rule := range s.Excluded {
		if scopeEntryMatches(rule, h) {
			return false, fmt.Sprintf("%s is excluded by %q", h, rule.Raw)
		}
	}
	for _, rule := range s.Roots {
		if scopeEntryMatches(rule, h) {
			return true, ""
		}
	}
	return false, fmt.Sprintf("%s is not inside any in-scope root", h)
}

// scopeEntryMatches reports whether one parsed entry covers host. A domain
// covers itself and everything under it, on label boundaries, so
// "example.com" covers "app.example.com" but not "notexample.com". An IP or
// network covers an address inside it.
func scopeEntryMatches(rule db.ParsedScope, host string) bool {
	switch rule.Kind {
	case "domain":
		d := strings.ToLower(strings.TrimSuffix(rule.Domain, "."))
		if d == "" {
			return false
		}
		return host == d || strings.HasSuffix(host, "."+d)
	case "ip", "cidr":
		_, netw, err := net.ParseCIDR(rule.Net)
		if err != nil {
			return false
		}
		ip := net.ParseIP(host)
		return ip != nil && netw.Contains(ip)
	}
	return false
}

package headless

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestMissingScope covers FR-001's refusal: a run with no scope file, a scope
// file that is not there, and one that declares nothing usable all stop before
// the engine is built, and all name the requirement they failed.
func TestMissingScope(t *testing.T) {
	dir := t.TempDir()
	empty := filepath.Join(dir, "empty.yml")
	if err := os.WriteFile(empty, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	noRoots := filepath.Join(dir, "no-roots.yml")
	if err := os.WriteFile(noRoots, []byte("targets:\n  - app.example.com\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	noTargets := filepath.Join(dir, "no-targets.yml")
	if err := os.WriteFile(noTargets, []byte("scope:\n  - example.com\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name     string
		path     string
		wantReq  string
		wantWord string
	}{
		{"no flag", "", ReqScopeFile, "declared scope"},
		{"not there", filepath.Join(dir, "absent.yml"), ReqScopeFile, "does not exist"},
		{"empty file", empty, ReqScopeFile, "empty"},
		{"no roots", noRoots, ReqScopeFile, "in-scope roots"},
		{"no targets", noTargets, ReqTargetList, "targets"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			scope, err := LoadScopeFile(tc.path)
			if err == nil {
				t.Fatalf("LoadScopeFile(%q) returned a scope: %+v", tc.path, scope)
			}
			var refusal *Refusal
			if !errors.As(err, &refusal) {
				t.Fatalf("error is %T, want *Refusal: %v", err, err)
			}
			if refusal.Requirement != tc.wantReq {
				t.Fatalf("requirement = %q, want %q", refusal.Requirement, tc.wantReq)
			}
			if !strings.Contains(err.Error(), tc.wantWord) {
				t.Fatalf("message %q does not say %q", err.Error(), tc.wantWord)
			}
		})
	}
}

// TestScopeFileParses covers the accepted shape, in both formats: the roots and
// exclusions are classified by the engine's own scope parser, and a URL target
// keeps its host so a URL and a bare host reach the same asset.
func TestScopeFileParses(t *testing.T) {
	yamlDoc := `
targets:
  - https://app.example.com/login
  - 198.51.100.10
scope:
  - example.com
  - 198.51.100.0/24
exclude:
  - staging.example.com
`
	jsonDoc := `{"targets":["https://app.example.com/login"],"scope":["example.com"],"exclude":["staging.example.com"]}`

	for name, doc := range map[string]string{"yaml": yamlDoc, "json": jsonDoc} {
		t.Run(name, func(t *testing.T) {
			scope, err := ParseScope([]byte(doc))
			if err != nil {
				t.Fatalf("ParseScope: %v", err)
			}
			if len(scope.Roots) == 0 || len(scope.Targets) == 0 {
				t.Fatalf("parsed an empty declaration: %+v", scope)
			}
			if got := scope.Targets[0].Host; got != "app.example.com" {
				t.Fatalf("URL target host = %q, want app.example.com", got)
			}
			if ok, reason := scope.Permits("app.example.com"); !ok {
				t.Fatalf("app.example.com refused: %s", reason)
			}
		})
	}

	scope, err := ParseScope([]byte(yamlDoc))
	if err != nil {
		t.Fatalf("ParseScope: %v", err)
	}
	if got := len(scope.Targets); got != 2 {
		t.Fatalf("targets = %d, want 2", got)
	}
	if got := scope.Roots[1].Kind; got != "cidr" {
		t.Fatalf("roots[1].Kind = %q, want cidr", got)
	}
	if got := scope.Excluded[0].Domain; got != "staging.example.com" {
		t.Fatalf("excluded[0].Domain = %q, want staging.example.com", got)
	}
}

// TestScopeFileRefusesMalformed covers the declarations that look like scope but
// are not one: a misspelt key (which would silently leave a host in scope), a
// bare public suffix, an over-broad network, a target that is not a host, and a
// second document that would be dropped.
func TestScopeFileRefusesMalformed(t *testing.T) {
	cases := []struct {
		name    string
		doc     string
		wantReq string
	}{
		{"unknown key", "targets: [app.example.com]\nscope: [example.com]\nexcludes: [staging.example.com]\n", ReqScopeFile},
		{"bare suffix", "targets: [app.example.com]\nscope: [co.uk]\n", ReqScopeFile},
		{"over-broad network", "targets: [app.example.com]\nscope: [10.0.0.0/8]\n", ReqScopeFile},
		{"bad exclusion", "targets: [app.example.com]\nscope: [example.com]\nexclude: [\"not a host\"]\n", ReqScopeFile},
		{"bad target", "targets: [\"not a host\"]\nscope: [example.com]\n", ReqTargetList},
		{"two documents", "targets: [app.example.com]\nscope: [example.com]\n---\ntargets: [other.example.com]\nscope: [example.com]\n", ReqScopeFile},
		{"not a mapping", "- app.example.com\n", ReqScopeFile},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ParseScope([]byte(tc.doc))
			if err == nil {
				t.Fatalf("ParseScope accepted %q", tc.doc)
			}
			var refusal *Refusal
			if !errors.As(err, &refusal) {
				t.Fatalf("error is %T, want *Refusal: %v", err, err)
			}
			if refusal.Requirement != tc.wantReq {
				t.Fatalf("requirement = %q, want %q (%v)", refusal.Requirement, tc.wantReq, err)
			}
		})
	}
}

// TestScopePermits pins the matching rules a refusal depends on: a root covers
// its own subdomains but not a lookalike, an exclusion wins over a root that
// would have covered the host, and a network covers the addresses inside it.
func TestScopePermits(t *testing.T) {
	scope, err := ParseScope([]byte(`
targets:
  - app.example.com
scope:
  - example.com
  - 198.51.100.0/24
  - 203.0.113.10
exclude:
  - staging.example.com
  - 198.51.100.128/25
`))
	if err != nil {
		t.Fatalf("ParseScope: %v", err)
	}

	cases := []struct {
		host   string
		want   bool
		reason string
	}{
		{"app.example.com", true, ""},
		{"EXAMPLE.com", true, ""},
		{"deep.app.example.com", true, ""},
		{"notexample.com", false, "not inside any in-scope root"},
		{"staging.example.com", false, "excluded"},
		{"api.staging.example.com", false, "excluded"},
		{"198.51.100.10", true, ""},
		{"198.51.100.200", false, "excluded"},
		{"198.51.101.10", false, "not inside any in-scope root"},
		{"203.0.113.10", true, ""},
		{"203.0.113.11", false, "not inside any in-scope root"},
		{"", false, "empty host"},
	}
	for _, tc := range cases {
		ok, reason := scope.Permits(tc.host)
		if ok != tc.want {
			t.Fatalf("Permits(%q) = %v (%s), want %v", tc.host, ok, reason, tc.want)
		}
		if tc.reason != "" && !strings.Contains(reason, tc.reason) {
			t.Fatalf("Permits(%q) reason = %q, want it to mention %q", tc.host, reason, tc.reason)
		}
	}

	var nilScope *Scope
	if ok, _ := nilScope.Permits("example.com"); ok {
		t.Fatal("a nil scope permitted a host")
	}
}

// TestOutOfScopeRefused covers US3 scenario 1: a target the file does not cover
// is refused while the file is parsed, before the engine exists and before any
// request, and the refusal names the target and why.
func TestOutOfScopeRefused(t *testing.T) {
	cases := []struct {
		name string
		doc  string
		want string
	}{
		{"outside every root", "targets: [app.other.example]\nscope: [example.com]\n", "not inside any in-scope root"},
		{"excluded target", "targets: [staging.example.com]\nscope: [example.com]\nexclude: [staging.example.com]\n", "excluded by"},
		{"address outside the network", "targets: [198.51.100.10]\nscope: [example.com]\n", "not inside any in-scope root"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ParseScope([]byte(tc.doc))
			if err == nil {
				t.Fatalf("ParseScope accepted an uncovered target: %s", tc.doc)
			}
			var refusal *Refusal
			if !errors.As(err, &refusal) {
				t.Fatalf("error is %T, want *Refusal: %v", err, err)
			}
			if refusal.Requirement != ReqTargetList {
				t.Fatalf("requirement = %q, want %q", refusal.Requirement, ReqTargetList)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("message %q does not say %q", err.Error(), tc.want)
			}
		})
	}
}

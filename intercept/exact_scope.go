package intercept

// 024 T050 / FR-010: the exact-endpoint scope profile.
//
// The host gate asks "is this host in scope". That is the right question for most
// engagements and the wrong one for an engagement whose owner said "this one
// endpoint, nothing else": the host gate allows every path and query on a pinned
// host, and a scanner that wanders to /admin on the same host has stayed inside
// the letter of that scope and outside what the owner agreed to.
//
// This is an additional layer, not a second gate (plan §65): it is asked after the
// host gate has said yes, and it compares the five things that make a request an
// endpoint - scheme, host, effective port, exact path, exact query.
//
// Two rules hold the whole thing up:
//
//   - Opt-in. An engagement with no rules has no exact-endpoint profile, and this
//     layer allows everything the host gate allowed. Nothing changes by default.
//   - Fail-closed on load. One malformed rule rejects the whole profile, because a
//     profile that quietly drops the rule it could not parse is a scope that is
//     wider than the one the owner wrote.

import (
	"fmt"
	"net/url"
	"sort"
	"strings"
)

// EndpointRule is one exact endpoint: every field must match, including an empty
// query (a rule with no query matches only a request with no query).
type EndpointRule struct {
	Scheme string
	Host   string // normalised: lower-case punycode name or IP literal
	Port   int    // effective port, so https://a/ and https://a:443/ are one rule
	Path   string // exactly as written, empty means "/"
	Query  string // exactly as written, empty means no query
	Raw    string // the rule as the owner wrote it, for refusals
}

// ExactScope is a loaded exact-endpoint profile.
type ExactScope struct {
	rules []EndpointRule
}

// Rules returns the loaded rules (read-only).
func (s *ExactScope) Rules() []EndpointRule {
	if s == nil {
		return nil
	}
	return s.rules
}

// ParseExactScope loads a profile. An empty list means the engagement did not opt
// in, and returns a nil scope. Any malformed rule returns an error naming the
// rule and what is wrong with it, and no scope at all: the caller must treat the
// engagement as having no usable scope rather than a partial one.
func ParseExactScope(raw []string) (*ExactScope, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	rules := make([]EndpointRule, 0, len(raw))
	for i, line := range raw {
		rule, err := parseEndpointRule(line)
		if err != nil {
			return nil, fmt.Errorf("exact-endpoint rule %d (%q): %w", i+1, strings.TrimSpace(line), err)
		}
		rules = append(rules, rule)
	}
	return &ExactScope{rules: rules}, nil
}

func parseEndpointRule(line string) (EndpointRule, error) {
	raw := strings.TrimSpace(line)
	if raw == "" {
		return EndpointRule{}, fmt.Errorf("empty rule")
	}
	ep, err := canonicalEndpoint(raw)
	if err != nil {
		return EndpointRule{}, err
	}
	if ep.Scheme != "http" && ep.Scheme != "https" {
		return EndpointRule{}, fmt.Errorf("scheme must be http or https, got %q", ep.Scheme)
	}
	return EndpointRule{Scheme: ep.Scheme, Host: ep.Host, Port: ep.Port, Path: ep.Path, Query: ep.Query, Raw: raw}, nil
}

// endpoint is a canonical URL: the five things that make it an endpoint, each in
// one form, so two spellings of the same request compare equal.
type endpoint struct {
	Scheme string
	Host   string
	Port   int
	Path   string
	Query  string
}

// canonicalEndpoint puts a URL in that one form. Both the rules and the requests
// go through it - the same function on both sides, or the comparison is between
// two different languages.
//
// What it normalises, and why each one is a false refusal otherwise:
//
//   - scheme and host case, and the default port, so https://A/ and https://a:443/
//     are one endpoint.
//   - the path: repeated slashes, "." and "..", and a trailing slash, which an
//     operator writes one way and a client sends another.
//   - percent-escapes of unreserved characters only (%31 -> 1). A reserved escape
//     such as %2F stays escaped: decoding it would turn one path segment into two.
//   - the query: order (sorted), empty segments dropped, and the same
//     unreserved-only decoding.
//
// What it refuses: a repeated query parameter. ?a=1&a=2 has no single meaning -
// two servers, or two parsers in one server, can disagree about which wins - and
// an ambiguous request is not something a safety layer should accept as equal to
// anything.
func canonicalEndpoint(rawURL string) (endpoint, error) {
	raw := strings.TrimSpace(rawURL)
	if raw == "" {
		return endpoint{}, fmt.Errorf("empty URL")
	}
	u, err := url.Parse(raw)
	if err != nil {
		return endpoint{}, fmt.Errorf("not a URL: %w", err)
	}
	if u.Host == "" {
		return endpoint{}, fmt.Errorf("no host")
	}
	if u.User != nil {
		return endpoint{}, fmt.Errorf("a URL carries no userinfo")
	}
	if u.Fragment != "" {
		return endpoint{}, fmt.Errorf("a URL carries no fragment; a fragment never reaches the server")
	}
	scheme := strings.ToLower(u.Scheme)
	host, ok := NormalizeTarget(scheme + "://" + u.Host)
	if !ok {
		return endpoint{}, fmt.Errorf("host %q could not be normalised", u.Host)
	}
	port := host.Port
	if port == 0 {
		port = schemePorts[scheme]
	}
	if port == 0 {
		return endpoint{}, fmt.Errorf("no effective port for scheme %q", scheme)
	}
	query, err := canonicalQuery(u.RawQuery)
	if err != nil {
		return endpoint{}, err
	}
	return endpoint{Scheme: scheme, Host: host.Host, Port: port, Path: canonicalPath(u.EscapedPath()), Query: query}, nil
}

// canonicalPath collapses the spellings of one path into one.
func canonicalPath(p string) string {
	if p == "" {
		return "/"
	}
	p = decodeUnreserved(p)
	var out []string
	for _, seg := range strings.Split(p, "/") {
		switch seg {
		case "", ".":
			continue
		case "..":
			if len(out) > 0 {
				out = out[:len(out)-1]
			}
		default:
			out = append(out, seg)
		}
	}
	return "/" + strings.Join(out, "/")
}

// canonicalQuery sorts the parameters, drops empty segments, and refuses a
// repeated one.
func canonicalQuery(raw string) (string, error) {
	if raw == "" {
		return "", nil
	}
	type pair struct {
		key, value string
		hasValue   bool
	}
	var pairs []pair
	seen := map[string]bool{}
	for _, part := range strings.Split(raw, "&") {
		if part == "" {
			continue
		}
		key, value, hasValue := strings.Cut(part, "=")
		key, value = decodeUnreserved(key), decodeUnreserved(value)
		if seen[key] {
			return "", fmt.Errorf("query parameter %q appears more than once; a repeated parameter has no single meaning, so it is refused rather than compared", key)
		}
		seen[key] = true
		pairs = append(pairs, pair{key: key, value: value, hasValue: hasValue})
	}
	sort.Slice(pairs, func(i, j int) bool { return pairs[i].key < pairs[j].key })
	parts := make([]string, len(pairs))
	for i, p := range pairs {
		if p.hasValue {
			parts[i] = p.key + "=" + p.value
		} else {
			parts[i] = p.key
		}
	}
	return strings.Join(parts, "&"), nil
}

// decodeUnreserved decodes percent-escapes of unreserved characters and leaves
// every other escape as it is. Decoding a reserved character would change what
// the URL means, which is the opposite of what this file is for.
func decodeUnreserved(s string) string {
	if !strings.Contains(s, "%") {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '%' && i+2 < len(s) {
			hi, ok1 := unhex(s[i+1])
			lo, ok2 := unhex(s[i+2])
			if ok1 && ok2 {
				c := hi<<4 | lo
				if isUnreserved(c) {
					b.WriteByte(c)
					i += 2
					continue
				}
				b.WriteString(strings.ToUpper(s[i : i+3]))
				i += 2
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func unhex(c byte) (byte, bool) {
	switch {
	case c >= '0' && c <= '9':
		return c - '0', true
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10, true
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10, true
	}
	return 0, false
}

func isUnreserved(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' ||
		c == '-' || c == '.' || c == '_' || c == '~'
}

// Allows reports whether rawURL is exactly one of the profile's endpoints, and
// when it is not, which part differs. The reason names the part rather than
// saying "not allowed": a validator reading the refusal needs to know whether the
// path or the query was the difference.
func (s *ExactScope) Allows(rawURL string) (bool, string) {
	if s == nil || len(s.rules) == 0 {
		return true, ""
	}
	ep, err := canonicalEndpoint(rawURL)
	if err != nil {
		return false, "the request URL could not be read as an endpoint: " + err.Error()
	}
	for _, r := range s.rules {
		if r.Scheme == ep.Scheme && r.Host == ep.Host && r.Port == ep.Port && r.Path == ep.Path && r.Query == ep.Query {
			return true, ""
		}
	}
	// Name the closest rule's difference, so the refusal is actionable.
	r := s.rules[0]
	switch {
	case r.Scheme != ep.Scheme:
		return false, fmt.Sprintf("scheme %q is not the scoped %q", ep.Scheme, r.Scheme)
	case r.Host != ep.Host:
		return false, fmt.Sprintf("host %q is not the scoped %q", ep.Host, r.Host)
	case r.Port != ep.Port:
		return false, fmt.Sprintf("port %d is not the scoped %d", ep.Port, r.Port)
	case r.Path != ep.Path:
		return false, fmt.Sprintf("path %q is not the scoped %q", ep.Path, r.Path)
	default:
		return false, fmt.Sprintf("query %q is not the scoped %q", ep.Query, r.Query)
	}
}

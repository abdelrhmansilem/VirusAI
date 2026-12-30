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
	u, err := url.Parse(raw)
	if err != nil {
		return EndpointRule{}, fmt.Errorf("not a URL: %w", err)
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return EndpointRule{}, fmt.Errorf("scheme must be http or https, got %q", u.Scheme)
	}
	if u.Host == "" {
		return EndpointRule{}, fmt.Errorf("no host")
	}
	if u.User != nil {
		return EndpointRule{}, fmt.Errorf("a rule carries no userinfo")
	}
	if u.Fragment != "" {
		return EndpointRule{}, fmt.Errorf("a rule carries no fragment; a fragment never reaches the server")
	}
	host, ok := NormalizeTarget(scheme + "://" + u.Host)
	if !ok {
		return EndpointRule{}, fmt.Errorf("host %q could not be normalised", u.Host)
	}
	port := host.Port
	if port == 0 {
		port = schemePorts[scheme]
	}
	if port == 0 {
		return EndpointRule{}, fmt.Errorf("no effective port for scheme %q", scheme)
	}
	path := u.EscapedPath()
	if path == "" {
		path = "/"
	}
	return EndpointRule{
		Scheme: scheme,
		Host:   host.Host,
		Port:   port,
		Path:   path,
		Query:  u.RawQuery,
		Raw:    raw,
	}, nil
}

// Allows reports whether rawURL is exactly one of the profile's endpoints, and
// when it is not, which part differs. The reason names the part rather than
// saying "not allowed": a validator reading the refusal needs to know whether the
// path or the query was the difference.
func (s *ExactScope) Allows(rawURL string) (bool, string) {
	if s == nil || len(s.rules) == 0 {
		return true, ""
	}
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return false, "the request URL could not be read as an endpoint"
	}
	scheme := strings.ToLower(u.Scheme)
	host, ok := NormalizeTarget(scheme + "://" + u.Host)
	if !ok {
		return false, "the request host could not be normalised"
	}
	port := host.Port
	if port == 0 {
		port = schemePorts[scheme]
	}
	path := u.EscapedPath()
	if path == "" {
		path = "/"
	}
	for _, r := range s.rules {
		if r.Scheme == scheme && r.Host == host.Host && r.Port == port && r.Path == path && r.Query == u.RawQuery {
			return true, ""
		}
	}
	// Name the closest rule's difference, so the refusal is actionable.
	r := s.rules[0]
	switch {
	case r.Scheme != scheme:
		return false, fmt.Sprintf("scheme %q is not the scoped %q", scheme, r.Scheme)
	case r.Host != host.Host:
		return false, fmt.Sprintf("host %q is not the scoped %q", host.Host, r.Host)
	case r.Port != port:
		return false, fmt.Sprintf("port %d is not the scoped %d", port, r.Port)
	case r.Path != path:
		return false, fmt.Sprintf("path %q is not the scoped %q", path, r.Path)
	default:
		return false, fmt.Sprintf("query %q is not the scoped %q", u.RawQuery, r.Query)
	}
}

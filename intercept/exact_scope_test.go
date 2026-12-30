package intercept

import (
	"strings"
	"testing"
)

// 024 T050: the exact-endpoint profile. Three things have to hold: it matches
// exactly (a one-character difference is a different endpoint), it is opt-in (no
// rules means no restriction), and a malformed rule rejects the whole profile
// rather than quietly narrowing what the owner wrote into something wider.

func TestExactScopeMatchesExactly(t *testing.T) {
	scope, err := ParseExactScope([]string{
		"https://api.example.com/v1/orders?tenant=acme",
		"https://api.example.com/v1/health",
	})
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if ok, reason := scope.Allows("https://api.example.com/v1/orders?tenant=acme"); !ok {
		t.Fatalf("the scoped endpoint was refused: %s", reason)
	}
	// Default port and trailing default path are the same endpoint.
	if ok, reason := scope.Allows("https://api.example.com:443/v1/health"); !ok {
		t.Fatalf("the scoped endpoint with its default port was refused: %s", reason)
	}

	cases := []struct {
		name string
		url  string
		want string // substring of the reason
	}{
		{"path differs by one character", "https://api.example.com/v1/orderz?tenant=acme", "path"},
		{"path one level deeper", "https://api.example.com/v1/orders/1?tenant=acme", "path"},
		{"query differs", "https://api.example.com/v1/orders?tenant=other", "query"},
		{"query dropped", "https://api.example.com/v1/orders", "query"},
		{"scheme differs", "http://api.example.com/v1/orders?tenant=acme", "scheme"},
		{"port differs", "https://api.example.com:8443/v1/orders?tenant=acme", "port"},
		{"host differs", "https://api.other.com/v1/orders?tenant=acme", "host"},
	}
	for _, c := range cases {
		ok, reason := scope.Allows(c.url)
		if ok {
			t.Errorf("%s: %s was allowed", c.name, c.url)
			continue
		}
		if !strings.Contains(reason, c.want) {
			t.Errorf("%s: refusal %q does not name %q", c.name, reason, c.want)
		}
	}
}

// No rules means the engagement did not opt in, and nothing is restricted.
func TestExactScopeIsOptIn(t *testing.T) {
	scope, err := ParseExactScope(nil)
	if err != nil || scope != nil {
		t.Fatalf("no rules: scope=%v err=%v, want nil scope and no error", scope, err)
	}
	if ok, _ := scope.Allows("https://anything.example/any/path?x=1"); !ok {
		t.Fatal("an engagement with no profile refused a request")
	}
}

// One malformed rule rejects the whole profile: the caller gets no scope at all,
// never a scope missing the rule it could not read.
func TestExactScopeMalformedRuleRejectsTheWholeProfile(t *testing.T) {
	bad := []string{
		"https://api.example.com/v1/orders", // a good rule that must not survive
		"ftp://api.example.com/v1/orders",
	}
	scope, err := ParseExactScope(bad)
	if err == nil {
		t.Fatal("a malformed rule was accepted")
	}
	if scope != nil {
		t.Fatalf("a partial scope came back: %+v", scope.Rules())
	}
	if !strings.Contains(err.Error(), "rule 2") {
		t.Fatalf("the error does not name the offending rule: %v", err)
	}

	for _, line := range []string{
		"",                                  // empty
		"api.example.com/v1/orders",         // no scheme
		"https://",                          // no host
		"https://user:pw@api.example.com/x", // userinfo
		"https://api.example.com/x#frag",    // fragment
	} {
		if _, err := ParseExactScope([]string{line}); err == nil {
			t.Errorf("malformed rule %q was accepted", line)
		}
	}
}

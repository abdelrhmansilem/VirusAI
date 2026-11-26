package traffic

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/abdelrhmansilem/virusai/db"
	mproxy "github.com/lqqyt2423/go-mitmproxy/proxy"
)

// gateFlow builds a real proxy.Flow with a real *url.URL, the way go-mitmproxy
// hands one to Requestheaders. We drive the actual addon hook (not a private
// helper) and inspect the f.Response the addon installs.
func gateFlow(rawURL string) *mproxy.Flow {
	u, err := url.Parse(rawURL)
	if err != nil {
		panic(err)
	}
	return &mproxy.Flow{
		Request: &mproxy.Request{Method: "GET", URL: u, Proto: "HTTP/1.1", Header: http.Header{}},
	}
}

func assertPassed(t *testing.T, f *mproxy.Flow) {
	t.Helper()
	if f.Response != nil {
		t.Fatalf("expected request to pass the gate, got response %d: %s",
			f.Response.StatusCode, string(f.Response.Body))
	}
}

func assertDenied(t *testing.T, f *mproxy.Flow, reasonContains string) {
	t.Helper()
	if f.Response == nil {
		t.Fatal("expected gate to deny with a 403 response, got none")
	}
	if f.Response.StatusCode != http.StatusForbidden {
		t.Fatalf("denial status = %d, want 403", f.Response.StatusCode)
	}
	if reasonContains != "" && !strings.Contains(string(f.Response.Body), reasonContains) {
		t.Fatalf("denial body %q does not name reason %q", string(f.Response.Body), reasonContains)
	}
}

// rowsLoader is the bridge used in most tests: a loader backed by the real db
// scope-membership evaluation over a fixed set of rows.
func rowsLoader(rows []db.TaskScope) ScopeLoader {
	return func(host string) (bool, string, error) {
		if db.ScopeRowsAllowHost(rows, host) {
			return true, "", nil
		}
		return false, "host not in task scope", nil
	}
}

func rootDomainScope(domain string) []db.TaskScope {
	return []db.TaskScope{{Kind: "root_domain", Domain: domain, Source: "manual"}}
}

func TestScopeGateAllowedAndOutOfScope(t *testing.T) {
	g := &scopeGate{}
	g.SetLoader(rowsLoader(rootDomainScope("example.com")))

	assertPassed(t, gateFlowForGate(t, g, "https://app.example.com/login?x=1"))
	denyWith(t, g, "https://evil.test/admin")
}

func TestScopeGateNoActiveTask(t *testing.T) {
	g := &scopeGate{}
	// Mirrors the server loader when ActiveTask() is nil.
	g.SetLoader(func(string) (bool, string, error) { return false, "no active task", nil })
	denyWithReason(t, g, "https://app.example.com/", "no active task")
}

func TestScopeGateLoaderError(t *testing.T) {
	g := &scopeGate{}
	g.SetLoader(func(string) (bool, string, error) {
		return false, "", errors.New("scope DB unreachable")
	})
	denyWithReason(t, g, "https://app.example.com/", "scope check failed")
}

func TestScopeGateEmptyScope(t *testing.T) {
	g := &scopeGate{}
	g.SetLoader(rowsLoader(nil)) // fail closed on zero rows
	denyWith(t, g, "https://app.example.com/")
}

func TestScopeGateInactiveWithoutLoader(t *testing.T) {
	// No loader injected yet: the gate is inert. In the running app the server
	// always injects a loader before Start, so fail-closed decisions (no task,
	// empty scope, load error) come from that loader, never from this branch.
	g := &scopeGate{}
	assertPassed(t, gateFlowForGate(t, g, "https://app.example.com/"))
}

func TestScopeGateSuffixLookalike(t *testing.T) {
	g := &scopeGate{}
	g.SetLoader(rowsLoader(rootDomainScope("example.com")))

	// Boundary-correct matches: exact root and a real subdomain.
	assertPassed(t, gateFlowForGate(t, g, "https://example.com/"))
	assertPassed(t, gateFlowForGate(t, g, "https://app.example.com/"))
	// A hyphenated label is a legitimate subdomain of the declared ROOT and must
	// match. The boundary bug this guards against is the other direction: with a
	// declared subdomain "app.example.com", "evil-app.example.com" must NOT match
	// (asserted in TestScopeGateSubdomainIPAndNonHostKinds).
	assertPassed(t, gateFlowForGate(t, g, "https://evil-app.example.com/"))
	// Real lookalikes: an attacker-controlled parent domain, and a label that
	// merely ends in the root's name without a dot boundary.
	denyWith(t, g, "https://app.example.com.evil.test/")
	denyWith(t, g, "https://notexample.com/")
}

func TestScopeGateSubdomainIPAndNonHostKinds(t *testing.T) {
	// subdomain: exact and deeper boundary match; lookalike and parent refused.
	sub := &scopeGate{}
	sub.SetLoader(rowsLoader([]db.TaskScope{{Kind: "subdomain", Domain: "app.example.com"}}))
	assertPassed(t, gateFlowForGate(t, sub, "https://app.example.com/"))
	assertPassed(t, gateFlowForGate(t, sub, "https://x.app.example.com/"))
	denyWith(t, sub, "https://evil-app.example.com/")
	denyWith(t, sub, "https://example.com/")

	// ip / cidr use the existing IP helpers; host:port is stripped.
	ipGate := &scopeGate{}
	ipGate.SetLoader(rowsLoader([]db.TaskScope{
		{Kind: "ip", Net: "10.0.0.5/32"},
		{Kind: "cidr", Net: "192.168.0.0/24"},
	}))
	assertPassed(t, gateFlowForGate(t, ipGate, "http://10.0.0.5:8080/"))
	assertPassed(t, gateFlowForGate(t, ipGate, "http://192.168.0.42/"))
	denyWith(t, ipGate, "http://10.0.0.6/")
	denyWith(t, ipGate, "http://192.168.1.1/")

	// company / icp / keyword are asset selectors, never host rules.
	nonHost := &scopeGate{}
	nonHost.SetLoader(rowsLoader([]db.TaskScope{
		{Kind: "company", CompanyName: "Acme"},
		{Kind: "icp", Value: "京ICP证000"},
		{Kind: "keyword", Value: "acme"},
	}))
	denyWith(t, nonHost, "https://www.acme.example/")
}

// gateFlowForGate runs one flow through g and returns it for an allow assertion.
func gateFlowForGate(t *testing.T, g *scopeGate, rawURL string) *mproxy.Flow {
	t.Helper()
	f := gateFlow(rawURL)
	g.Requestheaders(f)
	return f
}

func denyWith(t *testing.T, g *scopeGate, rawURL string) {
	t.Helper()
	denyWithReason(t, g, rawURL, "host not in task scope")
}

func denyWithReason(t *testing.T, g *scopeGate, rawURL, reason string) {
	t.Helper()
	f := gateFlow(rawURL)
	g.Requestheaders(f)
	assertDenied(t, f, reason)
}

func TestScopeGateRedirectRunsEveryRequest(t *testing.T) {
	// The gate runs in Requestheaders for every request, including ones a client
	// makes after following a redirect. An in-scope first hop does not authorize a
	// later out-of-scope hop.
	g := &scopeGate{}
	g.SetLoader(rowsLoader(rootDomainScope("example.com")))

	first := gateFlow("https://app.example.com/start")
	g.Requestheaders(first)
	assertPassed(t, first)

	redirected := gateFlow("https://tracker.evil.test/pixel")
	g.Requestheaders(redirected)
	assertDenied(t, redirected, "host not in task scope")
}

func TestScopeGateReplayAfterRefusalStillDenied(t *testing.T) {
	// A refusal must not change any state that a later replay of the same request
	// could exploit. Two fresh, identical flows are both refused.
	g := &scopeGate{}
	g.SetLoader(rowsLoader(rootDomainScope("example.com")))

	for i := 0; i < 2; i++ {
		f := gateFlow("https://evil.test/admin")
		g.Requestheaders(f)
		assertDenied(t, f, "host not in task scope")
	}
	// Re-calling on the same denied flow is idempotent: still 403.
	f := gateFlow("https://evil.test/admin")
	g.Requestheaders(f)
	assertDenied(t, f, "host not in task scope")
	g.Requestheaders(f)
	assertDenied(t, f, "host not in task scope")
}

func TestScopeGateExemptionExactHostPortOnly(t *testing.T) {
	g := &scopeGate{}
	// Deny-everything loader: only the narrow exemption can let a request through.
	g.SetLoader(func(string) (bool, string, error) { return false, "host not in task scope", nil })
	g.SetExempt(func(authority string) bool {
		return strings.EqualFold(authority, "api.llm.test:443")
	})

	assertPassed(t, gateFlowForGate(t, g, "https://api.llm.test/v1/chat"))
	assertPassed(t, gateFlowForGate(t, g, "https://api.llm.test:443/v1/chat"))
	// Same host, different port → not exempt. Default-port mismatch → not exempt.
	denyWith(t, g, "https://api.llm.test:8443/v1/chat")
	denyWith(t, g, "http://api.llm.test/v1/chat")
	// A lookalike host is not exempt either.
	denyWith(t, g, "https://evil-api.llm.test/v1/chat")
}

func TestScopeGateMissingHostFailsClosed(t *testing.T) {
	g := &scopeGate{}
	g.SetLoader(rowsLoader(rootDomainScope("example.com")))
	assertDenied(t, gateFlowForGate(t, g, "/relative-url"), "missing request host")
}

func TestScopeGateDenialIsActionableForJSONAndHTML(t *testing.T) {
	g := &scopeGate{}
	g.SetLoader(rowsLoader(nil))

	jsonFlow := gateFlow("https://app.example.com/")
	jsonFlow.Request.Header.Set("Accept", "application/json")
	g.Requestheaders(jsonFlow)
	if got := jsonFlow.Response.Header.Get("Content-Type"); !strings.HasPrefix(got, "application/json") {
		t.Fatalf("JSON content type = %q", got)
	}
	var payload map[string]string
	if err := json.Unmarshal(jsonFlow.Response.Body, &payload); err != nil {
		t.Fatalf("decode JSON denial: %v", err)
	}
	if payload["error"] != "scope_blocked" || !strings.Contains(payload["remediation"], "Select the correct task") {
		t.Fatalf("unexpected JSON denial: %#v", payload)
	}

	htmlFlow := gateFlow("https://app.example.com/")
	htmlFlow.Request.Header.Set("Accept", "text/html")
	g.Requestheaders(htmlFlow)
	if got := htmlFlow.Response.Header.Get("Content-Type"); !strings.HasPrefix(got, "text/html") {
		t.Fatalf("HTML content type = %q", got)
	}
	if !strings.Contains(string(htmlFlow.Response.Body), "Request blocked by scope gate") {
		t.Fatalf("HTML denial did not include a human-readable explanation: %q", htmlFlow.Response.Body)
	}

	stats := g.stats()
	if stats.Blocked != 2 || stats.LastBlockReason != "host not in task scope" {
		t.Fatalf("scope stats = %#v", stats)
	}
	if jsonFlow.Response.StatusCode != http.StatusForbidden || htmlFlow.Response.StatusCode != http.StatusForbidden {
		t.Fatal("scope denials must remain 403")
	}
}

func TestScopeGateLazyUpstreamDial(t *testing.T) {
	g := &scopeGate{}
	c := &mproxy.ClientConn{UpstreamCert: true}
	g.ClientConnected(c)
	if c.UpstreamCert {
		t.Fatal("gate must force UpstreamCert=false so out-of-scope hosts are never dialed for their cert")
	}
}

func TestScopeGateWithTaskHint(t *testing.T) {
	g := &scopeGate{}
	g.SetLoaderWithTask(func(host, taskHint string) (bool, string, error) {
		if taskHint == "task-2" && host == "target2.test" {
			return true, "", nil
		}
		if taskHint == "task-1" && host == "target1.test" {
			return true, "", nil
		}
		return false, "host not in scope for " + taskHint, nil
	})

	// Request with task-2 targeting target2.test should pass
	f2 := gateFlow("https://target2.test/api")
	f2.Request.Header.Set("X-VirusAI-Task", "task-2")
	g.Requestheaders(f2)
	assertPassed(t, f2)
	if f2.Request.Header.Get("X-VirusAI-Task") != "" {
		t.Fatal("X-VirusAI-Task header must be stripped to prevent leaking upstream")
	}

	// Request with task-2 targeting target1.test should be denied
	fDeny := gateFlow("https://target1.test/api")
	fDeny.Request.Header.Set("X-VirusAI-Task", "task-2")
	g.Requestheaders(fDeny)
	assertDenied(t, fDeny, "host not in scope for task-2")
}

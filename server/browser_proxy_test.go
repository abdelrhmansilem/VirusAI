package server

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// overrideLookup scripts DNS for validateTargetHost without a network and
// restores the real resolver when the test ends.
func overrideLookup(t *testing.T, res func(host string) ([]net.IP, error)) {
	t.Helper()
	orig := lookupHost
	lookupHost = func(ctx context.Context, host string) ([]net.IP, error) { return res(host) }
	t.Cleanup(func() { lookupHost = orig })
}

// TestValidateTargetHost_HostnamesPass is the regression test for the
// 2026-11-21 web-browser outage (P0-1): intercept.IsBlockedOrPrivate is an IP
// check (netip.ParseAddr) and reported every non-IP string as blocked, so
// validateTargetHost rejected all domains before any DNS lookup and the
// Security Browser 403'd every named site. A public hostname must resolve,
// have its addresses checked, and pass.
func TestValidateTargetHost_HostnamesPass(t *testing.T) {
	lookup := ""
	overrideLookup(t, func(host string) ([]net.IP, error) {
		lookup = host
		return []net.IP{net.ParseIP("93.184.216.34")}, nil
	})
	if err := validateTargetHost(context.Background(), "example.com"); err != nil {
		t.Fatalf("public domain rejected: %v", err)
	}
	if lookup != "example.com" {
		t.Fatalf("hostname was never resolved (lookup=%q): the IP check ran on the name", lookup)
	}
}

func TestValidateTargetHost_RejectsPrivateResolution(t *testing.T) {
	overrideLookup(t, func(host string) ([]net.IP, error) {
		return []net.IP{net.ParseIP("203.0.113.9"), net.ParseIP("10.0.0.5")}, nil
	})
	err := validateTargetHost(context.Background(), "mixed.example.com")
	if err == nil || !strings.Contains(err.Error(), "10.0.0.5") {
		t.Fatalf("host resolving to a private address passed: %v", err)
	}
}

func TestValidateTargetHost_RejectsForbiddenLiterals(t *testing.T) {
	overrideLookup(t, func(host string) ([]net.IP, error) {
		t.Fatal("an IP literal must never be resolved")
		return nil, nil
	})
	for _, h := range []string{"127.0.0.1", "10.0.0.5", "192.168.1.10", "169.254.169.254", "0.0.0.0", "::1"} {
		if err := validateTargetHost(context.Background(), h); err == nil {
			t.Fatalf("forbidden literal %s passed", h)
		}
	}
}

func TestValidateTargetHost_PublicIPLiteralPasses(t *testing.T) {
	overrideLookup(t, func(host string) ([]net.IP, error) {
		t.Fatal("an IP literal must never be resolved")
		return nil, nil
	})
	if err := validateTargetHost(context.Background(), "8.8.8.8"); err != nil {
		t.Fatalf("public IP literal rejected: %v", err)
	}
}

func TestValidateTargetHost_EmptyAndResolveFailure(t *testing.T) {
	if err := validateTargetHost(context.Background(), ""); err == nil {
		t.Fatal("empty host passed")
	}
	overrideLookup(t, func(host string) ([]net.IP, error) {
		return nil, context.DeadlineExceeded
	})
	err := validateTargetHost(context.Background(), "down.example.com")
	if err == nil || !strings.Contains(err.Error(), "resolve target host") {
		t.Fatalf("resolution failure passed: %v", err)
	}
}

// TestBuildProxyInterceptor_PostMessagesToEngineOrigin covers P0-2's message
// half: the injected script must target the engine origin (the app pane),
// never a wildcard listener, and carry no credential material.
func TestBuildProxyInterceptor_PostMessagesToEngineOrigin(t *testing.T) {
	out := buildProxyInterceptor("https://target.example", "http://127.0.0.1:8790")
	for _, bad := range []string{"}, '*')", "postMessage(", "*'}"} {
		if bad == "postMessage(" {
			continue // the calls exist; their target is what matters
		}
		if strings.Contains(out, bad) {
			t.Errorf("interceptor contains wildcard postMessage target %q", bad)
		}
	}
	if !strings.Contains(out, ", proxyRoot)") {
		t.Error("interceptor postMessage calls do not target the engine origin variable")
	}
	if strings.Contains(strings.ToLower(out), "token") {
		t.Error("interceptor mentions token material (FR-SH-001 scan)")
	}
}

// TestBrowserProxyView_LandingSandboxed covers P0-2's resource half on the
// one path that needs no network: the no-URL landing page. The CSP sandbox
// header is set before any branch, so it applies to proxied responses too.
func TestBrowserProxyView_LandingSandboxed(t *testing.T) {
	s := &Server{}
	req := httptest.NewRequest(http.MethodGet, "/api/browser/proxy-view", nil)
	rr := httptest.NewRecorder()
	s.browserProxyView(rr, req)

	csp := rr.Header().Get("Content-Security-Policy")
	if !strings.HasPrefix(csp, "sandbox ") {
		t.Fatalf("Content-Security-Policy = %q, want a sandbox directive", csp)
	}
	if strings.Contains(csp, "allow-same-origin") {
		t.Error("sandbox allows same-origin: target JS would regain the engine origin")
	}
	if got := rr.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Errorf("X-Content-Type-Options = %q, want nosniff", got)
	}
	if got := rr.Header().Get("Referrer-Policy"); got != "no-referrer" {
		t.Errorf("Referrer-Policy = %q, want no-referrer", got)
	}
	body := rr.Body.String()
	if strings.Contains(body, "},'*')") || strings.Contains(body, "}, '*')") {
		t.Error("landing page posts messages to a wildcard target")
	}
}

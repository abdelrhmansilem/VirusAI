package traffic

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/abdelrhmansilem/virusai/egress"
)

// TestAttributionChallengeAsksForTheMarker pins the pre-gate rule: a request
// without the pace marker is refused with the challenge the browser can answer,
// a marked one is admitted to the gate, and an exempt engine endpoint needs no
// marker at all. The hook never consults the active task.
func TestAttributionChallengeAsksForTheMarker(t *testing.T) {
	tr := &Traffic{}
	gate := &scopeGate{}
	gate.SetExempt(func(authority string) bool { return authority == "api.llm.test:443" })
	tr.scopeGate = gate

	cases := []struct {
		name   string
		method string
		url    string
		host   string
		auth   string
		want   bool
	}{
		{"no marker", http.MethodGet, "http://target.test/", "", "", false},
		{"pace marker", http.MethodGet, "http://target.test/", "", markerAuth("task-A"), true},
		{"marker on CONNECT", http.MethodConnect, "//target.test:443", "target.test:443", markerAuth("task-A"), true},
		{"empty task marker", http.MethodGet, "http://target.test/", "", markerAuth(""), true},
		{"foreign credentials", http.MethodGet, "http://target.test/", "", "Basic dXNlcjpwYXNz", false},
		{"bearer token", http.MethodGet, "http://target.test/", "", "Bearer abc", false},
		{"exempt endpoint, no marker", http.MethodConnect, "//api.llm.test:443", "api.llm.test:443", "", true},
		{"exempt endpoint with port in URL", http.MethodGet, "https://api.llm.test/v1", "", "", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.url, nil)
			if tc.host != "" {
				req.Host = tc.host
			}
			if tc.auth != "" {
				req.Header.Set("Proxy-Authorization", tc.auth)
			}
			got, err := tr.attributionChallenge(nil, req)
			if got != tc.want {
				t.Fatalf("attributionChallenge = %v (err %v), want %v", got, err, tc.want)
			}
			if !tc.want && err == nil {
				t.Fatal("refused without an error to log")
			}
		})
	}

	// Every refusal is counted so the operator UI shows the refusal that really
	// happened, with the same reason string the gate uses.
	stats := gate.stats()
	if stats.Blocked != 3 {
		t.Fatalf("blocked = %d, want 3 (three marker-less, non-exempt requests)", stats.Blocked)
	}
	if stats.LastBlockReason != "no task attribution" {
		t.Fatalf("last reason = %q, want %q", stats.LastBlockReason, "no task attribution")
	}
}

// TestAttributionChallengeDoesNotBypassTheGate proves the challenge is only a
// request for identification: a marker with an empty task still reaches the
// gate, and the gate still denies it. Attribution is never inferred.
func TestAttributionChallengeDoesNotBypassTheGate(t *testing.T) {
	tr := &Traffic{}
	gate := &scopeGate{}
	var seenHint string
	gate.SetLoaderWithTask(func(_ string, hint string) (bool, string, error) {
		seenHint = hint
		if hint == "" {
			return false, "no task attribution", nil
		}
		return true, "", nil
	})
	tr.scopeGate = gate

	req := httptest.NewRequest(http.MethodGet, "http://target.test/", nil)
	req.Header.Set("Proxy-Authorization", markerAuth(""))
	if ok, err := tr.attributionChallenge(nil, req); !ok {
		t.Fatalf("marker was refused at the challenge: %v", err)
	}

	f := attributionFlow(http.MethodGet, "http://target.test/", markerAuth(""), nil)
	gate.Requestheaders(f)
	if seenHint != "" {
		t.Fatalf("gate saw hint %q from an empty-task marker, want empty", seenHint)
	}
	assertDenied(t, f, "no task attribution")
}

// TestAttributionChallengeEndToEnd drives a real proxy over TCP: an unmarked
// client is answered with a Basic challenge and never reaches the target, and a
// marked client is recorded. This is the half of the browser attribution path
// that lives in the engine; the client half is Electron answering the challenge.
func TestAttributionChallengeEndToEnd(t *testing.T) {
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("target-ok"))
	}))
	defer target.Close()

	tr, _, proxyURL := startProxy(t)
	tr.SetScopeLoaderWithTask(func(host, hint string) (bool, string, error) {
		if hint == "task-A" && host == "127.0.0.1" {
			return true, "", nil
		}
		return false, "no task attribution", nil
	})
	tr.EnableAttributionChallenge()

	// Unmarked: the proxy answers 407 with a Basic challenge and forwards nothing.
	plain := proxyClient(t, tr, proxyURL)
	resp, err := plain.Get(target.URL)
	if err != nil {
		t.Fatalf("unmarked GET: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusProxyAuthRequired {
		t.Fatalf("unmarked status = %d, want 407", resp.StatusCode)
	}
	if got := resp.Header.Get("Proxy-Authenticate"); !strings.HasPrefix(strings.ToLower(got), "basic") {
		t.Fatalf("Proxy-Authenticate = %q, want a Basic challenge", got)
	}
	if n, err := tr.Count(); err != nil || n != 0 {
		t.Fatalf("recorded %d exchanges (err %v) for a refused request, want 0", n, err)
	}

	// Marked: the same client with the pace marker is admitted and recorded.
	marked := proxyClient(t, tr, egress.MarkProxyURL(proxyURL, "task-A"))
	resp2, err := marked.Get(target.URL)
	if err != nil {
		t.Fatalf("marked GET: %v", err)
	}
	defer resp2.Body.Close()
	if resp2.StatusCode != http.StatusOK {
		t.Fatalf("marked status = %d, want 200", resp2.StatusCode)
	}
	if n, err := tr.Count(); err != nil || n != 1 {
		t.Fatalf("recorded %d exchanges (err %v) for the marked request, want 1", n, err)
	}
}

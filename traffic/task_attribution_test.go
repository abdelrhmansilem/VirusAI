package traffic

import (
	"encoding/base64"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/abdelrhmansilem/virusai/egress"
	mproxy "github.com/lqqyt2423/go-mitmproxy/proxy"
)

func markerAuth(taskID string) string {
	return "Basic " + base64.StdEncoding.EncodeToString([]byte(egress.PaceUser+":"+taskID))
}

func attributionFlow(method, rawURL, auth string, conn *mproxy.ClientConn) *mproxy.Flow {
	u, _ := url.Parse(rawURL)
	h := http.Header{}
	if auth != "" {
		h.Set("Proxy-Authorization", auth)
	}
	return &mproxy.Flow{
		Request:     &mproxy.Request{Method: method, URL: u, Proto: "HTTP/1.1", Header: h},
		ConnContext: &mproxy.ConnContext{ClientConn: conn},
	}
}

// TestSinkToScopeGateTaskAttribution drives the real addon hooks in their real
// order (sink = Addons[0], scope gate = Addons[1]). It proves FR-A at the proxy:
// the marker written by production egress becomes X-VirusAI-Task, the gate keys
// on THAT task, and the header is stripped before forwarding. No header is
// hand-injected at the gate — the only input is the Proxy-Authorization marker.
func TestSinkToScopeGateTaskAttribution(t *testing.T) {
	s := &sink{}
	// The loader mirrors the fail-closed per-task loader: each host is allowed
	// only for its own task. No global active task is consulted.
	var seenHint string
	g := &scopeGate{}
	g.SetLoaderWithTask(func(host, hint string) (bool, string, error) {
		seenHint = hint
		if (hint == "task-A" && host == "a.example") || (hint == "task-B" && host == "b.example") {
			return true, "", nil
		}
		return false, "host not in task scope", nil
	})

	connA := &mproxy.ClientConn{}
	connA.Id[0] = 1
	connB := &mproxy.ClientConn{}
	connB.Id[0] = 2

	// CONNECT opens each HTTPS tunnel carrying that task's marker (captured
	// before the sink deletes Proxy-Authorization).
	for _, tc := range []struct {
		conn   *mproxy.ClientConn
	 taskID string
	}{
		{connA, "task-A"},
		{connB, "task-B"},
	} {
		cf := attributionFlow(http.MethodConnect, "//a.example:443", markerAuth(tc.taskID), tc.conn)
		s.Requestheaders(cf)
		if cf.Request.Header.Get("Proxy-Authorization") != "" {
			t.Fatal("Proxy-Authorization survived the sink on CONNECT")
		}
		if cf.Request.Header.Get("X-VirusAI-Task") != "" {
			t.Fatal("X-VirusAI-Task must not be set on CONNECT")
		}
	}

	// A -> a.example: allowed; header present at the gate, stripped after.
	fa := attributionFlow(http.MethodGet, "http://a.example/", "", connA)
	s.Requestheaders(fa)
	if got := fa.Request.Header.Get("X-VirusAI-Task"); got != "task-A" {
		t.Fatalf("sink set X-VirusAI-Task = %q, want task-A", got)
	}
	g.Requestheaders(fa)
	if seenHint != "task-A" {
		t.Fatalf("gate saw hint %q, want task-A", seenHint)
	}
	assertPassed(t, fa)
	if fa.Request.Header.Get("X-VirusAI-Task") != "" {
		t.Fatal("X-VirusAI-Task reached the target: not stripped at the gate")
	}

	// B -> a.example: denied, even though A is the only other active connection.
	fb := attributionFlow(http.MethodGet, "http://a.example/", "", connB)
	s.Requestheaders(fb)
	if got := fb.Request.Header.Get("X-VirusAI-Task"); got != "task-B" {
		t.Fatalf("sink set X-VirusAI-Task = %q, want task-B", got)
	}
	g.Requestheaders(fb)
	if seenHint != "task-B" {
		t.Fatalf("gate saw hint %q, want task-B", seenHint)
	}
	assertDenied(t, fb, "host not in task scope")
	if fb.Request.Header.Get("X-VirusAI-Task") != "" {
		t.Fatal("X-VirusAI-Task survived a denied request")
	}

	// Plain HTTP: the marker rides on the first GET itself (no CONNECT), and a
	// disconnect forgets the attribution so a recycled connection cannot inherit it.
	connC := &mproxy.ClientConn{}
	connC.Id[0] = 3
	fc := attributionFlow(http.MethodGet, "http://b.example/", markerAuth("task-B"), connC)
	s.Requestheaders(fc)
	if got := fc.Request.Header.Get("X-VirusAI-Task"); got != "task-B" {
		t.Fatalf("plain-HTTP sink set X-VirusAI-Task = %q, want task-B", got)
	}
	g.Requestheaders(fc)
	assertPassed(t, fc)
	s.ClientDisconnected(connC)
	fd := attributionFlow(http.MethodGet, "http://b.example/", "", connC)
	s.Requestheaders(fd)
	if fd.Request.Header.Get("X-VirusAI-Task") != "" {
		t.Fatal("disconnected connection kept its task attribution")
	}

	// No marker at all -> no header -> empty hint -> denied (no global fallback).
	connD := &mproxy.ClientConn{}
	connD.Id[0] = 4
	fe := attributionFlow(http.MethodGet, "http://a.example/", "", connD)
	s.Requestheaders(fe)
	g.Requestheaders(fe)
	if seenHint != "" {
		t.Fatalf("un-attributed request produced hint %q, want empty", seenHint)
	}
	assertDenied(t, fe, "host not in task scope")
}

// TestForgedTaskHeaderCannotInjectAttribution is the negative trust test the
// FR-A proof lacked. A non-cooperative client (or a task's Bash tool overriding
// the proxy URL) sends a forged task-header naming a VALID task but NO pace
// marker. The sink must delete the client value before it can reach the gate;
// with no marker it sets none, so the gate sees an empty hint and the
// fail-closed loader denies "no task attribution". The loader would ALLOW the
// forged value if it leaked through, so this test fails without the sink delete.
func TestForgedTaskHeaderCannotInjectAttribution(t *testing.T) {
	for _, header := range []string{"X-VirusAI-Task", "X-Task-ID"} {
		t.Run(header, func(t *testing.T) {
			s := &sink{}
			var seenHint string
			g := &scopeGate{}
			g.SetLoaderWithTask(func(host, hint string) (bool, string, error) {
				seenHint = hint
				if hint == "" {
					return false, "no task attribution", nil
				}
				// If the forged header leaked through, it would be admitted
				// against task-A's scope (a.example) — proving the trust break.
				if hint == "task-A" && host == "a.example" {
					return true, "", nil
				}
				return false, "host not in task scope", nil
			})

			conn := &mproxy.ClientConn{}
			conn.Id[0] = 9
			f := attributionFlow(http.MethodGet, "http://a.example/", "", conn)
			f.Request.Header.Set(header, "task-A") // forged, no pace marker

			s.Requestheaders(f)
			if got := f.Request.Header.Get("X-VirusAI-Task"); got != "" {
				t.Fatalf("sink let forged task header survive as X-VirusAI-Task: %q", got)
			}
			if got := f.Request.Header.Get("X-Task-ID"); got != "" {
				t.Fatalf("sink let forged task header survive as X-Task-ID: %q", got)
			}
			g.Requestheaders(f)
			if seenHint != "" {
				t.Fatalf("gate saw hint %q from forged %s, want empty", seenHint, header)
			}
			assertDenied(t, f, "no task attribution")
		})
	}
}

// TestScopeGateExemptPathStripsTaskHeaders is the negative leak test the FR-A
// proof lacked. A marked request to an exempt authority (a configured LLM host)
// gets X-VirusAI-Task from the sink. Although the gate admits it via the exempt
// early-return, the strip must still run first so the header reaches neither
// the exempt target nor the recording sink (traffic.go Response hook).
func TestScopeGateExemptPathStripsTaskHeaders(t *testing.T) {
	s := &sink{}
	g := &scopeGate{}
	// Deny-everything loader: only the exact exemption can admit the request.
	g.SetLoaderWithTask(func(host, hint string) (bool, string, error) {
		return false, "host not in task scope", nil
	})
	g.SetExempt(func(authority string) bool {
		return strings.EqualFold(authority, "api.llm.test:443")
	})

	conn := &mproxy.ClientConn{}
	conn.Id[0] = 11
	// Marked CONNECT stamps the connection with the producing task ID.
	cf := attributionFlow(http.MethodConnect, "//api.llm.test:443", markerAuth("task-A"), conn)
	s.Requestheaders(cf)

	// Marked request to the exempt LLM host: the sink sets the task header.
	f := attributionFlow(http.MethodGet, "https://api.llm.test:443/v1/chat", "", conn)
	s.Requestheaders(f)
	if got := f.Request.Header.Get("X-VirusAI-Task"); got != "task-A" {
		t.Fatalf("sink set X-VirusAI-Task = %q, want task-A", got)
	}

	g.Requestheaders(f)
	assertPassed(t, f) // exempt target is admitted
	// But the task headers must be absent from the forwarded request.
	if got := f.Request.Header.Get("X-VirusAI-Task"); got != "" {
		t.Fatalf("X-VirusAI-Task reached the exempt target: %q", got)
	}
	if got := f.Request.Header.Get("X-Task-ID"); got != "" {
		t.Fatalf("X-Task-ID reached the exempt target: %q", got)
	}
}

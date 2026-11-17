package traffic

import (
	"encoding/base64"
	"net/http"
	"net/url"
	"testing"

	"github.com/virusboda/virusai/egress"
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

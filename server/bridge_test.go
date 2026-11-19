package server

// Phase 014 T-04 — G-auth matrix for the loopback desktop bridge.
//
// The four reject cases (missing token, wrong token, non-loopback peer, second
// socket) are proven, plus accept with a valid loopback+Bearer handshake, an
// in-flight call failing fast on disconnect, the 0600 token file and its
// deletion, and the "token never appears in logs" invariant.

import (
	"bytes"
	"context"
	"encoding/json"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

// newBridgeServer builds a real Server with the harness used across server/
// tests (NewManager + cancelled-ctx New + stopTestServer at teardown) and
// installs the supplied bridge token.
func newBridgeServer(t *testing.T, token string) *Server {
	t.Helper()
	skipWithoutDSN(t)
	m, err := NewManager(t.TempDir(), "")
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	t.Cleanup(func() { m.Close() })
	td := t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())
	s := New(ctx, m, td, td, td)
	t.Cleanup(func() { stopTestServer(t, s, cancel) })
	s.SetBridgeToken(token)
	return s
}

// bridgeRequest builds a direct-handler request with a loopback peer. The
// httptest default RemoteAddr is 192.0.2.1 (non-loopback), so it is overridden.
func bridgeRequest(method, target string) *http.Request {
	r := httptest.NewRequest(method, target, nil)
	r.RemoteAddr = "127.0.0.1:45678"
	r.Host = "127.0.0.1:8790"
	return r
}

func dialBridge(t *testing.T, ts *httptest.Server, token string) *websocket.Conn {
	t.Helper()
	u := "ws" + strings.TrimPrefix(ts.URL, "http") + "/api/desktop-bridge"
	h := http.Header{}
	h.Set("Authorization", "Bearer "+token)
	c, resp, err := websocket.DefaultDialer.Dial(u, h)
	if err != nil {
		status := 0
		if resp != nil {
			status = resp.StatusCode
		}
		t.Fatalf("dial bridge (status %d): %v", status, err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c
}

// TestBridgeAuthRejections covers three of the four reject cases that do not
// need a live socket: missing token, wrong token, and non-loopback peer. It
// also covers spoofed forwarding headers/Host and a token in the query string.
func TestBridgeAuthRejections(t *testing.T) {
	const token = "a1b2c3d4-a5b6-test-token"
	s := newBridgeServer(t, token)

	cases := []struct {
		name string
		req  func() *http.Request
		want int
	}{
		{
			name: "missing token",
			req: func() *http.Request {
				return bridgeRequest(http.MethodGet, "/api/desktop-bridge")
			},
			want: http.StatusUnauthorized,
		},
		{
			name: "wrong token",
			req: func() *http.Request {
				r := bridgeRequest(http.MethodGet, "/api/desktop-bridge")
				r.Header.Set("Authorization", "Bearer definitely-wrong")
				return r
			},
			want: http.StatusUnauthorized,
		},
		{
			name: "non-loopback peer",
			req: func() *http.Request {
				r := bridgeRequest(http.MethodGet, "/api/desktop-bridge")
				r.RemoteAddr = "203.0.113.7:4444"
				r.Header.Set("Authorization", "Bearer "+token)
				return r
			},
			want: http.StatusForbidden,
		},
		{
			name: "spoofed X-Forwarded-For",
			req: func() *http.Request {
				r := bridgeRequest(http.MethodGet, "/api/desktop-bridge")
				r.Header.Set("Authorization", "Bearer "+token)
				r.Header.Set("X-Forwarded-For", "203.0.113.9")
				return r
			},
			want: http.StatusForbidden,
		},
		{
			name: "spoofed Host",
			req: func() *http.Request {
				r := bridgeRequest(http.MethodGet, "/api/desktop-bridge")
				r.Host = "evil.example:8790"
				r.Header.Set("Authorization", "Bearer "+token)
				return r
			},
			want: http.StatusForbidden,
		},
		{
			name: "spoofed Forwarded header",
			req: func() *http.Request {
				r := bridgeRequest(http.MethodGet, "/api/desktop-bridge")
				r.Header.Set("Authorization", "Bearer "+token)
				r.Header.Set("Forwarded", "for=203.0.113.11")
				return r
			},
			want: http.StatusForbidden,
		},
		{
			name: "token in query string",
			req: func() *http.Request {
				r := bridgeRequest(http.MethodGet, "/api/desktop-bridge?token="+token)
				return r
			},
			want: http.StatusForbidden,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			s.desktopBridge(rec, tc.req())
			if rec.Code != tc.want {
				t.Fatalf("status = %d, want %d (body %q)", rec.Code, tc.want, rec.Body.String())
			}
		})
	}
}

// TestBridgeAcceptAndRoundtrip proves a valid loopback+Bearer handshake is
// accepted through the real Handler() (so requireAuth really exempts the
// route), and that one op envelope produces the matching response.
func TestBridgeAcceptAndRoundtrip(t *testing.T) {
	const token = "loopback-valid-token-4e5f"
	s := newBridgeServer(t, token)
	ts := httptest.NewServer(s.Handler())
	defer ts.Close()
	c := dialBridge(t, ts, token)

	got := make(chan bridgeCall, 1)
	go func() {
		_, data, err := c.ReadMessage()
		if err != nil {
			close(got)
			return
		}
		var call bridgeCall
		if err := json.Unmarshal(data, &call); err != nil {
			close(got)
			return
		}
		got <- call
		resp := bridgeResponse{ID: call.ID, OK: true, Result: json.RawMessage(`"pong"`)}
		b, _ := json.Marshal(resp)
		_ = c.WriteMessage(websocket.TextMessage, b)
	}()

	result, err := s.BridgeCall(context.Background(), "ping", map[string]any{"n": 1})
	if err != nil {
		t.Fatalf("BridgeCall: %v", err)
	}
	if string(result) != `"pong"` {
		t.Fatalf("result = %s, want \"pong\"", result)
	}
	select {
	case call := <-got:
		if call.Op != "ping" || call.ID == "" {
			t.Fatalf("envelope = %+v, want op=ping and a non-empty id", call)
		}
		if !bytes.Contains(call.Args, []byte(`"n":1`)) {
			t.Fatalf("args = %s, want n=1", call.Args)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("desktop never received the call envelope")
	}
}

// TestBridgeRejectsSecondSocket is the fourth reject case: only one live
// bridge socket is allowed.
func TestBridgeRejectsSecondSocket(t *testing.T) {
	const token = "second-socket-token-7788"
	s := newBridgeServer(t, token)
	ts := httptest.NewServer(s.Handler())
	defer ts.Close()
	_ = dialBridge(t, ts, token) // first socket stays open

	u := "ws" + strings.TrimPrefix(ts.URL, "http") + "/api/desktop-bridge"
	h := http.Header{}
	h.Set("Authorization", "Bearer "+token)
	_, resp, err := websocket.DefaultDialer.Dial(u, h)
	if err == nil {
		t.Fatal("second bridge socket was accepted")
	}
	if resp == nil || resp.StatusCode != http.StatusConflict {
		t.Fatalf("second socket status = %v, want 409", resp)
	}
}

// TestBridgeInFlightFailsFastOnDisconnect proves an in-flight call is failed
// with the typed desktop_unavailable error as soon as the socket drops.
func TestBridgeInFlightFailsFastOnDisconnect(t *testing.T) {
	const token = "disconnect-token-99aa"
	s := newBridgeServer(t, token)
	ts := httptest.NewServer(s.Handler())
	defer ts.Close()
	c := dialBridge(t, ts, token)

	// Read the call envelope but do not answer it — leave the call in flight.
	called := make(chan struct{})
	go func() {
		_, _, err := c.ReadMessage()
		if err == nil {
			close(called)
		}
	}()

	type outcome struct {
		res json.RawMessage
		err error
	}
	done := make(chan outcome, 1)
	go func() {
		res, err := s.BridgeCall(context.Background(), "slow_op", nil)
		done <- outcome{res, err}
	}()

	select {
	case <-called:
	case <-time.After(3 * time.Second):
		t.Fatal("call envelope never reached the desktop")
	}

	_ = c.Close() // simulate the desktop process disappearing mid-call

	select {
	case o := <-done:
		if o.err == nil {
			t.Fatalf("in-flight call returned %s, want desktop_unavailable", o.res)
		}
		if code := BridgeErrorCode(o.err); code != "desktop_unavailable" {
			t.Fatalf("error code = %q, want desktop_unavailable (err: %v)", code, o.err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("in-flight call did not fail fast on disconnect")
	}

	// A later call with no socket must also fail fast, not hang.
	start := time.Now()
	_, err := s.BridgeCall(context.Background(), "after_disconnect", nil)
	if BridgeErrorCode(err) != "desktop_unavailable" {
		t.Fatalf("post-disconnect error = %v, want desktop_unavailable", err)
	}
	if time.Since(start) > 2*time.Second {
		t.Fatal("post-disconnect call blocked instead of failing fast")
	}
}

// TestBridgeTokenFileModeAndDeletion asserts the 0600 mode and that shutdown
// deletion removes the file. On Windows POSIX bits cannot be expressed (Chmod
// only toggles read-only), so the exact-bit assertion is POSIX-only.
func TestBridgeTokenFileModeAndDeletion(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "bridge.json")
	token, err := MintBridgeToken()
	if err != nil {
		t.Fatalf("MintBridgeToken: %v", err)
	}
	if len(token) != bridgeTokenBytes*2 {
		t.Fatalf("token length = %d, want %d hex chars", len(token), bridgeTokenBytes*2)
	}
	if err := WriteBridgeTokenFile(p, token); err != nil {
		t.Fatalf("WriteBridgeTokenFile: %v", err)
	}
	ok, err := BridgeTokenFileModeOK(p)
	if err != nil || !ok {
		t.Fatalf("mode check = %v, %v; want true, nil", ok, err)
	}
	if runtime.GOOS != "windows" {
		fi, _ := os.Stat(p)
		if got := fi.Mode().Perm(); got != 0o600 {
			t.Fatalf("file mode = %o, want 0600", got)
		}
	}
	data, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("read token file: %v", err)
	}
	var doc struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatalf("token file is not JSON: %v (%s)", err, data)
	}
	if doc.Token != token {
		t.Fatal("token file field does not match the minted token")
	}
	if err := RemoveBridgeTokenFile(p); err != nil {
		t.Fatalf("RemoveBridgeTokenFile: %v", err)
	}
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Fatalf("token file still present after deletion (stat err %v)", err)
	}
	// Deleting twice is a no-op, as a shutdown defer may run after a failure.
	if err := RemoveBridgeTokenFile(p); err != nil {
		t.Fatalf("second RemoveBridgeTokenFile: %v", err)
	}
}

// TestBridgeTokenNeverLogged proves the run token is not written to the log
// sink on a rejected handshake (nor in any error message produced here).
func TestBridgeTokenNeverLogged(t *testing.T) {
	const secret = "NEVER-LOG-THIS-TOKEN-5f8e2c1b"
	var buf bytes.Buffer
	old := log.Writer()
	log.SetOutput(&buf)
	defer log.SetOutput(old)

	s := newBridgeServer(t, secret)
	r := bridgeRequest(http.MethodGet, "/api/desktop-bridge")
	r.Header.Set("Authorization", "Bearer wrong-token")
	rec := httptest.NewRecorder()
	s.desktopBridge(rec, r)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", rec.Code)
	}

	log.SetOutput(old)
	if strings.Contains(buf.String(), secret) {
		t.Fatal("run token appeared in the log sink")
	}
	if strings.Contains(rec.Body.String(), secret) {
		t.Fatal("run token appeared in the HTTP error body")
	}
}

func TestBridgeErrorCode(t *testing.T) {
	if got := BridgeErrorCode(ErrDesktopUnavailable); got != "desktop_unavailable" {
		t.Fatalf("code = %q", got)
	}
	if got := BridgeErrorCode(context.Canceled); got != "" {
		t.Fatalf("unrelated error code = %q, want empty", got)
	}
}

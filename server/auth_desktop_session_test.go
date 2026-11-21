package server

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// The desktop auto-login endpoint answers the local shell only, consumes its
// token exactly once, and mints a normal session cookie: the operator never
// sees a login form on their own machine, while web mode keeps the login page.
func TestDesktopSessionAutoLogin(t *testing.T) {
	s := &Server{jwtKey: make([]byte, 32)}
	s.mintDesktopSessionToken()

	// The token travels the engine log, not the API, so read it from the field.
	s.desktopMu.Lock()
	tok := s.desktopToken
	s.desktopMu.Unlock()
	if tok == "" {
		t.Fatal("no desktop token minted")
	}

	req := httptest.NewRequest(http.MethodGet, "/api/auth/desktop-session?token="+tok, nil)
	req.RemoteAddr = "127.0.0.1:51344"
	rec := httptest.NewRecorder()
	s.authDesktopSession(rec, req)
	if rec.Code != http.StatusFound {
		t.Fatalf("first consume: status %d, want 302", rec.Code)
	}
	if loc := rec.Header().Get("Location"); loc != "/ide" {
		t.Fatalf("redirect %q, want /ide", loc)
	}
	cookies := rec.Result().Cookies()
	if len(cookies) == 0 || cookies[0].Value == "" {
		t.Fatal("no session cookie set on consume")
	}

	// A replay — same token, fresh request — is refused.
	rec2 := httptest.NewRecorder()
	req2 := httptest.NewRequest(http.MethodGet, "/api/auth/desktop-session?token="+tok, nil)
	req2.RemoteAddr = "127.0.0.1:51344"
	s.authDesktopSession(rec2, req2)
	if rec2.Code != http.StatusForbidden {
		t.Fatalf("replay: status %d, want 403", rec2.Code)
	}

	// A wrong token from loopback is refused too.
	rec3 := httptest.NewRecorder()
	req3 := httptest.NewRequest(http.MethodGet, "/api/auth/desktop-session?token=deadbeef", nil)
	req3.RemoteAddr = "127.0.0.1:51344"
	s.authDesktopSession(rec3, req3)
	if rec3.Code != http.StatusForbidden {
		t.Fatalf("wrong token: status %d, want 403", rec3.Code)
	}

	// A non-loopback peer is refused even with a freshly minted token.
	s.mintDesktopSessionToken()
	s.desktopMu.Lock()
	tok2 := s.desktopToken
	s.desktopMu.Unlock()
	rec4 := httptest.NewRecorder()
	req4 := httptest.NewRequest(http.MethodGet, "/api/auth/desktop-session?token="+tok2, nil)
	req4.RemoteAddr = "192.0.2.9:51344"
	s.authDesktopSession(rec4, req4)
	if rec4.Code != http.StatusForbidden {
		t.Fatalf("remote peer: status %d, want 403", rec4.Code)
	}

	// A token minted longer than the TTL ago is refused.
	s.mintDesktopSessionToken()
	s.desktopMu.Lock()
	tok3 := s.desktopToken
	s.desktopTokenAt = time.Now().Add(-11 * time.Minute)
	s.desktopMu.Unlock()
	rec5 := httptest.NewRecorder()
	req5 := httptest.NewRequest(http.MethodGet, "/api/auth/desktop-session?token="+tok3, nil)
	req5.RemoteAddr = "127.0.0.1:51344"
	s.authDesktopSession(rec5, req5)
	if rec5.Code != http.StatusForbidden {
		t.Fatalf("expired token: status %d, want 403", rec5.Code)
	}
}

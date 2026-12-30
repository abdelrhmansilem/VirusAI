package server

import (
	"net/http/httptest"
	"strings"
	"testing"
)

// rateLimitServer builds a Server with the three auth limiters on a fake clock
// and no data source: every request that clears its limiter answers 503 from the
// PostgreSQL check, so a 429 here can only come from the limiter.
func rateLimitServer(clk *fakeClock) *Server {
	return &Server{
		m:               &Manager{},
		jwtKey:          []byte("0123456789abcdef0123456789abcdef"),
		loginLimit:      newLoginLimiter(clk.now),
		authInitLimit:   newLoginLimiterWithMax(clk.now, authInitMaxAttempts),
		authChangeLimit: newLoginLimiterWithMax(clk.now, authChangeMaxAttempts),
	}
}

func postAuth(s *Server, handler func(*Server, *httptest.ResponseRecorder, string), body string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	handler(s, w, body)
	return w
}

func authInitOnce(s *Server, w *httptest.ResponseRecorder, body string) {
	s.authInit(w, httptest.NewRequest("POST", "/api/auth/init", strings.NewReader(body)))
}

func authChangeOnce(s *Server, w *httptest.ResponseRecorder, body string) {
	s.authChangePassword(w, httptest.NewRequest("POST", "/api/auth/change-password", strings.NewReader(body)))
}

// The setup endpoint allows five attempts per IP per minute (FR-03): the sixth
// is refused with 429 and a Retry-After, so an unauthenticated caller cannot
// keep guessing the setup token or the password.
func TestAuthInitLimitedToFiveAttemptsPerMinute(t *testing.T) {
	clk := newFakeClock()
	s := rateLimitServer(clk)
	body := `{"password":"correct horse battery","setup_token":"0000"}`

	for i := 1; i <= authInitMaxAttempts; i++ {
		if w := postAuth(s, authInitOnce, body); w.Code == 429 {
			t.Fatalf("attempt %d of %d was rate limited early: %s", i, authInitMaxAttempts, w.Body.String())
		}
	}

	w := postAuth(s, authInitOnce, body)
	if w.Code != 429 {
		t.Fatalf("attempt %d: status=%d want 429; body=%s", authInitMaxAttempts+1, w.Code, w.Body.String())
	}
	if got := w.Header().Get("Retry-After"); got == "" {
		t.Fatal("429 without a Retry-After header")
	}
	if !strings.Contains(w.Body.String(), "Too many setup attempts") {
		t.Fatalf("unexpected 429 body: %s", w.Body.String())
	}

	// The window is one minute: once it passes, the IP is allowed again.
	clk.advance(loginMaxBlock)
	if w := postAuth(s, authInitOnce, body); w.Code == 429 {
		t.Fatalf("still rate limited after the block expired: %s", w.Body.String())
	}
}

// A password change allows ten attempts per IP per minute (FR-03); the eleventh
// is refused with 429 and a Retry-After.
func TestAuthChangePasswordLimitedToTenAttemptsPerMinute(t *testing.T) {
	clk := newFakeClock()
	s := rateLimitServer(clk)
	body := `{"current_password":"old","new_password":"correct horse battery"}`

	for i := 1; i <= authChangeMaxAttempts; i++ {
		if w := postAuth(s, authChangeOnce, body); w.Code == 429 {
			t.Fatalf("attempt %d of %d was rate limited early: %s", i, authChangeMaxAttempts, w.Body.String())
		}
	}

	w := postAuth(s, authChangeOnce, body)
	if w.Code != 429 {
		t.Fatalf("attempt %d: status=%d want 429; body=%s", authChangeMaxAttempts+1, w.Code, w.Body.String())
	}
	if got := w.Header().Get("Retry-After"); got == "" {
		t.Fatal("429 without a Retry-After header")
	}
}

// Each endpoint keeps its own budget: exhausting the setup endpoint must not
// lock the operator out of a password change, or of login.
func TestAuthEndpointLimitsAreIndependent(t *testing.T) {
	clk := newFakeClock()
	s := rateLimitServer(clk)
	initBody := `{"password":"correct horse battery","setup_token":"0000"}`

	for i := 0; i <= authInitMaxAttempts; i++ { // one past the cap
		postAuth(s, authInitOnce, initBody)
	}
	if w := postAuth(s, authInitOnce, initBody); w.Code != 429 {
		t.Fatalf("setup endpoint not limited: status=%d", w.Code)
	}

	if w := postAuth(s, authChangeOnce, `{"current_password":"old","new_password":"correct horse battery"}`); w.Code == 429 {
		t.Fatalf("a blocked setup endpoint also blocked change-password: %s", w.Body.String())
	}

	// And a per-minute window: the counter resets after the block, so a client
	// that behaves comes back rather than being locked out for good.
	clk.advance(loginMaxBlock)
	if w := postAuth(s, authInitOnce, initBody); w.Code == 429 {
		t.Fatalf("setup endpoint still limited after its window: %s", w.Body.String())
	}
}

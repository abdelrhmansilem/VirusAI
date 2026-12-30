package server

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"

	"github.com/abdelrhmansilem/virusai/config"
)

const (
	jwtKeyFilename = "jwt.key"
	authPassKey    = "auth.password_hash"
	jwtTTL         = 7 * 24 * time.Hour

	// The lower bound matches the setup page's frontend validation — validation that
	// lives only in the frontend is as good as none: hitting the API directly bypasses
	// it. The upper bound is bcrypt's hard limit: past 72 bytes GenerateFromPassword returns ErrPasswordTooLong; rejecting early beats a cryptic "password encryption failed".
	// Both apply to new passwords only (init, change-password); login never checks
	// length, so passwords set under the old 8-character minimum still log in.
	minPasswordRunes = 12
	maxPasswordBytes = 72

	// Per-IP attempt caps for the password endpoints (FR-03). They reuse the login
	// limiter's window and backoff, but each endpoint keeps its own budget, so a
	// flood of setup attempts cannot lock the operator out of a password change.
	authInitMaxAttempts   = 5  // POST /api/auth/init
	authChangeMaxAttempts = 10 // POST /api/auth/change-password
)

// errDataSourceUnavailable is the uniform reply when a password-related read fails.
// These handlers must never mistake a failed read for "not set": authInit once let an
// unauthenticated request through on a database error, overwriting the admin password.
const errDataSourceUnavailable = "Data source temporarily unavailable, please retry later"

// validatePassword returns an empty string when passing, otherwise a reason ready to show the user.
func validatePassword(pw string) string {
	if utf8.RuneCountInString(pw) < minPasswordRunes {
		return fmt.Sprintf("Password must be at least %d characters", minPasswordRunes)
	}
	if len(pw) > maxPasswordBytes {
		return fmt.Sprintf("Password must not exceed %d bytes", maxPasswordBytes)
	}
	return ""
}

// jwtLegacyBaseDir is the second legacy key location (the executable's directory,
// where releases before VIRUSAI_JWT_KEY_DIR wrote the key). A var so tests can point it
// at a temp dir.
var jwtLegacyBaseDir = config.BaseDir

// newJWTKey returns a fresh signing key: 32 crypto-random bytes encoded as base64
// text. The text encoding matches what loadOrCreateJWTKey reads back from disk, so
// a rotated key survives a restart, and 32 random bytes give 256 bits of entropy
// without the per-character modulo bias of the old rand.Int generator.
func newJWTKey() ([]byte, error) {
	raw := make([]byte, 32)
	if _, err := io.ReadFull(rand.Reader, raw); err != nil {
		return nil, err
	}
	return []byte(base64.StdEncoding.EncodeToString(raw)), nil
}

// loadOrCreateJWTKey reads the base64-encoded 32-byte signing key from keyDir/jwt.key. keyDir is
// VIRUSAI_JWT_KEY_DIR (the /app/keys volume in Docker) or the project base dir, NOT
// the browsable workspace root (dataDir) — the signing key must never be
// listable/downloadable via the file manager. When keyDir/jwt.key is missing, a key
// at dataDir/jwt.key, then at BaseDir()/jwt.key, is migrated (key preserved, so
// sessions stay valid) and the old file removed. Otherwise a random key is
// generated. An existing key file is never overwritten.
func loadOrCreateJWTKey(keyDir, dataDir string) ([]byte, error) {
	if err := os.MkdirAll(keyDir, 0o700); err != nil {
		return nil, fmt.Errorf("create jwt key dir: %w", err)
	}
	path := filepath.Join(keyDir, jwtKeyFilename)
	if _, err := os.Stat(path); os.IsNotExist(err) {
		if err := migrateJWTKey(path, dataDir); err != nil {
			return nil, err
		}
	}
	data, err := os.ReadFile(path)
	if err == nil {
		key := strings.TrimSpace(string(data))
		if len(key) < 32 {
			return nil, fmt.Errorf("jwt key %s is shorter than 32 bytes; fix or remove it (it is never overwritten)", path)
		}
		return []byte(key), nil
	}
	if !os.IsNotExist(err) {
		return nil, fmt.Errorf("read jwt key: %w", err)
	}
	key, err := newJWTKey()
	if err != nil {
		return nil, fmt.Errorf("generate jwt key: %w", err)
	}
	if err := writeNewJWTKey(path, key); err != nil {
		return nil, fmt.Errorf("write jwt key: %w", err)
	}
	log.Printf("[auth] new JWT key written to %s", path)
	return key, nil
}

// migrateJWTKey copies the first legacy key found (dataDir, then BaseDir) to dst
// and removes the old file. Candidates equal to dst are skipped.
func migrateJWTKey(dst, dataDir string) error {
	for _, src := range []string{
		filepath.Join(dataDir, jwtKeyFilename),
		filepath.Join(jwtLegacyBaseDir(), jwtKeyFilename),
	} {
		if samePath(src, dst) {
			continue
		}
		data, err := os.ReadFile(src)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			log.Printf("[auth] cannot read legacy JWT key %s: %v", src, err)
			continue
		}
		if err := writeNewJWTKey(dst, data); err != nil {
			return fmt.Errorf("migrate jwt key from %s: %w", src, err)
		}
		if err := os.Remove(src); err != nil {
			log.Printf("[auth] JWT key copied to %s but the old file %s could not be removed: %v", dst, src, err)
		}
		log.Printf("[auth] JWT key migrated from %s to %s", src, dst)
		return nil
	}
	return nil
}

// writeNewJWTKey creates path with mode 0600, failing if it already exists.
func writeNewJWTKey(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		_ = os.Remove(path)
		return err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(path)
		return err
	}
	return nil
}

func samePath(a, b string) bool {
	if absA, err := filepath.Abs(a); err == nil {
		a = absA
	}
	if absB, err := filepath.Abs(b); err == nil {
		b = absB
	}
	return a == b
}

// signJWT issues a 7-day HS256 token for user VirusAI.
func signJWT(key []byte) (string, error) {
	return jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.RegisteredClaims{
		Subject:   "VirusAI",
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(jwtTTL)),
		IssuedAt:  jwt.NewNumericDate(time.Now()),
	}).SignedString(key)
}

// verifyJWT returns true when tokenStr is a valid, non-expired HS256 token.
func verifyJWT(tokenStr string, key []byte) bool {
	t, err := jwt.Parse(tokenStr, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method")
		}
		return key, nil
	})
	return err == nil && t.Valid
}

// jwtSubject returns the subject of tokenStr when it is a valid, non-expired
// HS256 token, and "" otherwise.
func jwtSubject(tokenStr string, key []byte) string {
	var claims jwt.RegisteredClaims
	t, err := jwt.ParseWithClaims(tokenStr, &claims, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method")
		}
		return key, nil
	})
	if err != nil || !t.Valid {
		return ""
	}
	return claims.Subject
}

func (s *Server) getJWTKey() []byte {
	s.jwtMu.RLock()
	defer s.jwtMu.RUnlock()
	return s.jwtKey
}

// rotateJWTKey issues a new signing key and persists it before swapping it in.
// The order matters: writing first means a failed write leaves the previous key
// in memory AND on disk, so a restart cannot bring back a key that was already
// retired, and sessions signed with the old key keep working instead of
// breaking at the next restart with no explanation. The previous version
// ignored the write error entirely, so a read-only or full key directory
// produced a key that lived only in memory.
func (s *Server) rotateJWTKey() (string, error) {
	key, err := newJWTKey()
	if err != nil {
		return "", err
	}
	s.jwtMu.RLock()
	keyDir := s.keyDir
	s.jwtMu.RUnlock()
	if keyDir != "" {
		if err := writeJWTKeyAtomic(filepath.Join(keyDir, jwtKeyFilename), key); err != nil {
			return "", fmt.Errorf("persist rotated jwt key: %w", err)
		}
	}
	s.jwtMu.Lock()
	s.jwtKey = key
	s.jwtMu.Unlock()
	return signJWT(key)
}

// writeJWTKeyAtomic replaces path with data through a temporary file in the
// same directory, so no reader ever sees a half-written key and the file keeps
// mode 0600 (os.CreateTemp creates it that way). The rename is atomic on one
// filesystem, which keyDir always is because the temp file lives inside it.
func writeJWTKeyAtomic(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".jwt.key-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp) // no-op once the rename below succeeds
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// approver is who a human decision is recorded for: the subject of the
// request's session token.
func (s *Server) approver(r *http.Request) string {
	return jwtSubject(extractToken(r), s.getJWTKey())
}

// extractToken reads the JWT from Authorization: Bearer header,
// __Host-virusai_token / virusai_token cookie, or ?token= query param (restricted to SSE / WebSocket routes).
func extractToken(r *http.Request) string {
	if h := r.Header.Get("Authorization"); strings.HasPrefix(h, "Bearer ") {
		return strings.TrimPrefix(h, "Bearer ")
	}
	if c, err := r.Cookie("__Host-virusai_token"); err == nil && c.Value != "" {
		return c.Value
	}
	if c, err := r.Cookie("virusai_token"); err == nil && c.Value != "" {
		return c.Value
	}
	// Security hardening (FR-SH-015): ?token= query parameter is accepted ONLY
	// on streaming and websocket endpoints (SSE / WS). All other endpoints require
	// an Authorization header or session cookie to prevent token leakage in URLs and logs.
	if isStreamingOrWSRoute(r.URL.Path) {
		return r.URL.Query().Get("token")
	}
	return ""
}

// tokenInQueryRoutes are the exact paths that may carry the session token as
// ?token=, because the browser transport cannot set an Authorization header on
// them: Server-Sent Events (EventSource) and the terminal WebSocket. The list
// is explicit rather than suffix-based. A suffix rule silently covered any
// future route whose path happened to end in /stream, /events or /ws, and it
// let a token ride in a URL (and therefore into logs, history and Referer) on
// routes that never needed it.
var tokenInQueryRoutes = map[string]bool{
	"/api/logs/stream":                 true,
	"/api/traffic/stream":              true,
	"/api/exploration/activity/stream": true,
	"/api/events":                      true, // legacy SSE alias kept for older clients
	"/api/pty":                         true, // terminal WebSocket
	"/api/terminal/ws":                 true, // legacy terminal WebSocket alias
}

// isStreamingOrWSRoute reports whether path may authenticate with ?token=.
// Routes are dual-mounted under /api/v1, so the version prefix is normalised
// away before matching, and the two parameterised SSE routes are matched by
// shape (/api/findings/{id}/events and /api/side-questions/{id}/events).
func isStreamingOrWSRoute(path string) bool {
	p := strings.ToLower(strings.TrimSuffix(path, "/"))
	if p == "" {
		return false
	}
	if strings.HasPrefix(p, "/api/v1/") {
		p = "/api/" + strings.TrimPrefix(p, "/api/v1/")
	}
	if tokenInQueryRoutes[p] {
		return true
	}
	segs := strings.Split(strings.TrimPrefix(p, "/"), "/")
	return len(segs) == 4 && segs[0] == "api" && segs[2] != "" && segs[3] == "events" &&
		(segs[1] == "findings" || segs[1] == "side-questions")
}

// tokenCookieSecure reports whether the request arrived over TLS. Secure is set
// only then (or behind a TLS-terminating proxy that forwards
// X-Forwarded-Proto: https) so plain-HTTP LAN dev keeps working.
func tokenCookieSecure(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	xfp := r.Header.Get("X-Forwarded-Proto")
	if i := strings.IndexByte(xfp, ','); i >= 0 {
		xfp = xfp[:i] // first hop wins, e.g. "https, http"
	}
	return strings.EqualFold(strings.TrimSpace(xfp), "https")
}

// setTokenCookie issues the JWT as an HttpOnly cookie for the web client.
// Flags: Path=/, HttpOnly, SameSite=Strict, Max-Age=604800 (7 days, jwtTTL), and
// Secure only when tokenCookieSecure(r). The JSON {token:...} response is kept
// for Electron / other callers; the web client keeps the token in memory only.
func setTokenCookie(w http.ResponseWriter, r *http.Request, token string) {
	isSecure := tokenCookieSecure(r)
	http.SetCookie(w, &http.Cookie{
		Name:     "virusai_token",
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
		MaxAge:   int(jwtTTL / time.Second), // 604800
		Secure:   isSecure,
	})
	if isSecure {
		http.SetCookie(w, &http.Cookie{
			Name:     "__Host-virusai_token",
			Value:    token,
			Path:     "/",
			HttpOnly: true,
			SameSite: http.SameSiteStrictMode,
			MaxAge:   int(jwtTTL / time.Second),
			Secure:   true,
		})
	}
}

// POST /api/auth/logout clears the auth cookie. Exempt from requireAuth
// (/api/auth/*); clearing a cookie is harmless.
func (s *Server) authLogout(w http.ResponseWriter, r *http.Request) {
	isSecure := tokenCookieSecure(r)
	http.SetCookie(w, &http.Cookie{
		Name:     "virusai_token",
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
		MaxAge:   -1,
		Secure:   isSecure,
	})
	if isSecure {
		http.SetCookie(w, &http.Cookie{
			Name:     "__Host-virusai_token",
			Value:    "",
			Path:     "/",
			HttpOnly: true,
			SameSite: http.SameSiteStrictMode,
			MaxAge:   -1,
			Secure:   true,
		})
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

// GET /api/auth/me returns the current user derived from the session token,
// replacing client-side JWT parsing now that the token is HttpOnly.
func (s *Server) authMe(w http.ResponseWriter, r *http.Request) {
	tok := extractToken(r)
	if tok == "" || !verifyJWT(tok, s.getJWTKey()) {
		writeErr(w, 401, "Unauthorized")
		return
	}
	sub := jwtSubject(tok, s.getJWTKey())
	writeJSON(w, 200, map[string]any{"user": map[string]any{
		"id":       "1",
		"name":     sub,
		"username": sub,
		"email":    "",
		"avatar":   "",
		"role":     "operator",
	}})
}

// requireAuth wraps h with JWT validation.
// /api/auth/*, /api/v1/auth/*, /api/health, /api/v1/health, and /metrics are exempt.
func (s *Server) requireAuth(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		if strings.HasPrefix(p, "/api/auth/") ||
			strings.HasPrefix(p, "/api/v1/auth/") ||
			// Phase 014 T-04: the desktop bridge authenticates with its own
			// per-run Bearer token (constant-time compared, loopback only), not
			// an operator JWT. See server/bridge.go.
			p == "/api/desktop-bridge" ||
			p == "/api/v1/desktop-bridge" ||
			p == "/api/health" ||
			p == "/api/v1/health" ||
			p == "/metrics" ||
			p == "/api/metrics" ||
			p == "/api/v1/metrics" ||
			p == "/api/openapi.yaml" ||
			p == "/api/v1/openapi.yaml" ||
			p == "/api/docs" ||
			p == "/api/v1/docs" {
			h.ServeHTTP(w, r)
			return
		}
		tok := extractToken(r)
		if tok == "" {
			writeErr(w, 401, "Unauthorized")
			return
		}
		if !verifyJWT(tok, s.getJWTKey()) {
			writeErr(w, 401, "token is invalid or expired")
			return
		}
		h.ServeHTTP(w, r)
	})
}

// GET /api/auth/status — reports whether the admin password has been initialised.
// A read failure must answer 503, not initialized:false: on initialized:false the
// frontend ships the user to /setup to set a password (login/page.tsx); wrapping a
// database outage in a 200 pushes the user toward overwriting the existing password.
func (s *Server) authStatus(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	hash, _, err := pg.GetSetting(authPassKey)
	if err != nil {
		writeErr(w, 503, errDataSourceUnavailable)
		return
	}
	writeJSON(w, 200, map[string]any{"initialized": hash != ""})
}

// initSetupToken generates the one-time setup token when no admin password is set
// and writes it to the server log. Without it, anyone who can reach the port
// before the operator could claim the instance through POST /api/auth/init.
func (s *Server) initSetupToken() {
	if s.m == nil || s.m.pg == nil {
		return
	}
	if hash, _, err := s.m.pg.GetSetting(authPassKey); err == nil && hash != "" {
		// The operator's password exists: mint the one-time token the local
		// desktop shell consumes for a session without a login prompt. It
		// travels the same channel as the setup token (engine stdout, which
		// the shell watches) and answers the operator's own machine only.
		s.mintDesktopSessionToken()
		return
	}
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		log.Fatalf("[auth] generate setup token: %v", err)
	}
	s.setupToken = hex.EncodeToString(buf)
	log.Printf("[auth] no admin password is set. Setup token for the /setup page: %s", s.setupToken)
}

// mintDesktopSessionToken prints the one-time auto-login token for the local
// desktop shell. A minting failure is logged, not fatal: the shell simply
// falls back to the login page.
func (s *Server) mintDesktopSessionToken() {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		log.Printf("[auth] generate desktop session token: %v", err)
		return
	}
	s.desktopMu.Lock()
	s.desktopToken = hex.EncodeToString(buf)
	s.desktopTokenAt = time.Now()
	s.desktopTokenUsed = false
	s.desktopMu.Unlock()
	log.Printf("[auth] admin password is set. Desktop session token for the local shell: %s", s.desktopToken)
}

// consumeDesktopToken reports whether token is the active desktop session
// token, minted within ttl, and marks it used so a replay is refused.
func (s *Server) consumeDesktopToken(token string, ttl time.Duration) bool {
	s.desktopMu.Lock()
	defer s.desktopMu.Unlock()
	ok := s.desktopToken != "" && !s.desktopTokenUsed &&
		time.Since(s.desktopTokenAt) <= ttl &&
		subtle.ConstantTimeCompare([]byte(token), []byte(s.desktopToken)) == 1
	if ok {
		s.desktopToken, s.desktopTokenUsed = "", true
	}
	return ok
}

// GET /api/auth/desktop-session?token=... — one-time auto-login for the local
// desktop shell, so the operator never sees a login form on their own machine
// (the OS session is the trust boundary there). Web mode keeps the login form:
// the token exists only in the engine's local log, is single use, expires
// quickly, and the route answers loopback peers only.
func (s *Server) authDesktopSession(w http.ResponseWriter, r *http.Request) {
	if peer := peerIP(r); peer != "127.0.0.1" && peer != "::1" {
		writeErr(w, 403, "the desktop session endpoint answers the local shell only")
		return
	}
	if !s.consumeDesktopToken(strings.TrimSpace(r.URL.Query().Get("token")), 10*time.Minute) {
		writeErr(w, 403, "invalid or expired desktop session token")
		return
	}
	tok, err := signJWT(s.getJWTKey())
	if err != nil {
		writeErr(w, 500, "token generation failed")
		return
	}
	setTokenCookie(w, r, tok)
	http.Redirect(w, r, "/ide", http.StatusFound)
}

// checkSetupToken compares got with the active setup token in constant time.
// It fails when no token is active.
func (s *Server) checkSetupToken(got string) bool {
	s.setupMu.Lock()
	defer s.setupMu.Unlock()
	return s.setupToken != "" && subtle.ConstantTimeCompare([]byte(got), []byte(s.setupToken)) == 1
}

// POST /api/auth/init — sets the password for the first time; rejected if already set.
// Requires the setup token from the server log.
func (s *Server) authInit(w http.ResponseWriter, r *http.Request) {
	ip := clientIP(r, s.trustedProxies)
	if wait := s.authInitLimit.allow(ip); wait > 0 {
		secs := int((wait + time.Second - 1) / time.Second)
		w.Header().Set("Retry-After", strconv.Itoa(secs))
		writeErr(w, 429, fmt.Sprintf("Too many setup attempts, try again in %d seconds", secs))
		return
	}
	pg := s.pg(w)
	if pg == nil {
		return
	}
	existing, _, err := pg.GetSetting(authPassKey)
	if err != nil {
		writeErr(w, 503, errDataSourceUnavailable)
		return
	}
	if existing != "" {
		writeErr(w, 403, "Password is already set")
		return
	}
	var req struct {
		Password   string `json:"password"`
		SetupToken string `json:"setup_token"`
	}
	if err := decode(r, &req); err != nil || req.Password == "" {
		writeErr(w, 400, "Password cannot be empty")
		return
	}
	// 403, not 401: the frontend treats any 401 as an expired session and redirects to /login.
	if !s.checkSetupToken(req.SetupToken) {
		writeErr(w, 403, "Invalid setup token. The server log prints it at startup while no password is set")
		return
	}
	if msg := validatePassword(req.Password); msg != "" {
		writeErr(w, 400, msg)
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		writeErr(w, 500, "Password encryption failed")
		return
	}
	// INSERT ... ON CONFLICT DO NOTHING instead of an upsert: the GetSetting above is
	// only a fast-fail path; the real "first-set-only" guarantee rests on the primary
	// key. bcrypt runs tens of milliseconds, another request may set the password meanwhile, and the read check itself can fail under an outage.
	inserted, err := pg.InsertSettingIfAbsent(authPassKey, string(hash))
	if err != nil {
		writeErr(w, 500, "Save failed: "+err.Error())
		return
	}
	if !inserted {
		writeErr(w, 403, "Password is already set")
		return
	}
	_ = pg.UpsertUser(r.Context(), "usr_admin", "VirusAI", string(hash), "admin")
	s.setupMu.Lock()
	s.setupToken = ""
	s.setupMu.Unlock()
	s.authInitLimit.reset(ip)
	tok, err := signJWT(s.getJWTKey())
	if err != nil {
		writeErr(w, 500, "token generation failed")
		return
	}
	setTokenCookie(w, r, tok)
	writeJSON(w, 200, map[string]any{"token": tok})
}

// POST /api/auth/change-password — changes the admin password. Requires a valid
// token (this route is under /api/auth/* which requireAuth exempts, so the token
// is validated here) AND the current password.
func (s *Server) authChangePassword(w http.ResponseWriter, r *http.Request) {
	ip := clientIP(r, s.trustedProxies)
	if wait := s.authChangeLimit.allow(ip); wait > 0 {
		secs := int((wait + time.Second - 1) / time.Second)
		w.Header().Set("Retry-After", strconv.Itoa(secs))
		writeErr(w, 429, fmt.Sprintf("Too many password change attempts, try again in %d seconds", secs))
		return
	}
	pg := s.pg(w)
	if pg == nil {
		return
	}
	if !verifyJWT(extractToken(r), s.getJWTKey()) {
		writeErr(w, 401, "Unauthorized")
		return
	}
	var req struct {
		OldPassword string `json:"old_password"`
		NewPassword string `json:"new_password"`
	}
	if err := decode(r, &req); err != nil {
		writeErr(w, 400, "Invalid request format")
		return
	}
	if req.NewPassword == "" {
		writeErr(w, 400, "New password cannot be empty")
		return
	}
	if msg := validatePassword(req.NewPassword); msg != "" {
		writeErr(w, 400, msg)
		return
	}
	hash, ok, err := pg.GetSetting(authPassKey)
	if err != nil {
		writeErr(w, 503, errDataSourceUnavailable)
		return
	}
	if !ok || hash == "" {
		writeErr(w, 403, "Password not initialized; set a password first")
		return
	}
	if err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(req.OldPassword)); err != nil {
		writeErr(w, 401, "Current password is wrong")
		return
	}
	newHash, err := bcrypt.GenerateFromPassword([]byte(req.NewPassword), bcrypt.DefaultCost)
	if err != nil {
		writeErr(w, 500, "Password encryption failed")
		return
	}
	if err := pg.SetSetting(authPassKey, string(newHash)); err != nil {
		writeErr(w, 500, "Save failed: "+err.Error())
		return
	}
	if err := pg.UpsertUser(r.Context(), "usr_admin", "VirusAI", string(newHash), "admin"); err != nil {
		_ = pg.SetSetting(authPassKey, hash)
		writeErr(w, 500, "Save failed: "+err.Error())
		return
	}
	s.authChangeLimit.reset(ip)
	newTok, err := s.rotateJWTKey()
	if err != nil {
		writeErr(w, 500, "Token rotation failed: "+err.Error())
		return
	}
	setTokenCookie(w, r, newTok)
	writeJSON(w, 200, map[string]any{"ok": true, "token": newTok})
}

// POST /api/auth/login — validates username/password and returns a JWT.
func (s *Server) authLogin(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	s.login(w, r, pg.GetSetting)
}

// loginDummyHash is a bcrypt hash of a throwaway string. It is never a
// credential: login compares against it only when the username does not exist,
// so a failed attempt costs one bcrypt round whichever branch runs.
var loginDummyHash = []byte("$2a$10$DImylsWrH5mB9QMvsM0/0uvRxb6FSPotA8VsgPqSef/PUxtgpFBMO")

// bcryptCompare is bcrypt.CompareHashAndPassword as a variable, so a test can
// count how many comparisons one login attempt performs.
var bcryptCompare = bcrypt.CompareHashAndPassword

// login is authLogin past the data-source check; getSetting is pg.GetSetting,
// a parameter so tests can run it without PostgreSQL. Every attempt counts
// against the caller's IP (s.loginLimit, keyed by clientIP) and a successful
// one clears it. There is no per-account lockout and no password length check here.
func (s *Server) login(w http.ResponseWriter, r *http.Request, getSetting func(string) (string, bool, error)) {
	ip := clientIP(r, s.trustedProxies)
	if wait := s.loginLimit.allow(ip); wait > 0 {
		secs := int((wait + time.Second - 1) / time.Second)
		w.Header().Set("Retry-After", strconv.Itoa(secs))
		writeErr(w, 429, fmt.Sprintf("Too many login attempts, try again in %d seconds", secs))
		return
	}
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := decode(r, &req); err != nil {
		writeErr(w, 400, "Invalid request format")
		return
	}
	// Check users table if PostgreSQL is available
	var hash string
	var foundUser bool
	if s.m != nil && s.m.pg != nil {
		if u, err := s.m.pg.GetUserByUsername(r.Context(), req.Username); err == nil && u != nil {
			hash = u.PasswordHash
			foundUser = true
		}
	}

	if !foundUser {
		// Fallback to legacy VirusAI settings credentials
		validUser := strings.EqualFold(req.Username, "VirusAI")
		if !validUser {
			// Spend one bcrypt round before answering, so an unknown username
			// costs the same wall-clock time as a wrong password for a known
			// one. Answering straight away made the response time an oracle for
			// which accounts exist.
			_ = bcryptCompare(loginDummyHash, []byte(req.Password))
			writeErr(w, 401, "Incorrect username or password")
			return
		}
		var ok bool
		var err error
		hash, ok, err = getSetting(authPassKey)
		if err != nil {
			writeErr(w, 503, errDataSourceUnavailable)
			return
		}
		if !ok || hash == "" {
			writeErr(w, 403, "Password not initialized; set a password first")
			return
		}
	}
	if err := bcryptCompare([]byte(hash), []byte(req.Password)); err != nil {
		writeErr(w, 401, "Incorrect username or password")
		return
	}
	s.loginLimit.reset(ip)
	tok, err := signJWT(s.getJWTKey())
	if err != nil {
		writeErr(w, 500, "token generation failed")
		return
	}
	setTokenCookie(w, r, tok)
	writeJSON(w, 200, map[string]any{"token": tok})
}

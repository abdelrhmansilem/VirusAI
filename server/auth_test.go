package server

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"
)

// jwtKeyDirs returns fresh key, data and legacy base dirs and points
// jwtLegacyBaseDir at the latter for the duration of the test. keyDir does not
// exist yet, so loadOrCreateJWTKey has to create it.
func jwtKeyDirs(t *testing.T) (keyDir, dataDir, baseDir string) {
	t.Helper()
	root := t.TempDir()
	keyDir = filepath.Join(root, "keys")
	dataDir = filepath.Join(root, "data")
	baseDir = filepath.Join(root, "base")
	for _, d := range []string{dataDir, baseDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	old := jwtLegacyBaseDir
	jwtLegacyBaseDir = func() string { return baseDir }
	t.Cleanup(func() { jwtLegacyBaseDir = old })
	return keyDir, dataDir, baseDir
}

// assertKeyFileMode checks for 0600. Windows has no Unix permission bits (Go
// reports 0666 or 0444), so the check is skipped there.
func assertKeyFileMode(t *testing.T, path string) {
	t.Helper()
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS == "windows" {
		t.Logf("mode check skipped on windows (got %v)", fi.Mode().Perm())
		return
	}
	if got := fi.Mode().Perm(); got != 0o600 {
		t.Fatalf("%s mode=%v want 0600", path, got)
	}
}

func assertMissing(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("%s should not exist (stat err=%v)", path, err)
	}
}

func TestLoadOrCreateJWTKeyMigrates(t *testing.T) {
	const legacyKey = "legacy-key-0123456789abcdefghijkl"
	for _, src := range []string{"data", "base"} {
		t.Run(src, func(t *testing.T) {
			keyDir, dataDir, baseDir := jwtKeyDirs(t)
			legacy := filepath.Join(dataDir, jwtKeyFilename)
			if src == "base" {
				legacy = filepath.Join(baseDir, jwtKeyFilename)
			}
			if err := os.WriteFile(legacy, []byte(legacyKey+"\n"), 0o644); err != nil {
				t.Fatal(err)
			}

			key, err := loadOrCreateJWTKey(keyDir, dataDir)
			if err != nil {
				t.Fatal(err)
			}
			if string(key) != legacyKey {
				t.Fatalf("key=%q want the migrated %q", key, legacyKey)
			}
			path := filepath.Join(keyDir, jwtKeyFilename)
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if string(data) != legacyKey+"\n" {
				t.Fatalf("migrated file content=%q, want the legacy bytes unchanged", data)
			}
			assertKeyFileMode(t, path)
			assertMissing(t, legacy)
		})
	}
}

func TestLoadOrCreateJWTKeyMigratesDataDirFirst(t *testing.T) {
	keyDir, dataDir, baseDir := jwtKeyDirs(t)
	dataKey := "data-key-0123456789abcdefghijklmn"
	baseKey := "base-key-0123456789abcdefghijklmn"
	if err := os.WriteFile(filepath.Join(dataDir, jwtKeyFilename), []byte(dataKey), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(baseDir, jwtKeyFilename), []byte(baseKey), 0o600); err != nil {
		t.Fatal(err)
	}
	key, err := loadOrCreateJWTKey(keyDir, dataDir)
	if err != nil {
		t.Fatal(err)
	}
	if string(key) != dataKey {
		t.Fatalf("key=%q want the dataDir key", key)
	}
	assertMissing(t, filepath.Join(dataDir, jwtKeyFilename))
}

func TestLoadOrCreateJWTKeyGenerates(t *testing.T) {
	keyDir, dataDir, _ := jwtKeyDirs(t)
	key, err := loadOrCreateJWTKey(keyDir, dataDir)
	if err != nil {
		t.Fatal(err)
	}
	// A generated key is base64 of 32 crypto-random bytes (256-bit entropy).
	raw, err := base64.StdEncoding.DecodeString(string(key))
	if err != nil {
		t.Fatalf("key %q is not valid base64: %v", key, err)
	}
	if len(raw) != 32 {
		t.Fatalf("decoded key length=%d want 32", len(raw))
	}
	path := filepath.Join(keyDir, jwtKeyFilename)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != string(key) {
		t.Fatalf("file holds %q, want the returned key %q", data, key)
	}
	assertKeyFileMode(t, path)
	assertMissing(t, filepath.Join(dataDir, jwtKeyFilename))

	again, err := loadOrCreateJWTKey(keyDir, dataDir)
	if err != nil {
		t.Fatal(err)
	}
	if string(again) != string(key) {
		t.Fatal("second load returned a different key")
	}
}

func TestNewJWTKeyIsRandomAndBase64(t *testing.T) {
	first, err := newJWTKey()
	if err != nil {
		t.Fatal(err)
	}
	second, err := newJWTKey()
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range [][]byte{first, second} {
		raw, err := base64.StdEncoding.DecodeString(string(key))
		if err != nil {
			t.Fatalf("key %q is not valid base64: %v", key, err)
		}
		if len(raw) != 32 {
			t.Fatalf("decoded key length=%d want 32", len(raw))
		}
	}
	if string(first) == string(second) {
		t.Fatal("two generated keys are identical")
	}
}

func TestLoadOrCreateJWTKeyNeverOverwrites(t *testing.T) {
	keyDir, dataDir, baseDir := jwtKeyDirs(t)
	if err := os.MkdirAll(keyDir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(keyDir, jwtKeyFilename)
	current := "current-key-0123456789abcdefghijk"
	if err := os.WriteFile(path, []byte(current), 0o600); err != nil {
		t.Fatal(err)
	}
	// legacy keys must not replace the current one, and are left alone.
	legacyData := filepath.Join(dataDir, jwtKeyFilename)
	legacyBase := filepath.Join(baseDir, jwtKeyFilename)
	for _, p := range []string{legacyData, legacyBase} {
		if err := os.WriteFile(p, []byte("legacy-key-0123456789abcdefghijkl"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	key, err := loadOrCreateJWTKey(keyDir, dataDir)
	if err != nil {
		t.Fatal(err)
	}
	if string(key) != current {
		t.Fatalf("key=%q want the existing %q", key, current)
	}
	for _, p := range []string{legacyData, legacyBase} {
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("legacy key %s should be untouched: %v", p, err)
		}
	}

	// a short (invalid) key is an error, not a reason to replace it.
	short := "too-short"
	if err := os.WriteFile(path, []byte(short), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadOrCreateJWTKey(keyDir, dataDir); err == nil {
		t.Fatal("want an error for a short key")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != short {
		t.Fatalf("short key was overwritten with %d bytes", len(data))
	}
}

// GetSetting distinguishes "key absent" from "read failed" only through its error:
// both return an empty value. If a password handler mistakes the error for "no
// password set yet", a database blip opens the init door — authInit would let an
// unauthenticated request overwrite the admin password, and authStatus ships the frontend to /setup to do the same.
//
// Both tests close the handlers' connection pool to force a read failure and assert both fail closed.
func TestAuthStatusFailsClosedWhenDataSourceUnavailable(t *testing.T) {
	m, err := NewManager(t.TempDir(), "")
	if err != nil {
		t.Skipf("postgres unavailable (%v)", err)
	}
	defer m.Close()
	// Close the pool so subsequent GetSetting returns an error instead of sql.ErrNoRows.
	if err := m.pg.Close(); err != nil {
		t.Fatal(err)
	}

	s := &Server{m: m}
	w := httptest.NewRecorder()
	s.authStatus(w, httptest.NewRequest("GET", "/api/auth/status", nil))

	if w.Code != 503 {
		t.Fatalf("status=%d want 503 (treating a failed read as uninitialized sends the user to /setup to overwrite the password); body=%s", w.Code, w.Body.String())
	}
	var payload struct {
		Initialized *bool `json:"initialized"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &payload); err == nil && payload.Initialized != nil {
		t.Fatalf("a failed read must not answer initialized, got %v", *payload.Initialized)
	}
}

func TestAuthInitFailsClosedWhenDataSourceUnavailable(t *testing.T) {
	m, err := NewManager(t.TempDir(), "")
	if err != nil {
		t.Skipf("postgres unavailable (%v)", err)
	}
	defer m.Close()
	if err := m.pg.Close(); err != nil {
		t.Fatal(err)
	}

	s := &Server{m: m}
	w := httptest.NewRecorder()
	body := strings.NewReader(`{"password":"correct horse battery"}`)
	s.authInit(w, httptest.NewRequest("POST", "/api/auth/init", body))

	if w.Code != 503 {
		t.Fatalf("status=%d want 503 (allowing through on a failed read lets an unauthenticated request overwrite the existing password); body=%s", w.Code, w.Body.String())
	}
	if strings.Contains(w.Body.String(), "token") {
		t.Fatalf("a failed read must not issue a token: %s", w.Body.String())
	}
}

// While no password is set, authInit must reject a missing or wrong setup token
// and accept the one generated at startup, once.
func TestAuthInitRequiresSetupToken(t *testing.T) {
	m, err := NewManager(t.TempDir(), "")
	if err != nil {
		t.Skipf("postgres unavailable (%v)", err)
	}
	defer m.Close()
	clearPassword := func() {
		if _, err := m.pg.Exec(`DELETE FROM settings WHERE key=$1`, authPassKey); err != nil {
			t.Fatal(err)
		}
	}
	clearPassword()
	defer clearPassword()

	s := &Server{m: m, jwtKey: []byte("0123456789abcdef0123456789abcdef")}
	s.initSetupToken()
	setupToken := s.setupToken
	if setupToken == "" {
		t.Fatal("no setup token generated while no password is set")
	}
	post := func(body string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		s.authInit(w, httptest.NewRequest("POST", "/api/auth/init", strings.NewReader(body)))
		return w
	}

	for name, body := range map[string]string{
		"missing": `{"password":"correct horse battery"}`,
		"empty":   `{"password":"correct horse battery","setup_token":""}`,
		"wrong":   `{"password":"correct horse battery","setup_token":"0000"}`,
	} {
		if w := post(body); w.Code != 403 || strings.Contains(w.Body.String(), `"token"`) {
			t.Fatalf("%s setup token: status=%d want 403 without a token; body=%s", name, w.Code, w.Body.String())
		}
	}
	if hash, _, err := m.pg.GetSetting(authPassKey); err != nil || hash != "" {
		t.Fatalf("a rejected request changed the password state: hash set=%v err=%v", hash != "", err)
	}

	ok := `{"password":"correct horse battery","setup_token":"` + setupToken + `"}`
	if w := post(ok); w.Code != 200 || !strings.Contains(w.Body.String(), `"token"`) {
		t.Fatalf("right setup token: status=%d want 200 with a token; body=%s", w.Code, w.Body.String())
	}
	if hash, _, err := m.pg.GetSetting(authPassKey); err != nil || hash == "" {
		t.Fatalf("password not stored: err=%v", err)
	}

	// The token is spent: even with the password row removed, it is refused.
	clearPassword()
	if w := post(ok); w.Code != 403 {
		t.Fatalf("reused setup token: status=%d want 403; body=%s", w.Code, w.Body.String())
	}
}

func TestValidatePassword(t *testing.T) {
	for _, tc := range []struct {
		name, pw string
		wantErr  bool
	}{
		{"empty", "", true},
		{"eight chars, the old minimum", "12345678", true},
		{"eleven chars", "12345678901", true},
		{"twelve chars", "123456789012", false},
		{"twelve multibyte chars counted as runes not bytes", strings.Repeat("€", 12), false},
		{"four chars reach 12 bytes but only 4 runes", strings.Repeat("€", 4), true},
		{"72 bytes", strings.Repeat("a", 72), false},
		{"73 bytes exceeds the bcrypt cap", strings.Repeat("a", 73), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := validatePassword(tc.pw); (got != "") != tc.wantErr {
				t.Fatalf("validatePassword(%q)=%q, wantErr=%v", tc.pw, got, tc.wantErr)
			}
		})
	}
}

// TestRotateJWTKeyPersistsBeforeSwapping pins the rotation contract: the new key
// must reach disk before it is used, and a failed write must leave both the
// in-memory key and the file exactly as they were. The old code swapped first
// and ignored the write error, so a read-only key directory produced a key that
// vanished at the next restart and silently invalidated every session issued
// after the password change.
func TestRotateJWTKeyPersistsBeforeSwapping(t *testing.T) {
	dir := t.TempDir()
	old := []byte("old-key-old-key-old-key-old-key-32")
	s := &Server{keyDir: dir, jwtKey: old}

	tok, err := s.rotateJWTKey()
	if err != nil {
		t.Fatalf("rotateJWTKey: %v", err)
	}
	onDisk, err := os.ReadFile(filepath.Join(dir, jwtKeyFilename))
	if err != nil {
		t.Fatalf("read persisted key: %v", err)
	}
	if !verifyJWT(tok, onDisk) {
		t.Fatal("the returned token does not verify against the persisted key")
	}
	if !verifyJWT(tok, s.getJWTKey()) {
		t.Fatal("the returned token does not verify against the in-memory key")
	}
	if string(onDisk) == string(old) {
		t.Fatal("the persisted key was not rotated")
	}

	// Failure path: a key directory that cannot take a new file.
	if runtime.GOOS == "windows" {
		t.Skip("permission bits are not enforced the same way on Windows")
	}
	if os.Geteuid() == 0 {
		t.Skip("running as root: a read-only directory is still writable")
	}
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })

	if _, err := s.rotateJWTKey(); err == nil {
		t.Fatal("rotateJWTKey reported success although the key could not be persisted")
	}
	if string(s.getJWTKey()) != string(onDisk) {
		t.Fatal("the in-memory key changed even though the persist failed")
	}
	after, err := os.ReadFile(filepath.Join(dir, jwtKeyFilename))
	if err != nil {
		t.Fatalf("read key after failed rotate: %v", err)
	}
	if string(after) != string(onDisk) {
		t.Fatal("the persisted key changed even though the rotate failed")
	}
}

// TestTokenInQueryOnlyOnStreamingRoutes pins the allowlist: ?token= is the only
// way EventSource and the terminal WebSocket can authenticate, and it is exactly
// the set of routes that need it. A suffix rule would also have accepted any
// future route ending in /stream, /events or /ws, which is what this test stops.
func TestTokenInQueryOnlyOnStreamingRoutes(t *testing.T) {
	allowed := []string{
		"/api/logs/stream",
		"/api/v1/logs/stream",
		"/api/traffic/stream",
		"/api/exploration/activity/stream",
		"/api/findings/42/events",
		"/api/v1/findings/42/events",
		"/api/side-questions/req-1/events",
		"/api/pty",
		"/api/v1/pty",
		"/api/logs/stream/",
	}
	for _, p := range allowed {
		if !isStreamingOrWSRoute(p) {
			t.Errorf("isStreamingOrWSRoute(%q) = false, want true", p)
		}
	}
	refused := []string{
		"",
		"/",
		"/api/tasks",
		"/api/tasks/1",
		"/api/tasks/1/stream",
		"/api/logs/streams",
		"/api/logs/stream/extra",
		"/api/findings/42/events/x",
		"/api/side-questions/events",
		"/api/workspace/read",
		"/api/events/anything",
	}
	for _, p := range refused {
		if isStreamingOrWSRoute(p) {
			t.Errorf("isStreamingOrWSRoute(%q) = true, want false", p)
		}
	}
}

// TestRequireAuthTokenInQueryScope proves the guard end to end: the same token
// is accepted from ?token= on an SSE route and refused on an ordinary API route,
// while the Authorization header keeps working everywhere.
func TestRequireAuthTokenInQueryScope(t *testing.T) {
	key := []byte("test-signing-key-for-require-auth-32")
	tok, err := signJWT(key)
	if err != nil {
		t.Fatalf("signJWT: %v", err)
	}
	s := &Server{jwtKey: key}
	h := s.requireAuth(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	cases := []struct {
		name   string
		target string
		header string
		want   int
	}{
		{"sse with query token", "/api/logs/stream?since=0&token=" + tok, "", http.StatusOK},
		{"sse v1 with query token", "/api/v1/side-questions/req-1/events?token=" + tok, "", http.StatusOK},
		{"ordinary route with query token", "/api/tasks?token=" + tok, "", http.StatusUnauthorized},
		{"lookalike route with query token", "/api/tasks/1/stream?token=" + tok, "", http.StatusUnauthorized},
		{"ordinary route with header", "/api/tasks", "Bearer " + tok, http.StatusOK},
		{"sse with header", "/api/logs/stream", "Bearer " + tok, http.StatusOK},
		{"sse without any token", "/api/logs/stream", "", http.StatusUnauthorized},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tc.target, nil)
			if tc.header != "" {
				req.Header.Set("Authorization", tc.header)
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != tc.want {
				t.Fatalf("%s: status = %d, want %d (body %s)", tc.target, rec.Code, tc.want, rec.Body.String())
			}
		})
	}
}

// TestLoginUnknownUserSpendsOneBcryptCompare pins the timing-oracle fix: an
// attempt for a username that does not exist must cost the same single bcrypt
// comparison as a wrong password for one that does. The counter seam is
// bcryptCompare, so the test measures work rather than wall-clock time.
func TestLoginUnknownUserSpendsOneBcryptCompare(t *testing.T) {
	if err := bcrypt.CompareHashAndPassword(loginDummyHash, []byte("wrong")); err != bcrypt.ErrMismatchedHashAndPassword {
		t.Fatalf("loginDummyHash is not a usable bcrypt hash: %v", err)
	}

	calls := 0
	prev := bcryptCompare
	bcryptCompare = func(hash, pw []byte) error {
		calls++
		return prev(hash, pw)
	}
	t.Cleanup(func() { bcryptCompare = prev })

	s := &Server{}
	post := func(t *testing.T, body string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(body))
		rec := httptest.NewRecorder()
		s.login(rec, req, func(string) (string, bool, error) { return "", false, nil })
		return rec
	}

	// Unknown username: no user row and no legacy match.
	calls = 0
	if rec := post(t, `{"username":"nobody","password":"whatever"}`); rec.Code != http.StatusUnauthorized {
		t.Fatalf("unknown user status = %d, want 401", rec.Code)
	}
	if calls != 1 {
		t.Fatalf("unknown user: bcrypt compares = %d, want 1", calls)
	}

	// Known legacy user with a real hash: same number of comparisons.
	hash, err := bcrypt.GenerateFromPassword([]byte("correct-horse-battery-staple"), bcrypt.DefaultCost)
	if err != nil {
		t.Fatalf("bcrypt: %v", err)
	}
	calls = 0
	req := httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(`{"username":"virusai","password":"wrong-password"}`))
	rec := httptest.NewRecorder()
	s.login(rec, req, func(string) (string, bool, error) { return string(hash), true, nil })
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("known user, wrong password: status = %d, want 401", rec.Code)
	}
	if calls != 1 {
		t.Fatalf("known user: bcrypt compares = %d, want 1", calls)
	}
}

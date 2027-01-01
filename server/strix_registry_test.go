package server

// 021 T004: TestToolsNotRegisteredWhenDisabled, and the other side of it.
//
// PG test: needs a PostgreSQL database (VIRUSAI_PG_DSN); skipped without one.
// The registered side also spawns the bridge, so it skips when python3 is
// absent - the same rule the bridge's own protocol tests follow.

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/abdelrhmansilem/virusai/db"
)

// strixRegistryFixture gives a server, a database, and a cleanup that removes
// the strix registry row and the settings it wrote.
func strixRegistryFixture(t *testing.T) (*db.DB, *Server) {
	t.Helper()
	dsn, _, err := db.DSN()
	if err != nil {
		t.Skip("no test database configured")
	}
	d, err := db.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })
	// server.TestMain sets a fixed VIRUSAI_SECRET_KEY but does not initialise it
	// on a bare handle, and SaveMCP seals env and SetSetting seals values.
	if err := d.InitSecrets(""); err != nil {
		t.Fatal(err)
	}
	clearStrixRegistry(t, d)
	t.Cleanup(func() { clearStrixRegistry(t, d) })
	return d, &Server{m: &Manager{pg: d}}
}

func clearStrixRegistry(t *testing.T, d *db.DB) {
	t.Helper()
	_, _ = d.Exec(`DELETE FROM mcp_servers WHERE name=$1`, strixBridgeServerName)
	_, _ = d.Exec(`DELETE FROM settings WHERE key LIKE 'strix.%'`)
}

func mustListMCP(t *testing.T, d *db.DB) []*db.MCPServer {
	t.Helper()
	all, err := d.ListMCP()
	if err != nil {
		t.Fatal(err)
	}
	return all
}

func enabledStrixRows(t *testing.T, d *db.DB) []*db.MCPServer {
	t.Helper()
	all := mustListMCP(t, d)
	var out []*db.MCPServer
	for _, m := range all {
		if m.Name == strixBridgeServerName && m.Enabled {
			out = append(out, m)
		}
	}
	return out
}

// The capability is off by default, and off means no row the agent's assembly
// could expand: `mcp__strix__scan_start` must not exist to be called.
func TestToolsNotRegisteredWhenDisabled(t *testing.T) {
	d, s := strixRegistryFixture(t)
	registered, reason, err := s.SyncStrixBridge(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if registered || reason != "" {
		t.Fatalf("sync = %v/%q, want not registered and no reason for the default", registered, reason)
	}
	if rows := enabledStrixRows(t, d); len(rows) != 0 {
		t.Fatalf("%d enabled strix rows with the capability off", len(rows))
	}
	// Nothing to expand: the assembly builds mcp__<server>__<tool> from enabled
	// rows, so no enabled row means no tool to call.
	for _, row := range mustListMCP(t, d) {
		if row.Name == strixBridgeServerName && row.Enabled {
			t.Fatalf("the bridge is still enabled: %+v", row)
		}
	}
}

// Enabling registers the row, and connecting to it lists exactly the five
// tools under the mcp__strix__ prefix.
func TestToolsRegisteredWhenEnabled(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 is not installed - the bridge cannot be spawned")
	}
	script, err := filepath.Abs(filepath.Join("..", "bridge", "strix", "server.py"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(script); err != nil {
		t.Fatalf("bridge script not found: %v", err)
	}
	t.Setenv(strixBridgeScriptEnv, script)
	t.Setenv(strixBridgeRunRootEnv, t.TempDir())

	d, s := strixRegistryFixture(t)
	if err := d.SetSetting(settingStrixEnabled, "true"); err != nil {
		t.Fatal(err)
	}
	registered, reason, err := s.SyncStrixBridge(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !registered {
		t.Fatalf("sync refused to register an enabled capability: %s", reason)
	}
	rows := enabledStrixRows(t, d)
	if len(rows) != 1 {
		t.Fatalf("%d enabled strix rows, want one", len(rows))
	}

	// The row's environment is the bridge's contract: the names must be the ones
	// server.py reads, or the operator's strix_path is silently ignored and the
	// engine falls back to whatever is on PATH.
	var env map[string]string
	if err := json.Unmarshal(rows[0].Env, &env); err != nil {
		t.Fatalf("the row's env is not a string map: %v", err)
	}
	for _, name := range strixBridgeEnvNames() {
		if _, ok := env[name]; !ok && name != strixBridgeAllowlist {
			t.Fatalf("the row does not carry %s: %v", name, env)
		}
	}
	if _, ok := env[strixBridgeBinaryEnv]; !ok {
		t.Fatalf("the row does not carry the binary variable %s: %v", strixBridgeBinaryEnv, env)
	}

	client, err := connectMCP(context.Background(), rows[0])
	if err != nil {
		t.Fatalf("the registered bridge did not connect: %v", err)
	}
	t.Cleanup(func() { _ = client.Close() })
	tools, err := client.Tools(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, tool := range tools {
		got[tool.Name()] = true
	}
	want := []string{"scan_start", "scan_status", "findings", "report", "cancel"}
	if len(got) != len(want) {
		t.Fatalf("registered tools = %v, want exactly %v", got, want)
	}
	for _, name := range want {
		full := "mcp__" + strixBridgeServerName + "__" + name
		if !got[full] {
			t.Fatalf("tool %q is missing from the registry: %v", full, got)
		}
	}
}

// Enabling without a run root is refused rather than registered: a bridge with
// no run root can read no scan, so a row for it would fail at connect time.
func TestRegistrationFailsClosedWithoutARunRoot(t *testing.T) {
	script, _ := filepath.Abs(filepath.Join("..", "bridge", "strix", "server.py"))
	t.Setenv(strixBridgeScriptEnv, script)
	t.Setenv(strixBridgeRunRootEnv, "")
	d, s := strixRegistryFixture(t)
	if err := d.SetSetting(settingStrixEnabled, "true"); err != nil {
		t.Fatal(err)
	}
	registered, reason, err := s.SyncStrixBridge(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if registered {
		t.Fatal("an enabled capability with no run root was registered anyway")
	}
	if !strings.Contains(reason, strixBridgeRunRootEnv) {
		t.Fatalf("reason = %q, want it to name %s", reason, strixBridgeRunRootEnv)
	}
	if rows := enabledStrixRows(t, d); len(rows) != 0 {
		t.Fatalf("%d enabled rows after a refused registration", len(rows))
	}
}

// Turning the capability off removes the row from the agent's reach.
func TestDisablingUnregistersTheBridge(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 is not installed - the bridge cannot be spawned")
	}
	script, _ := filepath.Abs(filepath.Join("..", "bridge", "strix", "server.py"))
	t.Setenv(strixBridgeScriptEnv, script)
	t.Setenv(strixBridgeRunRootEnv, t.TempDir())
	d, s := strixRegistryFixture(t)
	if err := d.SetSetting(settingStrixEnabled, "true"); err != nil {
		t.Fatal(err)
	}
	if registered, reason, _ := s.SyncStrixBridge(context.Background()); !registered {
		t.Fatalf("could not enable first: %s", reason)
	}
	if err := d.SetSetting(settingStrixEnabled, "false"); err != nil {
		t.Fatal(err)
	}
	if registered, _, err := s.SyncStrixBridge(context.Background()); err != nil || registered {
		t.Fatalf("sync after disabling = %v/%v, want not registered", registered, err)
	}
	if rows := enabledStrixRows(t, d); len(rows) != 0 {
		t.Fatalf("%d enabled rows after disabling", len(rows))
	}
}

// The settings write is the only way in: a PUT that enables registers the
// bridge in the same request, and a PUT that disables removes it. The GET that
// the panel reads stays read-only.
func TestStrixSettingsWriteRegistersTheBridge(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 is not installed - the bridge cannot be spawned")
	}
	script, _ := filepath.Abs(filepath.Join("..", "bridge", "strix", "server.py"))
	t.Setenv(strixBridgeScriptEnv, script)
	t.Setenv(strixBridgeRunRootEnv, t.TempDir())

	d, s := strixRegistryFixture(t)
	s.jwtKey = []byte("strix-registry-test-key")
	handler := s.Handler()
	token, err := signJWT(s.jwtKey)
	if err != nil {
		t.Fatal(err)
	}
	put := func(body string) (int, map[string]any) {
		t.Helper()
		req := httptest.NewRequest(http.MethodPut, "/api/settings/strix", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		var out map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}

	code, out := put(`{"enabled":true}`)
	if code != http.StatusOK {
		t.Fatalf("enabling returned %d: %v", code, out)
	}
	if out["registered"] != true {
		t.Fatalf("enabling did not register the bridge: %v", out)
	}
	if rows := enabledStrixRows(t, d); len(rows) != 1 {
		t.Fatalf("%d enabled rows after enabling", len(rows))
	}

	code, out = put(`{"enabled":false}`)
	if code != http.StatusOK {
		t.Fatalf("disabling returned %d: %v", code, out)
	}
	if out["registered"] != false {
		t.Fatalf("disabling did not unregister the bridge: %v", out)
	}
	if rows := enabledStrixRows(t, d); len(rows) != 0 {
		t.Fatalf("%d enabled rows after disabling", len(rows))
	}
}

// An unknown policy is refused before anything is written or registered.
func TestStrixSettingsWriteRefusesAnUnknownPolicy(t *testing.T) {
	d, s := strixRegistryFixture(t)
	s.jwtKey = []byte("strix-registry-test-key")
	token, err := signJWT(s.jwtKey)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPut, "/api/settings/strix", strings.NewReader(`{"enabled":true,"policy":"open-bar"}`))
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("unknown policy returned %d: %s", rec.Code, rec.Body.String())
	}
	if rows := enabledStrixRows(t, d); len(rows) != 0 {
		t.Fatalf("%d enabled rows after a refused write", len(rows))
	}
	// Nothing was written either: the refusal comes before the transaction, so a
	// rejected request cannot leave half a configuration behind.
	if _, ok, _ := d.GetSetting(settingStrixEnabled); ok {
		t.Fatal("a refused write stored strix.enabled anyway")
	}
}

// The row's variable names must be the bridge's own. This reads server.py and
// compares, so a rename on either side fails here instead of silently leaving
// the operator's strix_path unused.
func TestStrixBridgeEnvNamesAreTheOnesTheBridgeReads(t *testing.T) {
	source, err := os.ReadFile(filepath.Join("..", "bridge", "strix", "server.py"))
	if err != nil {
		t.Fatalf("cannot read the bridge: %v", err)
	}
	declared := map[string]bool{}
	for _, line := range strings.Split(string(source), "\n") {
		parts := strings.SplitN(line, "=", 2)
		if len(parts) != 2 {
			continue
		}
		value := strings.Trim(strings.TrimSpace(parts[1]), `"'`)
		if !strings.HasPrefix(value, "STRIX") {
			continue
		}
		declared[value] = true
	}
	for _, name := range strixBridgeEnvNames() {
		if name == strixBridgeAllowlist {
			// Optional: the row only sets it when the operator configured one.
			if !declared[name] {
				t.Fatalf("%s is not a variable the bridge reads", name)
			}
			continue
		}
		if !declared[name] {
			t.Fatalf("%s is not a variable the bridge reads (it declares %v)", name, declared)
		}
	}
}

// An enabled row whose configuration stops building must not stay enabled: that
// is a row still expanding into mcp__strix__* on an environment nobody chose.
func TestRegistrationFailsClosedWhenTheConfigBreaks(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 is not installed - the bridge cannot be spawned")
	}
	script, _ := filepath.Abs(filepath.Join("..", "bridge", "strix", "server.py"))
	t.Setenv(strixBridgeScriptEnv, script)
	t.Setenv(strixBridgeRunRootEnv, t.TempDir())

	d, s := strixRegistryFixture(t)
	if err := d.SetSetting(settingStrixEnabled, "true"); err != nil {
		t.Fatal(err)
	}
	if registered, reason, _ := s.SyncStrixBridge(context.Background()); !registered {
		t.Fatalf("could not enable first: %s", reason)
	}
	if rows := enabledStrixRows(t, d); len(rows) != 1 {
		t.Fatalf("%d enabled rows after enabling", len(rows))
	}

	// The operator's run root goes away while the capability stays enabled.
	t.Setenv(strixBridgeRunRootEnv, "")
	registered, reason, err := s.SyncStrixBridge(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if registered {
		t.Fatal("a row that cannot be rebuilt was reported as registered")
	}
	if !strings.Contains(reason, strixBridgeRunRootEnv) {
		t.Fatalf("reason = %q, want it to name %s", reason, strixBridgeRunRootEnv)
	}
	if rows := enabledStrixRows(t, d); len(rows) != 0 {
		t.Fatalf("%d enabled rows survived a failed rebuild", len(rows))
	}
}

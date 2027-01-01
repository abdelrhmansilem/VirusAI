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
}

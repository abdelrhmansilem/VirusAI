package server

// 024 T061: the settings screen's server side - the execution budgets and one
// engagement's scope profile. Both are operator surfaces, so the tests that
// matter are the refusals: a budget that would stop every request, and a scope
// profile that does not load, must leave the stored values exactly as they were.

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/abdelrhmansilem/virusai/db"
)

func TestBudgetsSettingHTTP(t *testing.T) {
	skipWithoutDSN(t)
	m, err := NewManager(t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	// The database is shared by this package's tests, so start from FR-009's
	// defaults and put back whatever was stored afterwards. The key is
	// db.budgetSettingsKey; it is unexported, hence the literal.
	const storedKey = "budgets.execution"
	prevStored, prevHad, err := m.pg.GetSetting(storedKey)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if prevHad {
			_ = m.pg.SetSetting(storedKey, prevStored)
		} else {
			_, _ = m.pg.Exec(`DELETE FROM settings WHERE key=$1`, storedKey)
		}
		applyBudgets(db.DefaultBudgetSettings())
	})
	if _, err := m.pg.Exec(`DELETE FROM settings WHERE key=$1`, storedKey); err != nil {
		t.Fatal(err)
	}
	applyBudgets(db.DefaultBudgetSettings())

	ctx, cancel := context.WithCancel(context.Background())
	s := New(ctx, m, t.TempDir(), t.TempDir(), t.TempDir())
	defer stopTestServer(t, s, cancel)
	token, err := signJWT(s.jwtKey)
	if err != nil {
		t.Fatal(err)
	}
	do := func(method, path, body string) (int, map[string]any) {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		s.Handler().ServeHTTP(rec, req)
		var out map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}

	// No stored budgets: the screen shows FR-009's numbers, not zeros.
	code, out := do(http.MethodGet, "/api/settings/budgets", "")
	if code != 200 {
		t.Fatalf("GET budgets: %d", code)
	}
	def := db.DefaultBudgetSettings()
	if out["per_host_parallel"] != float64(def.PerHostParallel) || out["global_parallel"] != float64(def.GlobalParallel) ||
		out["recon_batch_targets"] != float64(def.ReconBatchTargets) || out["batch_window_seconds"] != float64(def.BatchWindowSeconds) {
		t.Fatalf("GET budgets: %v, want the FR-009 defaults %+v", out, def)
	}

	// A change takes effect in the engine, not only in the store.
	code, out = do(http.MethodPut, "/api/settings/budgets", `{"per_host_parallel":3,"global_parallel":5,"per_host_rate_per_second":2}`)
	if code != 200 {
		t.Fatalf("PUT budgets: %d %v", code, out)
	}
	if got := currentBudgets(); got.PerHostParallel != 3 || got.GlobalParallel != 5 || got.PerHostRate != 2 {
		t.Fatalf("applied budgets %+v, want 3/5/2", got)
	}
	// Omitted fields keep their value: the screen may post only what it changed.
	if got := currentBudgets(); got.ReconBatchTargets != def.ReconBatchTargets || got.BatchWindowSeconds != def.BatchWindowSeconds {
		t.Fatalf("omitted fields changed: %+v", got)
	}

	// Nonsense is refused with a reason, and nothing is applied.
	code, out = do(http.MethodPut, "/api/settings/budgets", `{"per_host_parallel":0}`)
	if code != 400 || out["error"] == nil {
		t.Fatalf("PUT budgets per_host_parallel=0: %d %v, want 400 with a reason", code, out)
	}
	if got := currentBudgets(); got.PerHostParallel != 3 {
		t.Fatalf("refused write changed the engine: %+v", got)
	}
	if code, out = do(http.MethodGet, "/api/settings/budgets", ""); code != 200 || out["per_host_parallel"] != float64(3) {
		t.Fatalf("refused write reached the store: %d %v", code, out)
	}

	// A rate of 0 is the "no pacing" value, not a refusal.
	if code, _ = do(http.MethodPut, "/api/settings/budgets", `{"per_host_rate_per_second":0}`); code != 200 {
		t.Fatalf("PUT rate 0: %d, want 200 (0 means unpaced)", code)
	}
	if got := currentBudgets(); got.PerHostRate != 0 {
		t.Fatalf("rate 0 not applied: %+v", got)
	}
}

func TestScopeProfileHTTP(t *testing.T) {
	skipWithoutDSN(t)
	m, err := NewManager(t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	task, err := m.CreateTask("scope profile", "engagement under test", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	s := New(ctx, m, t.TempDir(), t.TempDir(), t.TempDir())
	defer stopTestServer(t, s, cancel)
	token, err := signJWT(s.jwtKey)
	if err != nil {
		t.Fatal(err)
	}
	do := func(method, path, body string) (int, map[string]any) {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		s.Handler().ServeHTTP(rec, req)
		var out map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}
	path := fmt.Sprintf("/api/tasks/%s/scope-profile", task.ID)

	// An engagement with no rows is live with no profile: absence is the default,
	// never an error (a row that cannot be read is the error).
	code, out := do(http.MethodGet, path, "")
	if code != 200 {
		t.Fatalf("GET scope profile: %d %v", code, out)
	}
	if out["hunting_mode"] != db.HuntingLive || out["allow_mutating_probes"] != false {
		t.Fatalf("GET scope profile defaults: %v", out)
	}
	if eps, _ := out["exact_endpoints"].([]any); len(eps) != 0 {
		t.Fatalf("GET scope profile: exact_endpoints %v, want empty", out["exact_endpoints"])
	}

	// A whole profile round-trips.
	body := `{"exact_endpoints":["https://app.example.test/api/orders?id=7"],"hunting_mode":"misconfig_cached","allow_mutating_probes":true,"mutating_probe_methods":["POST"]}`
	if code, out = do(http.MethodPut, path, body); code != 200 {
		t.Fatalf("PUT scope profile: %d %v", code, out)
	}
	code, out = do(http.MethodGet, path, "")
	if code != 200 || out["hunting_mode"] != db.HuntingMisconfigCached || out["allow_mutating_probes"] != true {
		t.Fatalf("GET after PUT: %d %v", code, out)
	}
	if eps, _ := out["exact_endpoints"].([]any); len(eps) != 1 {
		t.Fatalf("exact_endpoints after PUT: %v", out["exact_endpoints"])
	}

	// A profile that does not load is refused whole: no partial write, so the
	// stored profile is still the one that loaded.
	code, out = do(http.MethodPut, path, `{"exact_endpoints":["https://app.example.test/api/orders?id=7","ftp://nope"],"hunting_mode":"live"}`)
	if code != 400 || out["error"] == nil {
		t.Fatalf("PUT malformed profile: %d %v, want 400 with a reason", code, out)
	}
	code, out = do(http.MethodGet, path, "")
	if code != 200 || out["hunting_mode"] != db.HuntingMisconfigCached {
		t.Fatalf("refused profile changed the stored one: %d %v", code, out)
	}
	if eps, _ := out["exact_endpoints"].([]any); len(eps) != 1 {
		t.Fatalf("refused profile changed exact_endpoints: %v", out["exact_endpoints"])
	}

	// An unknown hunting mode is refused, and nothing else is written with it.
	code, out = do(http.MethodPut, path, `{"hunting_mode":"aggressive","exact_endpoints":[]}`)
	if code != 400 || out["error"] == nil {
		t.Fatalf("PUT unknown hunting mode: %d %v, want 400", code, out)
	}
	if code, out = do(http.MethodGet, path, ""); code != 200 || out["hunting_mode"] != db.HuntingMisconfigCached {
		t.Fatalf("refused hunting mode wrote: %d %v", code, out)
	}

	// A bad task id is a client error, not a 500.
	if code, _ = do(http.MethodGet, "/api/tasks/0/scope-profile", ""); code != 400 {
		t.Fatalf("GET task 0: %d, want 400", code)
	}
}

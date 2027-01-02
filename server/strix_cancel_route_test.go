package server

// 021 T032: a scan the product started is a scan the product can stop.
//
// PG test: needs a PostgreSQL database (VIRUSAI_PG_DSN); skipped without one.
// The engine is a fake `strix` that sleeps, so the stop has something to stop,
// and no Docker is involved.

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// postPath sends an authenticated POST to any path on the fixture's server.
func (f *strixRouteFixture) postPath(t *testing.T, token, path string, body map[string]any) (int, map[string]any) {
	t.Helper()
	raw := []byte("")
	if body != nil {
		raw, _ = json.Marshal(body)
	}
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(string(raw)))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	f.server.Handler().ServeHTTP(rec, req)
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

// startThroughTheRoute starts one scan and returns its id, scan id and pid.
func startThroughTheRoute(t *testing.T, f *strixRouteFixture) (int64, string, int) {
	t.Helper()
	code, out := f.post(t, map[string]any{
		"task_id": f.taskID, "targets": []string{"https://lab.example.test/app"}, "scope_assertion": "lab box",
	})
	if code != http.StatusAccepted {
		t.Fatalf("start = %d: %v", code, out)
	}
	return int64(intField(out, "id")), stringField(out, "scan_id"), intField(out, "pid")
}

// The scan the product started is stopped by the product: the signal reaches the
// engine's own process group, the row records the cancellation, the audit row is
// written, and the connection that owned the scan is gone.
func TestStrixCancelStopsTheScanItStarted(t *testing.T) {
	f := strixRouteSetup(t)
	id, scanID, pid := startThroughTheRoute(t, f)
	if pid <= 0 {
		t.Fatalf("the start reported no pid: %d", pid)
	}

	code, out := f.postPath(t, f.token, "/api/strix/scans/"+itoaID(id)+"/cancel", nil)
	if code != http.StatusOK {
		t.Fatalf("cancel = %d: %v", code, out)
	}
	if out["status"] != "cancelled" {
		t.Fatalf("cancel = %v, want cancelled", out)
	}
	if out["signal"] != "SIGTERM" {
		t.Fatalf("signal = %v, want SIGTERM for a scan that stops when asked", out["signal"])
	}
	if out["stopped"] != true {
		t.Fatalf("stopped = %v, want true", out["stopped"])
	}
	if out["audit_written"] != true {
		t.Fatalf("audit_written = %v, want true", out["audit_written"])
	}

	// The engine is gone, not merely told to go.
	deadline := time.Now().Add(2 * time.Second)
	for strixProcessAlive(pid) && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if strixProcessAlive(pid) {
		t.Fatalf("pid %d is still alive after the cancel", pid)
	}

	var status string
	if err := f.db.QueryRow(`SELECT status FROM external_scans WHERE id=$1`, id).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != "cancelled" {
		t.Fatalf("row = %q, want cancelled", status)
	}

	audit := filepath.Join(f.root, ".audit", scanID+".jsonl")
	body, err := os.ReadFile(audit)
	if err != nil {
		t.Fatalf("no audit row at %s: %v", audit, err)
	}
	if !strings.Contains(string(body), `"action": "cancel"`) {
		t.Fatalf("audit row does not record a cancel: %s", body)
	}

	// Ownership is released: nothing is left holding a bridge process open.
	if f.server.strixSess.get(id) != nil {
		t.Fatalf("the scan still has a live session after the cancel")
	}
}

// A scan this process never started is not stopped: a fresh bridge does not own
// it, and this route refuses instead of guessing from the run directory.
func TestStrixCancelRefusesAScanItNeverStarted(t *testing.T) {
	f := strixRouteSetup(t)

	var id int64
	if err := f.db.QueryRow(`
INSERT INTO external_scans (task_id, status, policy, targets) VALUES ($1,'running','lab-only','["lab.example.test"]') RETURNING id`,
		f.taskID).Scan(&id); err != nil {
		t.Fatal(err)
	}

	code, out := f.postPath(t, f.token, "/api/strix/scans/"+itoaID(id)+"/cancel", nil)
	if code != http.StatusConflict {
		t.Fatalf("cancel of an unowned scan = %d: %v, want 409", code, out)
	}
	msg, _ := out["error"].(string)
	if !strings.Contains(msg, "no live bridge connection") {
		t.Fatalf("refusal = %q, want it to say there is no live connection for the scan", msg)
	}
	// The row is untouched: a refusal is not a lifecycle change.
	var status string
	if err := f.db.QueryRow(`SELECT status FROM external_scans WHERE id=$1`, id).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != "running" {
		t.Fatalf("row = %q after a refused cancel, want running", status)
	}
}

// A scan that already finished is not stopped, and the answer says so rather than
// reporting a failed stop.
func TestStrixCancelRefusesAFinishedScan(t *testing.T) {
	f := strixRouteSetup(t)

	var id int64
	if err := f.db.QueryRow(`
INSERT INTO external_scans (task_id, status, policy, targets, finished_at) VALUES ($1,'done','lab-only','["lab.example.test"]',now()) RETURNING id`,
		f.taskID).Scan(&id); err != nil {
		t.Fatal(err)
	}
	code, out := f.postPath(t, f.token, "/api/strix/scans/"+itoaID(id)+"/cancel", nil)
	if code != http.StatusConflict {
		t.Fatalf("cancel of a done scan = %d: %v, want 409", code, out)
	}
	if msg, _ := out["error"].(string); !strings.Contains(msg, "already done") {
		t.Fatalf("refusal = %q, want it to say the scan is already done", msg)
	}
}

// An unknown scan is a 404, a non-numeric id a 400, and no token a 401.
func TestStrixCancelRefusesBadInput(t *testing.T) {
	f := strixRouteSetup(t)

	if code, out := f.postPath(t, f.token, "/api/strix/scans/999999999/cancel", nil); code != http.StatusNotFound {
		t.Fatalf("cancel of an unknown scan = %d: %v, want 404", code, out)
	}
	if code, out := f.postPath(t, f.token, "/api/strix/scans/notanumber/cancel", nil); code != http.StatusBadRequest {
		t.Fatalf("cancel with a non-numeric id = %d: %v, want 400", code, out)
	}
	if code, _ := f.postPath(t, "", "/api/strix/scans/1/cancel", nil); code != http.StatusUnauthorized {
		t.Fatalf("cancel without a token = %d, want 401", code)
	}
}

// The sweep closes the connection of a scan that is over, so a finished scan does
// not keep a bridge process alive for the rest of the server's life.
func TestStrixSessionSweepClosesAFinishedScan(t *testing.T) {
	f := strixRouteSetup(t)
	id, _, _ := startThroughTheRoute(t, f)
	if f.server.strixSess.get(id) == nil {
		t.Fatalf("the start kept no session, so there is nothing to sweep")
	}
	// The row says the scan is over: the sweep must let the connection go.
	if _, err := f.db.Exec(`UPDATE external_scans SET status='done', finished_at=now() WHERE id=$1`, id); err != nil {
		t.Fatal(err)
	}
	f.server.strixSweepSessions(t.Context())
	if f.server.strixSess.get(id) != nil {
		t.Fatalf("the sweep kept the session of a done scan")
	}
}

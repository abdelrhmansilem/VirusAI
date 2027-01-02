package server

// 021 T031: the production path into the fence, end to end.
//
// PG test: needs a PostgreSQL database (VIRUSAI_PG_DSN); skipped without one.
// The engine is a fake `strix` on PATH, so no Docker and no real scan.

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/abdelrhmansilem/virusai/db"
)

// fakeEngine writes `docker` and `strix` into a temp dir. The strix script
// answers --version (the preflight probe), then records its argv and sleeps, so a
// start looks like a start.
func fakeEngine(t *testing.T) (dir, strixPath string) {
	t.Helper()
	dir = t.TempDir()
	docker := filepath.Join(dir, "docker")
	if err := os.WriteFile(docker, []byte("#!/bin/sh\necho 24.0.7\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	strixPath = filepath.Join(dir, "strix")
	script := "#!/bin/sh\n" +
		"if [ \"$1\" = \"--version\" ]; then echo 'strix 1.7.1'; exit 0; fi\n" +
		"printf '%s\\n' \"$@\" > fake-start.marker\n" +
		"sleep 60\n"
	if err := os.WriteFile(strixPath, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return dir, strixPath
}

type strixRouteFixture struct {
	db     *db.DB
	server *Server
	taskID int64
	token  string
	root   string
}

func strixRouteSetup(t *testing.T) *strixRouteFixture {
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
	if err := d.InitSecrets(""); err != nil {
		t.Fatal(err)
	}
	_, strixPath := fakeEngine(t)
	root := t.TempDir()
	t.Setenv(strixBridgeScriptEnv, filepath.Join("..", "bridge", "strix", "server.py"))
	t.Setenv(strixBridgeRunRootEnv, root)

	task, err := d.CreateTaskWithOptions("021 route", "strix route", db.TaskCreateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	// The lab allowlist and the settings the gate reads.
	if _, err := d.Exec(`DELETE FROM external_scan_allowlist WHERE entry=$1`, "lab.example.test"); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec(`INSERT INTO external_scan_allowlist (entry) VALUES ($1)`, "lab.example.test"); err != nil {
		t.Fatal(err)
	}
	if err := d.SetSettings(map[string]string{
		settingStrixEnabled:       "true",
		settingStrixPolicy:        "lab-only",
		settingStrixBinaryPath:    strixPath,
		settingStrixDockerPath:    "docker",
		settingStrixMaxConcurrent: "1",
	}); err != nil {
		t.Fatal(err)
	}

	s := &Server{m: &Manager{pg: d}}
	s.jwtKey = []byte("strix-route-test-key")
	if _, reason, err := s.SyncStrixBridge(t.Context()); err != nil || reason != "" {
		t.Fatalf("the bridge could not be registered: %v %s", err, reason)
	}
	token, err := signJWT(s.jwtKey)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = d.Exec(`DELETE FROM external_scans WHERE task_id=$1`, task.ID)
		_, _ = d.Exec(`DELETE FROM hunting_violations WHERE task_id=$1`, task.ID)
		_, _ = d.Exec(`DELETE FROM external_scan_allowlist WHERE entry=$1`, "lab.example.test")
		_, _ = d.Exec(`DELETE FROM settings WHERE key LIKE 'strix.%'`)
		_, _ = d.Exec(`DELETE FROM mcp_servers WHERE name=$1`, strixBridgeServerName)
		_, _ = d.Exec(`DELETE FROM tasks WHERE id=$1`, task.ID)
	})
	return &strixRouteFixture{db: d, server: s, taskID: task.ID, token: token, root: root}
}

func (f *strixRouteFixture) post(t *testing.T, body map[string]any) (int, map[string]any) {
	t.Helper()
	raw, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, "/api/strix/scans", strings.NewReader(string(raw)))
	req.Header.Set("Authorization", "Bearer "+f.token)
	rec := httptest.NewRecorder()
	f.server.Handler().ServeHTTP(rec, req)
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

// A refused target writes no scan row and leaves a violation behind: the gate is
// the first thing the route touches.
func TestStrixStartRefusesOutOfScope(t *testing.T) {
	f := strixRouteSetup(t)
	code, out := f.post(t, map[string]any{
		"task_id":         f.taskID,
		"targets":         []string{"https://public.example.com"},
		"scope_assertion": "lab box",
	})
	if code != http.StatusForbidden {
		t.Fatalf("POST = %d: %v, want 403", code, out)
	}
	var rows int
	if err := f.db.QueryRow(`SELECT count(*) FROM external_scans WHERE task_id=$1`, f.taskID).Scan(&rows); err != nil {
		t.Fatal(err)
	}
	if rows != 0 {
		t.Fatalf("%d scan rows after a refused start", rows)
	}
	var violations int
	if err := f.db.QueryRow(`SELECT count(*) FROM hunting_violations WHERE task_id=$1`, f.taskID).Scan(&violations); err != nil {
		t.Fatal(err)
	}
	if violations == 0 {
		t.Fatal("a refused start left no violation row")
	}
}

// The allowlisted path: the row is written, the bridge starts the engine, and the
// row ends up running with the pid and run directory the bridge reported.
func TestStrixStartRunsThroughTheGate(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 is not installed - the bridge cannot be spawned")
	}
	f := strixRouteSetup(t)
	code, out := f.post(t, map[string]any{
		"task_id":         f.taskID,
		"targets":         []string{"https://lab.example.test/app"},
		"scope_assertion": "lab box 10.20.0.5",
	})
	if code != http.StatusAccepted {
		t.Fatalf("POST = %d: %v, want 202", code, out)
	}
	scanID, _ := out["scan_id"].(string)
	pid := intField(out, "pid")
	if scanID == "" || pid <= 0 {
		t.Fatalf("response = %v, want a scan id and a pid", out)
	}
	t.Cleanup(func() { _ = exec.Command("kill", "-9", itoaPID(pid)).Run() })

	var status, runDir, policy string
	var dbPID int
	if err := f.db.QueryRow(
		`SELECT status, run_dir, policy, COALESCE(pid,0) FROM external_scans WHERE task_id=$1 ORDER BY id DESC LIMIT 1`,
		f.taskID).Scan(&status, &runDir, &policy, &dbPID); err != nil {
		t.Fatal(err)
	}
	if status != "running" || dbPID != pid {
		t.Fatalf("row = %q pid %d, want running with the reported pid %d", status, dbPID, pid)
	}
	if policy != "lab-only" {
		t.Fatalf("policy = %q, want the policy it ran under", policy)
	}
	if _, err := os.Stat(filepath.Join(runDir, "fake-start.marker")); err != nil {
		t.Fatalf("the engine was not started in %q: %v", runDir, err)
	}
}

// A second scan on a task that already has a live one is refused by the index,
// not by a race: the row is written queued before the bridge is asked.
func TestStrixStartRefusesASecondLiveScan(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 is not installed - the bridge cannot be spawned")
	}
	f := strixRouteSetup(t)
	body := map[string]any{
		"task_id":         f.taskID,
		"targets":         []string{"https://lab.example.test/app"},
		"scope_assertion": "lab box",
	}
	if code, out := f.post(t, body); code != http.StatusAccepted {
		t.Fatalf("first POST = %d: %v", code, out)
	}
	var pid int
	if err := f.db.QueryRow(`SELECT COALESCE(pid,0) FROM external_scans WHERE task_id=$1`, f.taskID).Scan(&pid); err != nil {
		t.Fatal(err)
	}
	if pid > 0 {
		t.Cleanup(func() { _ = exec.Command("kill", "-9", itoaPID(pid)).Run() })
	}
	code, out := f.post(t, body)
	if code != http.StatusConflict {
		t.Fatalf("second POST = %d: %v, want 409", code, out)
	}
}

// When the bridge refuses - here because the limit is one and another task's scan
// is live - the row stays with the reason, so the operator sees what happened.
func TestStrixStartRecordsABridgeRefusal(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 is not installed - the bridge cannot be spawned")
	}
	f := strixRouteSetup(t)
	other, err := f.db.CreateTaskWithOptions("021 route other", "other", db.TaskCreateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = f.db.Exec(`DELETE FROM tasks WHERE id=$1`, other.ID) })

	if code, out := f.post(t, map[string]any{
		"task_id": other.ID, "targets": []string{"https://lab.example.test/app"}, "scope_assertion": "lab box",
	}); code != http.StatusAccepted {
		t.Fatalf("first POST = %d: %v", code, out)
	}
	var pid int
	if err := f.db.QueryRow(`SELECT COALESCE(pid,0) FROM external_scans WHERE task_id=$1`, other.ID).Scan(&pid); err != nil {
		t.Fatal(err)
	}
	if pid > 0 {
		t.Cleanup(func() { _ = exec.Command("kill", "-9", itoaPID(pid)).Run() })
	}

	code, out := f.post(t, map[string]any{
		"task_id": f.taskID, "targets": []string{"https://lab.example.test/app"}, "scope_assertion": "lab box",
	})
	if code != http.StatusBadGateway {
		t.Fatalf("second POST = %d: %v, want 502", code, out)
	}
	var status, reason string
	if err := f.db.QueryRow(
		`SELECT status, error FROM external_scans WHERE task_id=$1 ORDER BY id DESC LIMIT 1`, f.taskID).
		Scan(&status, &reason); err != nil {
		t.Fatal(err)
	}
	if status != "failed" || !strings.Contains(reason, "limit is 1") {
		t.Fatalf("row = %q/%q, want failed with the bridge's reason", status, reason)
	}
}

func itoaPID(pid int) string {
	body, _ := json.Marshal(pid)
	return string(body)
}

// A live row whose engine is gone must not block the task for ever. The next
// start closes it - by the same rule the bridge counts by, a dead pid is not a
// live scan - and then starts normally.
func TestStrixStartClosesADeadLiveScan(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 is not installed - the bridge cannot be spawned")
	}
	f := strixRouteSetup(t)

	// A process that has certainly exited: started and waited for.
	dead := exec.Command("true")
	if err := dead.Run(); err != nil {
		t.Fatalf("could not run the throwaway process: %v", err)
	}
	deadPID := dead.Process.Pid
	var staleID int64
	if err := f.db.QueryRow(`
INSERT INTO external_scans (task_id, status, policy, targets, pid) VALUES ($1,'running','lab-only','["lab.example.test"]',$2) RETURNING id`,
		f.taskID, deadPID).Scan(&staleID); err != nil {
		t.Fatal(err)
	}

	code, out := f.post(t, map[string]any{
		"task_id": f.taskID, "targets": []string{"https://lab.example.test/app"}, "scope_assertion": "lab box",
	})
	if code != http.StatusAccepted {
		t.Fatalf("POST = %d: %v, want 202 after the dead row was closed", code, out)
	}
	pid := intField(out, "pid")
	if pid > 0 {
		t.Cleanup(func() { _ = exec.Command("kill", "-9", itoaPID(pid)).Run() })
	}

	var status, reason string
	if err := f.db.QueryRow(`SELECT status, error FROM external_scans WHERE id=$1`, staleID).Scan(&status, &reason); err != nil {
		t.Fatal(err)
	}
	if status != "failed" {
		t.Fatalf("the stale row is %q, want failed", status)
	}
	if !strings.Contains(reason, "is gone") {
		t.Fatalf("stale row reason = %q, want it to say the engine is gone", reason)
	}
}

// A row that never got a process - the request died between the insert and the
// spawn - is closed the same way, with its own reason.
func TestStrixStartClosesAQueuedRowWithNoProcess(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 is not installed - the bridge cannot be spawned")
	}
	f := strixRouteSetup(t)
	var staleID int64
	if err := f.db.QueryRow(`
INSERT INTO external_scans (task_id, status, policy, targets) VALUES ($1,'queued','lab-only','["lab.example.test"]') RETURNING id`,
		f.taskID).Scan(&staleID); err != nil {
		t.Fatal(err)
	}
	code, out := f.post(t, map[string]any{
		"task_id": f.taskID, "targets": []string{"https://lab.example.test/app"}, "scope_assertion": "lab box",
	})
	if code != http.StatusAccepted {
		t.Fatalf("POST = %d: %v, want 202", code, out)
	}
	if pid := intField(out, "pid"); pid > 0 {
		t.Cleanup(func() { _ = exec.Command("kill", "-9", itoaPID(pid)).Run() })
	}
	var status, reason string
	if err := f.db.QueryRow(`SELECT status, error FROM external_scans WHERE id=$1`, staleID).Scan(&status, &reason); err != nil {
		t.Fatal(err)
	}
	if status != "failed" || !strings.Contains(reason, "never reported a process") {
		t.Fatalf("stale row = %q/%q, want failed with the no-process reason", status, reason)
	}
}

// The case that matters in a container: the engine is killed and stays a zombie
// because nothing reaps it. A signal-0 check calls that alive, so the row would
// stay running and the task would stay closed for ever. The state letter is what
// tells the two apart.
func TestStrixStartClosesARowWhoseEngineIsAZombie(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 is not installed - the bridge cannot be spawned")
	}
	f := strixRouteSetup(t)

	// A child of this process: killed but not waited for, so it is a zombie.
	child := exec.Command("sleep", "60")
	if err := child.Start(); err != nil {
		t.Fatalf("could not start the throwaway child: %v", err)
	}
	zombiePID := child.Process.Pid
	if err := child.Process.Kill(); err != nil {
		t.Fatalf("could not kill the throwaway child: %v", err)
	}
	t.Cleanup(func() { _ = child.Wait() }) // reap it at the end, not before the assertions
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if state, ok := strixProcState(zombiePID); ok && (state == "Z" || state == "X" || state == "x") {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if state, ok := strixProcState(zombiePID); !ok || (state != "Z" && state != "X" && state != "x") {
		t.Skipf("the throwaway child is not a zombie here (state=%q ok=%v)", state, ok)
	}
	if strixProcessAlive(zombiePID) {
		t.Fatal("a zombie reads as alive, so a killed engine would keep its task closed")
	}

	var staleID int64
	if err := f.db.QueryRow(`
INSERT INTO external_scans (task_id, status, policy, targets, pid) VALUES ($1,'running','lab-only','["lab.example.test"]',$2) RETURNING id`,
		f.taskID, zombiePID).Scan(&staleID); err != nil {
		t.Fatal(err)
	}
	code, out := f.post(t, map[string]any{
		"task_id": f.taskID, "targets": []string{"https://lab.example.test/app"}, "scope_assertion": "lab box",
	})
	if code != http.StatusAccepted {
		t.Fatalf("POST = %d: %v, want 202 after the zombie row was closed", code, out)
	}
	if pid := intField(out, "pid"); pid > 0 {
		t.Cleanup(func() { _ = exec.Command("kill", "-9", itoaPID(pid)).Run() })
	}
	var status string
	if err := f.db.QueryRow(`SELECT status FROM external_scans WHERE id=$1`, staleID).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != "failed" {
		t.Fatalf("the zombie row is %q, want failed", status)
	}
}

// A task that does not exist is refused as the caller's mistake: a 400 with the
// id named, not a 500 carrying a foreign-key constraint, and no scan row (from
// the #267 review).
func TestStrixStartRefusesAnUnknownTask(t *testing.T) {
	f := strixRouteSetup(t)

	code, out := f.post(t, map[string]any{
		"task_id": 999999999, "targets": []string{"https://lab.example.test/app"}, "scope_assertion": "lab box",
	})
	if code != http.StatusBadRequest {
		t.Fatalf("start for an unknown task = %d: %v, want 400", code, out)
	}
	if msg, _ := out["error"].(string); !strings.Contains(msg, "no task 999999999") {
		t.Fatalf("refusal = %q, want it to name the missing task", msg)
	}
	var rows int
	if err := f.db.QueryRow(`SELECT count(*) FROM external_scans WHERE task_id=999999999`).Scan(&rows); err != nil {
		t.Fatal(err)
	}
	if rows != 0 {
		t.Fatalf("%d scan rows were written for a task that does not exist", rows)
	}
}

package server

// 021 T030: a finished scan's findings are imported once, through the bridge.
//
// PG test: needs a PostgreSQL database (VIRUSAI_PG_DSN); skipped without one.
// The engine is a fake `strix` that writes a report and exits 2, so no Docker.

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/abdelrhmansilem/virusai/db"
)

// sha256InEvidence finds a report hash in a finding's evidence JSON.
var sha256InEvidence = regexp.MustCompile(`"sha256"\s*:\s*"[0-9a-f]{64}"`)

// fakeReportingEngine answers --version, then writes a run.json and a
// vulnerabilities.json into its working directory and exits 2, which is the
// upstream contract's "imported findings".
func fakeReportingEngine(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "docker"), []byte("#!/bin/sh\necho 24.0.7\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	script := "#!/bin/sh\n" +
		"if [ \"$1\" = \"--version\" ]; then echo 'strix 1.7.1'; exit 0; fi\n" +
		"printf '{\"status\":\"done\"}\\n' > run.json\n" +
		"cat > vulnerabilities.json <<'JSON'\n" +
		`{"vulnerabilities":[{"id":"STRIX-0001","title":"SQL injection in /login",` +
		`"description":"The parameter reaches the query unsanitised.","impact":"Authentication bypass.",` +
		`"target":"https://lab.example.test","technical_analysis":"Concatenated into the query.",` +
		`"poc_description":"Send a quote.","poc_script_code":"curl -d \"username=' OR 1=1--\"",` +
		`"remediation_steps":"Parameterise the query.","evidence":"Response 200 with the dashboard.",` +
		`"assumptions":"The lab database is reachable.","counterevidence":"A WAF would block it.",` +
		`"confidence":"observed","severity_change_conditions":"A blocking WAF lowers it.","fix_effort":"low",` +
		`"cvss_breakdown":{"AV":"N","AC":"L","PR":"N","UI":"N","S":"U","C":"H","I":"H","A":"N"}}]}` + "\n" +
		"JSON\n" +
		"exit 2\n"
	strixPath := filepath.Join(dir, "strix")
	if err := os.WriteFile(strixPath, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return strixPath
}

func strixImportSetup(t *testing.T) (*db.DB, *Server, int64, string, string) {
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
	strixPath := fakeReportingEngine(t)
	root := t.TempDir()
	t.Setenv(strixBridgeScriptEnv, filepath.Join("..", "bridge", "strix", "server.py"))
	t.Setenv(strixBridgeRunRootEnv, root)

	task, err := d.CreateTaskWithOptions("021 import wire", "strix import", db.TaskCreateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	_, _ = d.Exec(`DELETE FROM external_scan_allowlist WHERE entry=$1`, "lab.example.test")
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
	s.jwtKey = []byte("strix-import-test-key")
	if _, reason, err := s.SyncStrixBridge(t.Context()); err != nil || reason != "" {
		t.Fatalf("the bridge could not be registered: %v %s", err, reason)
	}
	token, err := signJWT(s.jwtKey)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = d.Exec(`DELETE FROM external_scan_imports WHERE scan_id IN (SELECT id FROM external_scans WHERE task_id=$1)`, task.ID)
		_, _ = d.Exec(`DELETE FROM external_scans WHERE task_id=$1`, task.ID)
		_, _ = d.Exec(`DELETE FROM finding_events WHERE finding_id IN (SELECT id FROM findings WHERE task_id=$1)`, task.ID)
		_, _ = d.Exec(`DELETE FROM findings WHERE task_id=$1`, task.ID)
		_, _ = d.Exec(`DELETE FROM hunting_violations WHERE task_id=$1`, task.ID)
		_, _ = d.Exec(`DELETE FROM external_scan_allowlist WHERE entry=$1`, "lab.example.test")
		_, _ = d.Exec(`DELETE FROM settings WHERE key LIKE 'strix.%'`)
		_, _ = d.Exec(`DELETE FROM mcp_servers WHERE name=$1`, strixBridgeServerName)
		_, _ = d.Exec(`DELETE FROM tasks WHERE id=$1`, task.ID)
	})
	return d, s, task.ID, token, root
}

func strixPost(t *testing.T, s *Server, token, path string, body map[string]any) (int, map[string]any) {
	t.Helper()
	raw, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(string(raw)))
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

// A finished scan's findings are imported once: the first call creates the
// candidate, the second reports it as already seen, and the run's files are
// attached with their hashes.
func TestStrixImportAfterAScanFinishes(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 is not installed - the bridge cannot be spawned")
	}
	d, s, taskID, token, root := strixImportSetup(t)

	code, started := strixPost(t, s, token, "/api/strix/scans", map[string]any{
		"task_id": taskID, "targets": []string{"https://lab.example.test/app"}, "scope_assertion": "lab box",
	})
	if code != http.StatusAccepted {
		t.Fatalf("start = %d: %v", code, started)
	}
	id := int64(intField(started, "id"))

	// The fake engine writes its report and exits; wait for the file it leaves.
	deadline := time.Now().Add(10 * time.Second)
	reportPath := filepath.Join(root, "scan-"+itoaID(id), "vulnerabilities.json")
	for time.Now().Before(deadline) {
		if _, err := os.Stat(reportPath); err == nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if _, err := os.Stat(reportPath); err != nil {
		t.Fatalf("the engine left no report: %v", err)
	}

	code, out := strixPost(t, s, token, "/api/strix/scans/"+itoaID(id)+"/import", nil)
	if code != http.StatusOK {
		t.Fatalf("import = %d: %v", code, out)
	}
	if out["created"] != float64(1) {
		t.Fatalf("import = %v, want one created candidate", out)
	}
	if out["scan_state"] != "done" {
		t.Fatalf("scan_state = %v, want done from the run's own file", out["scan_state"])
	}
	// The bridge hashes every report file it finds, including the run's own
	// logs, so the count is only a floor here; what must be right is that the
	// finding's evidence names the report it came from, with its hash.
	if n, _ := out["artifacts"].(float64); n < 2 {
		t.Fatalf("artifacts = %v, want at least the run's two report files", out["artifacts"])
	}
	var evidenceJSON string
	if err := d.QueryRow(`SELECT e.evidence::text FROM finding_events e
		JOIN findings f ON f.id = e.finding_id
		WHERE f.task_id=$1 AND e.event_type='evidence'`, taskID).Scan(&evidenceJSON); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(evidenceJSON, "vulnerabilities.json") {
		t.Fatalf("the finding's evidence does not name the report it came from: %s", evidenceJSON)
	}
	if !sha256InEvidence.MatchString(evidenceJSON) {
		t.Fatalf("the finding's evidence carries no sha256: %s", evidenceJSON)
	}

	var lifecycle, foundBy string
	if err := d.QueryRow(`SELECT lifecycle_state, found_by FROM findings WHERE task_id=$1`, taskID).
		Scan(&lifecycle, &foundBy); err != nil {
		t.Fatal(err)
	}
	if lifecycle != "candidate" || foundBy != "tool" {
		t.Fatalf("finding = %q/%q, want candidate/tool", lifecycle, foundBy)
	}

	// Once: the second import is the same candidate and the same ledger row.
	code, again := strixPost(t, s, token, "/api/strix/scans/"+itoaID(id)+"/import", nil)
	if code != http.StatusOK {
		t.Fatalf("second import = %d: %v", code, again)
	}
	if again["created"] != float64(0) || again["duplicates"] != float64(1) {
		t.Fatalf("second import = %v, want nothing created and one duplicate", again)
	}
	var rows int
	if err := d.QueryRow(`SELECT count(*) FROM findings WHERE task_id=$1`, taskID).Scan(&rows); err != nil {
		t.Fatal(err)
	}
	if rows != 1 {
		t.Fatalf("%d findings after two imports", rows)
	}
}

// A scan that is still running is refused rather than imported empty-handed.
func TestStrixImportRefusesARunningScan(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 is not installed - the bridge cannot be spawned")
	}
	_, s, taskID, token, _ := strixImportSetup(t)

	// A row that is running, with no engine behind it: the bridge reports the
	// state from the run directory, which says running here.
	var id int64
	if err := s.m.pg.QueryRow(`
INSERT INTO external_scans (task_id, status, policy, targets) VALUES ($1,'running','lab-only','["lab.example.test"]') RETURNING id`,
		taskID).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(os.Getenv(strixBridgeRunRootEnv), "scan-"+itoaID(id)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(os.Getenv(strixBridgeRunRootEnv), "scan-"+itoaID(id), "run.json"),
		[]byte(`{"status":"running"}`), 0o644); err != nil {
		t.Fatal(err)
	}

	code, out := strixPost(t, s, token, "/api/strix/scans/"+itoaID(id)+"/import", nil)
	if code != http.StatusConflict {
		t.Fatalf("import of a running scan = %d: %v, want 409", code, out)
	}
	if !strings.Contains(out["error"].(string), "still running") {
		t.Fatalf("refusal = %v, want it to say the scan is still running", out)
	}
}

// An unknown scan is a 404, not a 500 and not an empty import.
func TestStrixImportRefusesAnUnknownScan(t *testing.T) {
	_, s, _, token, _ := strixImportSetup(t)

	code, out := strixPost(t, s, token, "/api/strix/scans/999999999/import", nil)
	if code != http.StatusNotFound {
		t.Fatalf("import of an unknown scan = %d: %v, want 404", code, out)
	}
	code, out = strixPost(t, s, token, "/api/strix/scans/notanumber/import", nil)
	if code != http.StatusBadRequest {
		t.Fatalf("import with a non-numeric id = %d: %v, want 400", code, out)
	}
}

// The import is an operator write, so it sits behind the same auth as every
// other /api route: no token, no import.
func TestStrixImportNeedsAToken(t *testing.T) {
	_, s, _, token, _ := strixImportSetup(t)

	if code, _ := strixPost(t, s, "", "/api/strix/scans/1/import", nil); code != http.StatusUnauthorized {
		t.Fatalf("import without a token = %d, want 401", code)
	}
	// And a signed token does reach the handler, so the 401 above is the auth
	// layer and not a route that answers 401 to everything.
	if code, out := strixPost(t, s, token, "/api/strix/scans/1/import", nil); code == http.StatusUnauthorized {
		t.Fatalf("a signed token was refused: %v", out)
	}
}

func itoaID(id int64) string {
	body, _ := json.Marshal(id)
	return string(body)
}

// A start that died between the row and the spawn leaves a queued row. An import
// on it must close it, or the one-live-scan index keeps the task blocked until
// another start (from the #264 review).
func TestStrixImportClosesAQueuedRow(t *testing.T) {
	d, s, taskID, token, root := strixImportSetup(t)

	var id int64
	if err := d.QueryRow(`
INSERT INTO external_scans (task_id, status, policy, targets) VALUES ($1,'queued','lab-only','["lab.example.test"]') RETURNING id`,
		taskID).Scan(&id); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, "scan-"+itoaID(id))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "run.json"), []byte(`{"status":"failed"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	report := `{"vulnerabilities":[{"id":"STRIX-0009","title":"Reflected XSS in /search",` +
		`"description":"The parameter is echoed unescaped.","impact":"Script execution.",` +
		`"target":"https://lab.example.test","evidence":"Alert fires.",` +
		`"cvss_breakdown":{"AV":"N","AC":"L","PR":"N","UI":"R","S":"C","C":"L","I":"L","A":"N"}}]}`
	if err := os.WriteFile(filepath.Join(dir, "vulnerabilities.json"), []byte(report), 0o644); err != nil {
		t.Fatal(err)
	}

	code, out := strixPost(t, s, token, "/api/strix/scans/"+itoaID(id)+"/import", nil)
	if code != http.StatusOK {
		t.Fatalf("import of a queued row = %d: %v", code, out)
	}
	var status string
	if err := d.QueryRow(`SELECT status FROM external_scans WHERE id=$1`, id).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != "done" {
		t.Fatalf("row = %q after an import, want done - a queued row left behind blocks the task", status)
	}
}

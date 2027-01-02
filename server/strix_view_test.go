package server

// 021 T027: the two reads the panel is built on.
//
// PG test: needs a PostgreSQL database (VIRUSAI_PG_DSN); skipped without one.

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/abdelrhmansilem/virusai/db"
)

func strixViewFixture(t *testing.T) (*db.DB, *Server, int64, int64) {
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

	task, err := d.CreateTaskWithOptions("021 view", "strix view", db.TaskCreateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var scanID int64
	if err := d.QueryRow(
		`INSERT INTO external_scans (task_id, status, policy, mode, targets, run_dir, started_by)
		 VALUES ($1,'running','lab-only','standard','["lab.example.test"]','/tmp/run-1','operator') RETURNING id`,
		task.ID).Scan(&scanID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = d.Exec(`DELETE FROM external_scan_imports WHERE scan_id=$1`, scanID)
		_, _ = d.Exec(`DELETE FROM external_scans WHERE id=$1`, scanID)
		_, _ = d.Exec(`DELETE FROM tasks WHERE id=$1`, task.ID)
	})
	s := &Server{m: &Manager{pg: d}}
	s.jwtKey = []byte("strix-view-test-key")
	return d, s, task.ID, scanID
}

func getStrix(t *testing.T, s *Server, path string) (int, map[string]any) {
	t.Helper()
	token, err := signJWT(s.jwtKey)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("%s returned non-JSON: %s", path, rec.Body.String())
	}
	return rec.Code, out
}

// A running scan reads as live, with its policy and its targets, because the
// panel has to show what is running and under which policy it started.
func TestStrixScansView(t *testing.T) {
	_, s, taskID, scanID := strixViewFixture(t)
	code, out := getStrix(t, s, "/api/strix/scans?limit=5")
	if code != http.StatusOK {
		t.Fatalf("GET scans = %d: %v", code, out)
	}
	scans, _ := out["scans"].([]any)
	if len(scans) == 0 {
		t.Fatalf("no scans returned: %v", out)
	}
	var found map[string]any
	for _, raw := range scans {
		row, _ := raw.(map[string]any)
		if int64(row["id"].(float64)) == scanID {
			found = row
			break
		}
	}
	if found == nil {
		t.Fatalf("scan %d missing from %v", scanID, scans)
	}
	if found["status"] != "running" || found["is_live"] != true {
		t.Fatalf("status = %v/%v, want running and live", found["status"], found["is_live"])
	}
	if found["policy"] != "lab-only" {
		t.Fatalf("policy = %v, want lab-only as it was in force", found["policy"])
	}
	if int64(found["task_id"].(float64)) != taskID {
		t.Fatalf("task_id = %v, want %d", found["task_id"], taskID)
	}
	if found["target_count"] != float64(1) {
		t.Fatalf("targets = %v, want one target", found["targets"])
	}
}

// An import row shows what the importer did, including a refusal, and carries the
// finding it points at when there is one.
func TestStrixImportsView(t *testing.T) {
	d, s, taskID, scanID := strixViewFixture(t)
	var findingID int64
	if err := d.QueryRow(
		`INSERT INTO findings (task_id, vulnclass, name, severity, summary, evidence, worker, asset_ids, found_by, lifecycle_state)
		 VALUES ($1,'CWE-89','SQL injection','critical','summary','evidence','tool','[]','tool','candidate') RETURNING id`,
		taskID).Scan(&findingID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = d.Exec(`DELETE FROM findings WHERE id=$1`, findingID) })
	for _, row := range []struct {
		key, status, reason string
		finding             any
	}{
		{"STRIX-0001", "imported", "", findingID},
		{"STRIX-0002", "refused", "cvss: has unknown metric(s) made_up", nil},
	} {
		if _, err := d.Exec(
			`INSERT INTO external_scan_imports (scan_id, source, external_key, finding_id, status, reason)
			 VALUES ($1,'strix-json',$2,$3,$4,$5)`,
			scanID, row.key, row.finding, row.status, row.reason); err != nil {
			t.Fatal(err)
		}
	}

	code, out := getStrix(t, s, "/api/strix/imports")
	if code != http.StatusOK {
		t.Fatalf("GET imports = %d: %v", code, out)
	}
	imports, _ := out["imports"].([]any)
	if len(imports) != 2 {
		t.Fatalf("imports = %v, want two", imports)
	}
	seen := map[string]map[string]any{}
	for _, raw := range imports {
		row, _ := raw.(map[string]any)
		seen[row["external_key"].(string)] = row
	}
	imported := seen["STRIX-0001"]
	if imported == nil || imported["status"] != "imported" || imported["finding_name"] != "SQL injection" {
		t.Fatalf("imported row = %v, want the finding it created", imported)
	}
	if imported["lifecycle_state"] != "candidate" {
		t.Fatalf("lifecycle = %v, want candidate", imported["lifecycle_state"])
	}
	refused := seen["STRIX-0002"]
	if refused == nil || refused["status"] != "refused" || !strings.Contains(refused["reason"].(string), "made_up") {
		t.Fatalf("refused row = %v, want its reason kept", refused)
	}
	if int64(refused["finding_id"].(float64)) != 0 {
		t.Fatalf("a refused row points at finding %v", refused["finding_id"])
	}
}

// A page size is a positive number or it is refused: a panel that asked for
// "everything" would be reading an unbounded table.
func TestStrixViewsRefuseABadLimit(t *testing.T) {
	_, s, _, _ := strixViewFixture(t)
	for _, path := range []string{"/api/strix/scans?limit=0", "/api/strix/imports?limit=-3", "/api/strix/scans?limit=lots"} {
		code, out := getStrix(t, s, path)
		if code != http.StatusBadRequest {
			t.Fatalf("%s = %d: %v, want 400", path, code, out)
		}
	}
	// The cap is applied rather than refused: asking for more than the maximum
	// still answers, with the maximum.
	code, out := getStrix(t, s, "/api/strix/scans?limit=100000")
	if code != http.StatusOK {
		t.Fatalf("a large limit was refused: %d %v", code, out)
	}
	if out["limit"] != float64(strixViewMaxLimit) {
		t.Fatalf("limit = %v, want it capped at %d", out["limit"], strixViewMaxLimit)
	}
}

// The other half of is_live: a scan that finished, failed or was cancelled is
// not live, whatever its timestamps say. Without this case, `IsLive = true`
// passes the suite - which is the mutation the review found.
func TestStrixScansViewNotLiveWhenFinished(t *testing.T) {
	d, s, _, _ := strixViewFixture(t)
	// One scan per status, inserted directly: the partial unique index only
	// allows one live scan per task, so the finished ones carry no task id.
	statuses := []string{"done", "failed", "cancelled"}
	ids := map[int64]string{}
	for _, status := range statuses {
		var id int64
		if err := d.QueryRow(
			`INSERT INTO external_scans (task_id, status, policy, targets) VALUES (NULL,$1,'lab-only','["lab.example.test"]') RETURNING id`,
			status).Scan(&id); err != nil {
			t.Fatal(err)
		}
		ids[id] = status
		scanID := id
		t.Cleanup(func() { _, _ = d.Exec(`DELETE FROM external_scans WHERE id=$1`, scanID) })
	}

	code, out := getStrix(t, s, "/api/strix/scans?limit=200")
	if code != http.StatusOK {
		t.Fatalf("GET scans = %d: %v", code, out)
	}
	scans, _ := out["scans"].([]any)
	checked := 0
	for _, raw := range scans {
		row, _ := raw.(map[string]any)
		status, ok := ids[int64(row["id"].(float64))]
		if !ok {
			continue
		}
		checked++
		if row["is_live"] != false {
			t.Fatalf("scan %v with status %q reads as live", row["id"], status)
		}
	}
	if checked != len(statuses) {
		t.Fatalf("checked %d of %d finished scans", checked, len(statuses))
	}
}

package agent

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	actool "github.com/Autumn-27/norma/tool"
	"github.com/abdelrhmansilem/virusai/db"
)

const nucleiFindingsFixture = `{"template-id":"CVE-2021-44228","info":{"name":"Log4Shell","severity":"critical"},"host":"https://app.scan-findings.example.com","matched-at":"https://app.scan-findings.example.com/login","matcher-name":"word","extracted-results":["jndi"]}
{"template-id":"tech-detect","info":{"name":"nginx","severity":"info"},"host":"https://app.scan-findings.example.com","matched-at":"https://app.scan-findings.example.com/","matcher-name":"word"}
{"template-id":"exposed-panel","info":{"name":"Admin panel","severity":"medium"},"host":"https://app.scan-findings.example.com","matched-at":"https://app.scan-findings.example.com/admin","matcher-name":"status"}
`

// 019 T014: a nuclei file puts its real-severity hits into the candidate path,
// once, linked to the asset the same ingest wrote. Info severities stay facts.
func TestIngestNucleiFilesFindings(t *testing.T) {
	d := testDB(t)
	t.Cleanup(func() { _ = d.Close() })
	task, err := d.CreateTaskWithOptions("ingest nuclei findings", "scan-findings.example.com", db.TaskCreateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	const where = `domain LIKE '%scan-findings.example.com' OR url LIKE '%scan-findings.example.com%'`
	t.Cleanup(func() {
		_, _ = d.Exec(`DELETE FROM findings WHERE task_id=$1`, task.ID)
		_ = d.DeleteTask(task.ID)
		_, _ = d.Exec(`DELETE FROM assets WHERE ` + where)
	})
	store := d.Exploration(task.ExplorationID)
	tsx := NewToolSet(store, "worker-1")
	tsx.SetTaskID(task.ID)
	tsx.SetAssetStore(d.Assets(), d.Companies())

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "nuclei.jsonl"), []byte(nucleiFindingsFixture), 0o600); err != nil {
		t.Fatal(err)
	}
	tool := tsx.ingestScanOutput()
	call := func() map[string]any {
		t.Helper()
		in, _ := json.Marshal(map[string]string{"format": "nuclei-jsonl", "path": "nuclei.jsonl"})
		res, err := tool.Call(context.Background(), in, &actool.ToolContext{WorkingDir: dir})
		if err != nil {
			t.Fatal(err)
		}
		var out map[string]any
		if err := json.Unmarshal([]byte(res.Flatten()), &out); err != nil {
			t.Fatalf("result not JSON: %s", res.Flatten())
		}
		return out
	}

	first := call()
	if got := first["findings_added"]; got != float64(2) {
		t.Fatalf("first ingest added %v findings, want 2 (critical + medium): %v", got, first)
	}
	if got := first["findings_skipped"]; got != float64(1) {
		t.Fatalf("info severity was not counted as skipped: %v", first["findings_skipped"])
	}

	// The same file again: nothing new, both hits recognised.
	second := call()
	if got := second["findings_added"]; got != float64(0) {
		t.Fatalf("re-ingest added %v findings, want 0: %v", got, second)
	}
	if got := second["findings_existing"]; got != float64(2) {
		t.Fatalf("re-ingest saw %v existing findings, want 2: %v", got, second)
	}

	// One row per hit, both at candidate, each linked to an asset of this ingest.
	var count int
	if err := d.QueryRow(`SELECT count(*) FROM findings WHERE task_id=$1`, task.ID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 2 {
		t.Fatalf("findings for the run = %d, want 2", count)
	}
	rows, err := d.Query(`SELECT lifecycle_state, severity, COALESCE(asset_ids::text,'[]'), COALESCE(tool_key,'') FROM findings WHERE task_id=$1 ORDER BY severity`, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var state, severity, assets, key string
		if err := rows.Scan(&state, &severity, &assets, &key); err != nil {
			t.Fatal(err)
		}
		if state != "candidate" {
			t.Fatalf("%s finding state = %q, want candidate", severity, state)
		}
		if key == "" {
			t.Fatalf("%s finding has no dedupe key", severity)
		}
		if assets == "[]" || assets == "" {
			t.Fatalf("%s finding is not linked to the asset the ingest wrote: %q", severity, assets)
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
}

package db

// 021 T005: the migration's guarantees, tested rather than described. The
// interesting ones are the constraints, because they are what a second caller
// cannot bypass: one live scan per task, a closed status set, and an allowlist
// that cannot hold the same entry twice.

import "testing"

func TestExternalScansSchema(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		t.Skipf("postgres unavailable (%v) - skipping", err)
	}
	t.Cleanup(func() { d.Close() })

	task, err := d.CreateTaskWithOptions("021 migration probe", "probe", TaskCreateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cleanupErr(t, "task", d.DeleteTask(task.ID)) })

	insertScan := func(status string) error {
		_, err := d.Exec(`INSERT INTO external_scans (task_id, status) VALUES ($1,$2)`, task.ID, status)
		return err
	}

	// One live scan per task: a second queued or running row is refused, so the
	// concurrency rule holds even if the bridge's own check is bypassed.
	if err := insertScan("queued"); err != nil {
		t.Fatalf("the first queued scan was refused: %v", err)
	}
	if err := insertScan("running"); err == nil {
		t.Fatal("a second live scan was accepted for the same task")
	}
	if err := insertScan("done"); err != nil {
		t.Fatalf("a finished scan was refused: %v", err)
	}
	if err := insertScan("queued"); err == nil {
		t.Fatal("a queued scan was accepted while another was live")
	}

	// A status outside the five is refused: the state machine reads this column.
	if err := insertScan("almost-done"); err == nil {
		t.Fatal("an unknown scan status was accepted")
	}

	// The allowlist refuses a duplicate entry, so "on the list" is one fact.
	//
	// The entry is global rather than scoped to the task, so this test removes it
	// itself: a row left behind makes the next run fail on the first insert, which
	// is how a passing test becomes a flaky one.
	const allowEntry = "lab.example.test"
	if _, err := d.Exec(`DELETE FROM external_scan_allowlist WHERE entry=$1`, allowEntry); err != nil {
		t.Fatalf("clearing a leftover allowlist entry: %v", err)
	}
	t.Cleanup(func() {
		_, _ = d.Exec(`DELETE FROM external_scan_allowlist WHERE entry=$1`, allowEntry)
	})
	if _, err := d.Exec(`INSERT INTO external_scan_allowlist (entry) VALUES ($1)`, allowEntry); err != nil {
		t.Fatalf("first allowlist entry refused: %v", err)
	}
	if _, err := d.Exec(`INSERT INTO external_scan_allowlist (entry) VALUES ($1)`, allowEntry); err == nil {
		t.Fatal("a duplicate allowlist entry was accepted")
	}

	// An import row needs a scan, and points at the finding it produced. A scan
	// deleted takes its import rows with it; a finding deleted leaves the record
	// of the import behind (ON DELETE SET NULL), because "we imported this and
	// the finding is gone" is still something an operator needs to read.
	var scanID int64
	if err := d.QueryRow(`SELECT id FROM external_scans WHERE task_id=$1 AND status='queued'`, task.ID).Scan(&scanID); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec(`INSERT INTO external_scan_imports (scan_id, external_key, status) VALUES ($1,'k1','imported')`, scanID); err != nil {
		t.Fatalf("import row refused: %v", err)
	}
	if _, err := d.Exec(`INSERT INTO external_scan_imports (scan_id, external_key, status) VALUES ($1,'k1','imported')`, scanID); err == nil {
		t.Fatal("the same external key was imported twice")
	}
	if _, err := d.Exec(`INSERT INTO external_scan_imports (scan_id, external_key, status) VALUES ($1,'k2','maybe')`, scanID); err == nil {
		t.Fatal("an unknown import status was accepted")
	}
}

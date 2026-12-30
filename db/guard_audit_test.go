package db

import (
	"context"
	"testing"
	"time"
)

// FR-05 retention: a purge with the 90-day window deletes rows past it and
// keeps the rest. The purge is one global DELETE by design (housekeeping, not a
// per-task call), so this test only asserts on the rows it inserted itself.
func TestGuardAuditRetentionPurgesOnlyOldRows(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		t.Skipf("postgres unavailable (%v)", err)
	}
	defer d.Close()
	ctx := context.Background()

	const taskID = 9007199254740
	clean := func() {
		if _, err := d.ExecContext(ctx, `DELETE FROM guard_audit WHERE task_id=$1`, taskID); err != nil {
			t.Fatalf("clean guard_audit: %v", err)
		}
	}
	clean()
	defer clean()

	old := time.Now().Add(-91 * 24 * time.Hour).Unix()
	recent := time.Now().Add(-89 * 24 * time.Hour).Unix()
	for _, ts := range []int64{old, recent} {
		if err := d.InsertGuardAudit(ctx, taskID, ts, "Shell", "block", "deny rule", "rm -rf /"); err != nil {
			t.Fatalf("insert guard audit row: %v", err)
		}
	}

	if _, err := d.PurgeOldGuardAudit(ctx, 90*24*time.Hour); err != nil {
		t.Fatalf("purge: %v", err)
	}

	var kept int64
	if err := d.QueryRowContext(ctx, `SELECT count(*) FROM guard_audit WHERE task_id=$1`, taskID).Scan(&kept); err != nil {
		t.Fatalf("count kept rows: %v", err)
	}
	if kept != 1 {
		t.Fatalf("rows kept=%d want 1 (the 89-day-old row)", kept)
	}
	var ts int64
	if err := d.QueryRowContext(ctx, `SELECT ts FROM guard_audit WHERE task_id=$1`, taskID).Scan(&ts); err != nil {
		t.Fatalf("read kept row: %v", err)
	}
	if ts != recent {
		t.Fatalf("kept row ts=%d want the recent row %d (the 91-day-old row should be gone)", ts, recent)
	}
}

// A guard audit row written through the sink's path is readable by the query
// API with its filters (FR-05 / FR-14): the write and the read agree.
func TestGuardAuditQueryReadsPersistedRow(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		t.Skipf("postgres unavailable (%v)", err)
	}
	defer d.Close()
	ctx := context.Background()

	const taskID = 9007199254741
	if _, err := d.ExecContext(ctx, `DELETE FROM guard_audit WHERE task_id=$1`, taskID); err != nil {
		t.Fatalf("clean guard_audit: %v", err)
	}
	defer d.ExecContext(ctx, `DELETE FROM guard_audit WHERE task_id=$1`, taskID)

	ts := time.Now().Unix()
	if err := d.InsertGuardAudit(ctx, taskID, ts, "Shell", "block", "deny rule", "curl target"); err != nil {
		t.Fatalf("insert: %v", err)
	}

	got, err := d.QueryGuardAudit(ctx, GuardAuditFilter{TaskID: taskID, Tool: "Shell", Action: "block", Limit: 10})
	if err != nil {
		t.Fatalf("query: %v", err)
	}
	if got.Total != 1 || len(got.Entries) != 1 {
		t.Fatalf("total=%d entries=%d want 1/1", got.Total, len(got.Entries))
	}
	if e := got.Entries[0]; e.Command != "curl target" || e.TaskID != taskID {
		t.Fatalf("entry=%+v want command %q on task %d", e, "curl target", taskID)
	}
}

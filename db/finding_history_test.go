package db

import (
	"context"
	"strings"
	"testing"
)

func historyFinding(t *testing.T, d *DB) int64 {
	t.Helper()
	id, err := d.AddFinding(0, 0, "history-test", "test vulnerability", "medium", "summary", "evidence", "worker", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = d.DeleteFinding(id) })
	return id
}

// T016 / FR-012: every status move is recorded with who moved it and why.
func TestTriageHistoryAppends(t *testing.T) {
	d := openTestPG(t)
	ctx := context.Background()
	id := historyFinding(t, d)

	n, err := d.SetFindingStatusBy(ctx, id, FindingConfirmed, "analyst", "reproduced by hand")
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("rows affected = %d, want 1", n)
	}
	events, err := d.TriageEvents(ctx, id, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 {
		t.Fatalf("%d events, want 1", len(events))
	}
	e := events[0]
	if e.ToStatus != FindingConfirmed || e.Actor != "analyst" || e.Reason != "reproduced by hand" {
		t.Fatalf("event = %+v", e)
	}
	if e.FromStatus == e.ToStatus {
		t.Fatalf("event records a move that did not happen: %+v", e)
	}

	// Setting the status it already holds is not a change and writes nothing.
	n, err = d.SetFindingStatusBy(ctx, id, FindingConfirmed, "analyst", "again")
	if err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("a no-op status write affected %d rows", n)
	}
	if events, _ = d.TriageEvents(ctx, id, 10); len(events) != 1 {
		t.Fatalf("a no-op wrote history: %+v", events)
	}

	// An unknown status is refused rather than stored.
	if _, err := d.SetFindingStatusBy(ctx, id, "probably-fine", "analyst", ""); err == nil {
		t.Fatal("an unknown status was accepted")
	}
	// A missing finding is not an error, it is nothing to do.
	if n, err := d.SetFindingStatusBy(ctx, 999999999, FindingConfirmed, "analyst", ""); err != nil || n != 0 {
		t.Fatalf("missing finding: n=%d err=%v", n, err)
	}
}

func TestTriageHistoryGoesWithTheFinding(t *testing.T) {
	d := openTestPG(t)
	ctx := context.Background()
	id := historyFinding(t, d)
	if _, err := d.SetFindingStatusBy(ctx, id, FindingConfirmed, "analyst", "ok"); err != nil {
		t.Fatal(err)
	}
	if _, err := d.DeleteFinding(id); err != nil {
		t.Fatal(err)
	}
	var left int
	if err := d.QueryRow(`SELECT count(*) FROM finding_triage_events WHERE finding_id=$1`, id).Scan(&left); err != nil {
		t.Fatal(err)
	}
	if left != 0 {
		t.Fatalf("%d triage rows survived the finding", left)
	}
}

// T017 / FR-013: a revision appends exactly the fields that moved.
func TestReviseFindingAppendsHistory(t *testing.T) {
	d := openTestPG(t)
	ctx := context.Background()
	id := historyFinding(t, d)

	moved, err := d.ReviseFinding(ctx, id, map[string]any{
		"severity":    "critical",
		"cvss_vector": "CVSS:3.1/AV:N/AC:L/PR:N/UI:N/S:U/C:H/I:H/A:H",
		"cvss_score":  9.8,
	}, "analyst", "the impact was wider than first measured")
	if err != nil {
		t.Fatal(err)
	}
	if len(moved) != 3 {
		t.Fatalf("moved = %v, want three fields", moved)
	}
	var severity, vector string
	var score float64
	if err := d.QueryRow(`SELECT severity, cvss_vector, cvss_score FROM findings WHERE id=$1`, id).Scan(&severity, &vector, &score); err != nil {
		t.Fatal(err)
	}
	if severity != "critical" || vector == "" || score != 9.8 {
		t.Fatalf("revision did not land: %q %q %v", severity, vector, score)
	}
	history, err := d.UpdateHistoryFor(ctx, id, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(history) != 1 {
		t.Fatalf("%d history rows, want 1", len(history))
	}
	if history[0].Actor != "analyst" || !strings.Contains(history[0].Reason, "wider") {
		t.Fatalf("history row = %+v", history[0])
	}
	change, ok := history[0].Changes["severity"].(map[string]any)
	if !ok || change["to"] != "critical" {
		t.Fatalf("history does not record the severity move: %+v", history[0].Changes)
	}
}

func TestReviseFindingRefusesAndIgnores(t *testing.T) {
	d := openTestPG(t)
	ctx := context.Background()
	id := historyFinding(t, d)

	if _, err := d.ReviseFinding(ctx, id, map[string]any{"status": "fixed"}, "analyst", ""); err == nil {
		t.Fatal("a revision was allowed to move the status outside the triage path")
	}
	if _, err := d.ReviseFinding(ctx, id, map[string]any{}, "analyst", ""); err == nil {
		t.Fatal("an empty revision was accepted")
	}
	if _, err := d.ReviseFinding(ctx, 999999999, map[string]any{"severity": "low"}, "analyst", ""); err == nil {
		t.Fatal("a revision of a missing finding was accepted")
	}

	// Repeating the current value is not a change.
	moved, err := d.ReviseFinding(ctx, id, map[string]any{"severity": "medium"}, "analyst", "no-op")
	if err != nil {
		t.Fatal(err)
	}
	if len(moved) != 0 {
		t.Fatalf("a no-op revision moved %v", moved)
	}
	if history, _ := d.UpdateHistoryFor(ctx, id, 10); len(history) != 0 {
		t.Fatalf("a no-op revision wrote history: %+v", history)
	}
}

package db

import (
	"context"
	"testing"
)

// T023 TestDedupeCanonical (storage half): candidates are the findings that share
// the key, in the same task, excluding the finding being written.
func TestDedupeCandidatesByRootCauseKey(t *testing.T) {
	d := openTestPG(t)
	ctx := context.Background()
	task, err := d.CreateTask("dedupe", "fixture", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.DeleteFindingsByTask(task.ID); d.DeleteTask(task.ID) })

	write := func(name string, key string) int64 {
		t.Helper()
		id, err := d.AddFinding(task.ID, 0, "SQL Injection", name, "medium", "summary", "evidence", "worker", nil)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := d.Exec(`UPDATE findings SET root_cause_key=$1 WHERE id=$2`, key, id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	first := write("Union injection in id", "abc123")
	second := write("Boolean injection in sort", "abc123")
	other := write("q echoed", "zzz999")

	candidates, err := d.FindDedupeCandidates(ctx, "abc123", task.ID, 0, 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(candidates) != 2 || candidates[0].ID != second || candidates[1].ID != first {
		t.Fatalf("candidates = %+v, want the two with the key, newest first", candidates)
	}

	// Excluding the finding being written is how a revision does not match itself.
	candidates, err = d.FindDedupeCandidates(ctx, "abc123", task.ID, second, 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(candidates) != 1 || candidates[0].ID != first {
		t.Fatalf("exclude self failed: %+v", candidates)
	}

	// A different task is a different report: its findings are not candidates.
	otherTask, err := d.CreateTask("dedupe other", "fixture", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.DeleteFindingsByTask(otherTask.ID); d.DeleteTask(otherTask.ID) })
	if _, err := d.AddFinding(otherTask.ID, 0, "SQL Injection", "Union injection in id", "medium", "s", "e", "w", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec(`UPDATE findings SET root_cause_key='abc123' WHERE task_id=$1`, otherTask.ID); err != nil {
		t.Fatal(err)
	}
	candidates, err = d.FindDedupeCandidates(ctx, "abc123", task.ID, 0, 5)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range candidates {
		if c.ID == other {
			t.Fatal("a finding from another task was offered as a candidate")
		}
	}

	// An empty key finds nothing rather than everything.
	if got, err := d.FindDedupeCandidates(ctx, "", task.ID, 0, 5); err != nil || got != nil {
		t.Fatalf("empty key returned %+v, %v", got, err)
	}
}

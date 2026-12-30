package server

import (
	"context"
	"strings"
	"testing"

	"github.com/abdelrhmansilem/virusai/db"
	"github.com/abdelrhmansilem/virusai/report"
)

// T023 TestDedupeCanonical: the second report of the same defect points at the
// first, and the verdict says who decided and why.
func TestDedupeCanonical(t *testing.T) {
	s, m, _ := p4aHarness(t)
	pg := m.pg
	task, err := m.CreateTaskWithOptions("dedupe judge", "goal", db.TaskCreateOptions{Role: "validator"})
	if err != nil {
		t.Fatal(err)
	}
	taskID := delegateTaskID(task.ID)
	t.Cleanup(func() { pg.DeleteFindingsByTask(taskID); _ = pg.DeleteTask(taskID) })

	first, err := pg.AddFinding(taskID, 0, "SQL Injection", "Union injection in id", "medium", "summary", "evidence", "worker", nil)
	if err != nil {
		t.Fatal(err)
	}
	key := report.RootCauseKey("app.example", "SQL Injection", "Union injection in id")
	if key == "" {
		t.Fatal("no key")
	}
	if _, err := pg.Exec(`UPDATE findings SET root_cause_key=$1 WHERE id=$2`, key, first); err != nil {
		t.Fatal(err)
	}

	in := db.RecordFindingInput{
		TaskID: taskID, VulnClass: "SQL Injection", Name: "Union injection in id",
		Target: "app.example", Summary: "summary", Evidence: "evidence", Worker: "worker",
	}
	verdict, err := findingDedupe{s: s}.Decide(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	if verdict.RootCauseKey != key {
		t.Fatalf("key = %q, want the computed one", verdict.RootCauseKey)
	}
	if verdict.CanonicalID != first {
		t.Fatalf("canonical = %d, want the existing finding %d", verdict.CanonicalID, first)
	}
	if verdict.Model != "deterministic" {
		t.Fatalf("model = %q, want deterministic", verdict.Model)
	}
	if !strings.Contains(verdict.Reason, "root-cause key") {
		t.Fatalf("reason = %q", verdict.Reason)
	}

	// A configured profile that is not usable falls back to the deterministic
	// answer and says so, rather than failing the finding or pretending a model
	// judged it.
	t.Setenv(dedupeProfileEnv, "999999")
	fallback, err := findingDedupe{s: s}.Decide(context.Background(), in)
	if err != nil {
		t.Fatalf("an unusable profile failed the finding: %v", err)
	}
	if fallback.Model != "deterministic" || !strings.Contains(fallback.Reason, "fallback") {
		t.Fatalf("fallback verdict = %+v", fallback)
	}

	// A finding with no key at all (an empty target, class and name) records
	// nothing rather than matching everything.
	empty, err := findingDedupe{s: s}.Decide(context.Background(), db.RecordFindingInput{TaskID: taskID})
	if err != nil {
		t.Fatal(err)
	}
	if empty != (db.Dedupe{}) {
		t.Fatalf("an empty finding produced a verdict: %+v", empty)
	}
}

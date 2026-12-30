package server

import (
	"database/sql"
	"os"
	"strconv"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib" // "pgx" driver, the one the engine's own DB uses
)

// TestTaskWithNothingCreatedNeverSettlesDone pins the invariant the observed bug
// broke: a task that never had a goal and never had an intent settles failed, not
// done, whatever brought it to an empty frontier.
//
// It goes through settleGoalless, which is what the planner loop calls, rather
// than setting an internal mark - the earlier version of this test set the mark
// itself and therefore exercised the branch instead of the sequence that reaches
// it, which is how a fix that did not fix the run passed its own test.
func TestTaskWithNothingCreatedNeverSettlesDone(t *testing.T) {
	m, err := NewManager(t.TempDir(), "")
	if err != nil {
		t.Fatalf("open manager: %v", err)
	}
	defer m.Close()
	e := NewEngine(m)

	// Nothing was ever created for this task: no goal, no intent.
	empty, err := m.CreateTask("never started", "hunt app.example.com", nil, 0, 0)
	if err != nil {
		t.Fatalf("create task: %v", err)
	}
	e.settleGoalless(empty)
	if row := taskRow(t, m, empty.ID); row != "failed" {
		t.Fatalf("a task with nothing created settled %q, want failed", row)
	}
	if reason := endReason(t, empty.ID); reason != "provider_unavailable" {
		t.Fatalf("end_reason = %q, want provider_unavailable", reason)
	}

	// A task that pursued something settles done: this is the human
	// direct-inject shape, goal-less by design but not empty.
	worked, err := m.CreateTask("direct inject", "hunt app.example.com", nil, 0, 0)
	if err != nil {
		t.Fatalf("create task: %v", err)
	}
	if _, err := worked.Store.AddNode("intent", map[string]any{"text": "check /login"}, 0, "done", "user", nil); err != nil {
		t.Fatalf("add intent: %v", err)
	}
	e.settleGoalless(worked)
	if row := taskRow(t, m, worked.ID); row != "done" {
		t.Fatalf("a task that had work settled %q, want done", row)
	}
}

// taskRow reads one task's persisted status.
func taskRow(t *testing.T, m *Manager, id string) string {
	t.Helper()
	n, err := strconv.ParseInt(id, 10, 64)
	if err != nil {
		t.Fatalf("task id %q: %v", id, err)
	}
	row, err := m.PG().GetTask(n)
	if err != nil {
		t.Fatalf("read task %s: %v", id, err)
	}
	return row.Status
}

// endReason reads the column the status alone cannot show. It uses the test's own
// connection because db.Task does not expose end_reason, and widening that query
// surface to satisfy one test would be the tail wagging the dog.
func endReason(t *testing.T, id string) string {
	t.Helper()
	dsn := os.Getenv("VIRUSAI_PG_DSN")
	if dsn == "" {
		t.Skip("VIRUSAI_PG_DSN is not set")
	}
	conn, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open %s: %v", dsn, err)
	}
	defer conn.Close()
	var reason string
	if err := conn.QueryRow(`SELECT end_reason FROM tasks WHERE id = $1`, id).Scan(&reason); err != nil {
		t.Fatalf("read end_reason: %v", err)
	}
	return reason
}

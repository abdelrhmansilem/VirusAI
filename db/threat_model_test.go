package db

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// TestThreatModelStoreRoundTrip covers the store's contract: one model per
// (task, target), a re-save that updates in place rather than duplicating, and a
// not_found that is distinguishable from a query failure.
func TestThreatModelStoreRoundTrip(t *testing.T) {
	d, _ := openBackfillTestDB(t)
	ctx := context.Background()
	taskID := seedHuntingTask(t, d)

	if _, err := d.GetThreatModel(ctx, taskID, "app.example.com"); !errors.Is(err, ErrThreatModelNotFound) {
		t.Fatalf("GetThreatModel on a fresh target = %v, want ErrThreatModelNotFound", err)
	}

	first, err := d.SaveThreatModel(ctx, ThreatModel{
		TaskID: taskID, TargetKey: "app.example.com", Body: "trusted boundary: the session cookie", Mode: "standard",
	})
	if err != nil {
		t.Fatalf("SaveThreatModel: %v", err)
	}
	if first.ID == 0 || first.Mode != "standard" {
		t.Fatalf("stored model = %+v", first)
	}

	second, err := d.SaveThreatModel(ctx, ThreatModel{
		TaskID: taskID, TargetKey: "app.example.com", Body: "trusted boundary: the session cookie and the admin API", Mode: "deep",
	})
	if err != nil {
		t.Fatalf("re-save: %v", err)
	}
	if second.ID != first.ID {
		t.Fatalf("re-save created a second model (%d then %d), want one per (task, target)", first.ID, second.ID)
	}
	if !strings.Contains(second.Body, "admin API") || second.Mode != "deep" {
		t.Fatalf("re-save did not update the body and mode: %+v", second)
	}

	// A second target in the same run gets its own model.
	other, err := d.SaveThreatModel(ctx, ThreatModel{TaskID: taskID, TargetKey: "api.example.com", Body: "inferred"})
	if err != nil {
		t.Fatalf("second target: %v", err)
	}
	if other.ID == first.ID {
		t.Fatal("a different target reused the first model")
	}
	models, err := d.ListThreatModels(ctx, taskID)
	if err != nil {
		t.Fatalf("ListThreatModels: %v", err)
	}
	if len(models) != 2 {
		t.Fatalf("ListThreatModels returned %d models, want 2", len(models))
	}

	// Required inputs are refused rather than stored half-formed.
	if _, err := d.SaveThreatModel(ctx, ThreatModel{TaskID: taskID}); err == nil {
		t.Fatal("SaveThreatModel accepted a model with no target key")
	}
	if _, err := d.SaveThreatModel(ctx, ThreatModel{TargetKey: "x"}); err == nil {
		t.Fatal("SaveThreatModel accepted a model with no task")
	}
}

// TestAmendmentIsAppendOnly covers US1 acceptance 3: an amendment carries the
// agent that wrote it and never rewrites the body, and the fold/accept gate can
// tell pending from handled.
func TestAmendmentIsAppendOnly(t *testing.T) {
	d, _ := openBackfillTestDB(t)
	ctx := context.Background()
	taskID := seedHuntingTask(t, d)

	model, err := d.SaveThreatModel(ctx, ThreatModel{TaskID: taskID, TargetKey: "app.example.com", Body: "original body"})
	if err != nil {
		t.Fatalf("SaveThreatModel: %v", err)
	}

	a1, err := d.AddAmendment(ctx, model.ID, "agent-aaaa", "the admin API is also internet-facing")
	if err != nil {
		t.Fatalf("AddAmendment: %v", err)
	}
	if a1.AgentID != "agent-aaaa" || a1.AcceptedAt != nil {
		t.Fatalf("amendment = %+v, want attributed and pending", a1)
	}
	if _, err := d.AddAmendment(ctx, model.ID, "agent-bbbb", ""); err == nil {
		t.Fatal("AddAmendment accepted an empty body")
	}

	stored, err := d.GetThreatModel(ctx, taskID, "app.example.com")
	if err != nil {
		t.Fatalf("GetThreatModel: %v", err)
	}
	if stored.Body != "original body" {
		t.Fatalf("the model body changed after an amendment: %q", stored.Body)
	}

	pending, err := d.PendingAmendments(ctx, model.ID)
	if err != nil {
		t.Fatalf("PendingAmendments: %v", err)
	}
	if len(pending) != 1 {
		t.Fatalf("pending = %d, want 1", len(pending))
	}
	if err := d.AcceptAmendment(ctx, a1.ID, "folded into the body"); err != nil {
		t.Fatalf("AcceptAmendment: %v", err)
	}
	pending, err = d.PendingAmendments(ctx, model.ID)
	if err != nil {
		t.Fatalf("PendingAmendments after accept: %v", err)
	}
	if len(pending) != 0 {
		t.Fatalf("pending after accept = %d, want 0", len(pending))
	}
	all, err := d.ListAmendments(ctx, model.ID)
	if err != nil {
		t.Fatalf("ListAmendments: %v", err)
	}
	if len(all) != 1 || all[0].AcceptedAt == nil || all[0].AcceptedReason != "folded into the body" {
		t.Fatalf("accepted amendment = %+v", all)
	}
	// Retried finish calls are safe: accepting twice keeps the first timestamp
	// and does not error.
	if err := d.AcceptAmendment(ctx, a1.ID, "folded into the body"); err != nil {
		t.Fatalf("AcceptAmendment retry: %v", err)
	}
	if err := d.AcceptAmendment(ctx, a1.ID+9999, "x"); err == nil {
		t.Fatal("AcceptAmendment accepted an unknown id")
	}
}

// TestNotesAndTodos covers attribution on notes and the todo state machine,
// including the refusal of a state outside the closed set.
func TestNotesAndTodos(t *testing.T) {
	d, _ := openBackfillTestDB(t)
	ctx := context.Background()
	taskID := seedHuntingTask(t, d)

	note, err := d.AddNote(ctx, taskID, "agent-aaaa", "the staging host answers on 8443 too")
	if err != nil {
		t.Fatalf("AddNote: %v", err)
	}
	if note.AgentID != "agent-aaaa" {
		t.Fatalf("note attribution = %q", note.AgentID)
	}
	if _, err := d.AddNote(ctx, taskID, "agent-aaaa", ""); err == nil {
		t.Fatal("AddNote accepted an empty body")
	}
	notes, err := d.ListNotes(ctx, taskID)
	if err != nil {
		t.Fatalf("ListNotes: %v", err)
	}
	if len(notes) != 1 {
		t.Fatalf("notes = %d, want 1", len(notes))
	}

	todo, err := d.AddTodo(ctx, taskID, "agent-bbbb", "app.example.com", "test the password reset flow")
	if err != nil {
		t.Fatalf("AddTodo: %v", err)
	}
	if todo.State != "open" || todo.Owner != "agent-bbbb" || todo.Surface != "app.example.com" {
		t.Fatalf("todo = %+v", todo)
	}
	done, err := d.SetTodoState(ctx, todo.ID, "done")
	if err != nil {
		t.Fatalf("SetTodoState: %v", err)
	}
	if done.State != "done" {
		t.Fatalf("state = %q, want done", done.State)
	}
	if _, err := d.SetTodoState(ctx, todo.ID, "finished"); err == nil {
		t.Fatal("SetTodoState accepted a state outside the closed set")
	}
	if _, err := d.SetTodoState(ctx, todo.ID+9999, "done"); err == nil {
		t.Fatal("SetTodoState accepted an unknown todo id")
	}
}

// seedHuntingTask inserts the task the hunting tables hang off, so the tests
// exercise the real foreign keys rather than a nullable column.
func seedHuntingTask(t *testing.T, d *DB) int64 {
	t.Helper()
	var expID int64
	if err := d.QueryRow(`INSERT INTO explorations (description, goal) VALUES ('hunting test', 'hunting test') RETURNING id`).Scan(&expID); err != nil {
		t.Fatalf("seed exploration: %v", err)
	}
	var id int64
	if err := d.QueryRow(`INSERT INTO tasks (name, description, goal, exploration_id)
		VALUES ('hunting test', '', 'hunting test', $1) RETURNING id`, expID).Scan(&id); err != nil {
		t.Fatalf("seed task: %v", err)
	}
	return id
}

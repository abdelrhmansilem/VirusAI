package server

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	"github.com/abdelrhmansilem/virusai/db"
)

// 019e T018/T019: notes are attributed and append-only, todos carry an owner and
// a surface, and neither crosses into another run.
func TestNotesAndTodos(t *testing.T) {
	s, m, _ := p4aHarness(t)
	task, err := m.CreateTaskWithOptions("019e notes", "goal", db.TaskCreateOptions{Role: "recon"})
	if err != nil {
		t.Fatal(err)
	}
	taskID, err := strconv.ParseInt(task.ID, 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	ctx := delegateCtx(taskID, "recon-actor")

	// Notes: an empty body is refused, a real one is stored with its author.
	res, err := s.toolNoteAdd().Call(ctx, json.RawMessage(`{"body":"   "}`), nil)
	if err != nil || !res.IsError || !strings.Contains(res.Flatten(), "empty") {
		t.Fatalf("empty note: err=%v %q", err, res.Flatten())
	}
	res, err = s.toolNoteAdd().Call(ctx, json.RawMessage(`{"body":"/admin/export ignores the tenant header; worth a second look"}`), nil)
	if err != nil || res.IsError {
		t.Fatalf("note_add: err=%v %q", err, res.Flatten())
	}
	res, err = s.toolNoteList().Call(ctx, json.RawMessage(`{}`), nil)
	if err != nil || res.IsError {
		t.Fatalf("note_list: err=%v %q", err, res.Flatten())
	}
	var notes struct {
		Count int `json:"count"`
		Notes []struct {
			AgentID string `json:"agent_id"`
			Body    string `json:"body"`
		} `json:"notes"`
	}
	if err := json.Unmarshal([]byte(res.Flatten()), &notes); err != nil {
		t.Fatalf("note_list not JSON: %s", res.Flatten())
	}
	if notes.Count != 1 || notes.Notes[0].AgentID == "" || !strings.Contains(notes.Notes[0].Body, "tenant header") {
		t.Fatalf("note not attributed or lost: %+v", notes)
	}

	// Todos: owner and surface are required, the state moves, and another run
	// cannot reach this todo.
	res, err = s.toolTodoAdd().Call(ctx, json.RawMessage(`{"surface":"api.example.com","body":"test IDOR"}`), nil)
	if err != nil || !res.IsError || !strings.Contains(res.Flatten(), "owner is required") {
		t.Fatalf("todo without owner: err=%v %q", err, res.Flatten())
	}
	res, err = s.toolTodoAdd().Call(ctx, json.RawMessage(`{"owner":"recon-2","surface":"api.example.com","body":"test IDOR on /export"}`), nil)
	if err != nil || res.IsError {
		t.Fatalf("todo_add: err=%v %q", err, res.Flatten())
	}
	var added struct {
		Todo struct {
			ID int64 `json:"id"`
		} `json:"todo"`
	}
	if err := json.Unmarshal([]byte(res.Flatten()), &added); err != nil || added.Todo.ID == 0 {
		t.Fatalf("todo_add result: %s", res.Flatten())
	}
	res, err = s.toolTodoUpdate().Call(ctx, json.RawMessage(`{"todo_id":`+strconv.FormatInt(added.Todo.ID, 10)+`,"state":"in_progress"}`), nil)
	if err != nil || res.IsError {
		t.Fatalf("todo_update: err=%v %q", err, res.Flatten())
	}
	res, err = s.toolTodoUpdate().Call(ctx, json.RawMessage(`{"todo_id":`+strconv.FormatInt(added.Todo.ID, 10)+`,"state":"finished"}`), nil)
	if err != nil || !res.IsError || !strings.Contains(res.Flatten(), "not one of") {
		t.Fatalf("unknown state: err=%v %q", err, res.Flatten())
	}
	res, err = s.toolTodoList().Call(ctx, json.RawMessage(`{}`), nil)
	if err != nil || res.IsError || !strings.Contains(res.Flatten(), "in_progress") {
		t.Fatalf("todo_list: err=%v %q", err, res.Flatten())
	}

	other, err := m.CreateTaskWithOptions("019e notes other", "goal", db.TaskCreateOptions{Role: "recon"})
	if err != nil {
		t.Fatal(err)
	}
	otherID, err := strconv.ParseInt(other.ID, 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	otherCtx := delegateCtx(otherID, "other-actor")
	res, err = s.toolTodoUpdate().Call(otherCtx, json.RawMessage(`{"todo_id":`+strconv.FormatInt(added.Todo.ID, 10)+`,"state":"done"}`), nil)
	if err != nil || !res.IsError || !strings.Contains(res.Flatten(), "belongs to another run") {
		t.Fatalf("cross-run todo update: err=%v %q", err, res.Flatten())
	}
	// The other run sees no notes of this one.
	res, err = s.toolNoteList().Call(otherCtx, json.RawMessage(`{}`), nil)
	if err != nil || res.IsError || strings.Contains(res.Flatten(), "tenant header") {
		t.Fatalf("cross-run note read: err=%v %q", err, res.Flatten())
	}
}

// FR-018: think is private. It writes no note, no event and nothing else the
// next agent or the report could read.
func TestThinkWritesNothing(t *testing.T) {
	s, m, _ := p4aHarness(t)
	task, err := m.CreateTaskWithOptions("019e think", "goal", db.TaskCreateOptions{Role: "recon"})
	if err != nil {
		t.Fatal(err)
	}
	taskID, err := strconv.ParseInt(task.ID, 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	ctx := delegateCtx(taskID, "recon-actor")

	res, err := s.toolThink().Call(ctx, json.RawMessage(`{"thought":"the export endpoint may not check tenant scope; try a second tenant id"}`), nil)
	if err != nil || res.IsError {
		t.Fatalf("think: err=%v %q", err, res.Flatten())
	}
	if strings.Contains(strings.ToLower(res.Flatten()), "tenant scope") {
		t.Fatalf("think echoed the thought back into the transcript: %q", res.Flatten())
	}
	// No note was written, and the empty-thought case is refused.
	notes, err := s.m.pg.ListNotes(t.Context(), taskID)
	if err != nil {
		t.Fatal(err)
	}
	if len(notes) != 0 {
		t.Fatalf("think wrote %d notes", len(notes))
	}
	res, err = s.toolThink().Call(ctx, json.RawMessage(`{"thought":"  "}`), nil)
	if err != nil || !res.IsError {
		t.Fatalf("empty thought accepted: %q", res.Flatten())
	}
}

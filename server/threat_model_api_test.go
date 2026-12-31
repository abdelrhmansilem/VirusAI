package server

// 019 T025 backend: the operator view of a run's threat models.

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"testing"

	"github.com/abdelrhmansilem/virusai/db"
)

func threatModelFixture(t *testing.T) (*Server, *Manager, func(method, path, body string) (int, map[string]any), int64, string) {
	t.Helper()
	s, m, request := p4aHarness(t)
	task, err := m.CreateTask("threat model api", "local", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	tid, err := strconv.ParseInt(task.ID, 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { m.pg.DeleteTask(tid) })
	ctx := context.Background()
	if _, err := m.pg.SaveThreatModel(ctx, db.ThreatModel{TaskID: tid, TargetKey: "acme.example", Body: "# Surface\n\n- login\n", Mode: "standard"}); err != nil {
		t.Fatal(err)
	}
	model, err := m.pg.GetThreatModel(ctx, tid, "acme.example")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.pg.AddAmendment(ctx, model.ID, "hunter-1", "the login form also posts to /api/session"); err != nil {
		t.Fatal(err)
	}
	return s, m, request, tid, task.ID
}

// The list carries every model of the task with its amendment counts, and no
// body: the list is for choosing, not for reading a model in full.
func TestThreatModelListCountsAmendments(t *testing.T) {
	_, _, request, _, taskID := threatModelFixture(t)
	code, out := request(http.MethodGet, fmt.Sprintf("/api/tasks/%s/threat-models", taskID), "")
	if code != http.StatusOK {
		t.Fatalf("list refused: code=%d out=%v", code, out)
	}
	models, _ := out["models"].([]any)
	if len(models) != 1 {
		t.Fatalf("%d models, want 1: %v", len(models), out)
	}
	m := models[0].(map[string]any)
	if m["target_key"] != "acme.example" || m["mode"] != "standard" {
		t.Fatalf("summary = %v", m)
	}
	if int(m["amendments"].(float64)) != 1 || int(m["unfolded"].(float64)) != 1 {
		t.Fatalf("amendment counts = %v / %v, want 1 / 1", m["amendments"], m["unfolded"])
	}
	if _, has := m["body"]; has {
		t.Fatal("the list carries the model body")
	}
	if int(m["body_bytes"].(float64)) == 0 {
		t.Fatal("body_bytes is 0 for a model that has a body")
	}
}

// One model comes back with its body and its amendments, unfolded counted.
func TestThreatModelDetailReturnsBodyAndAmendments(t *testing.T) {
	_, _, request, _, taskID := threatModelFixture(t)
	code, out := request(http.MethodGet, fmt.Sprintf("/api/tasks/%s/threat-models/acme.example", taskID), "")
	if code != http.StatusOK {
		t.Fatalf("detail refused: code=%d out=%v", code, out)
	}
	model, _ := out["model"].(map[string]any)
	if model == nil {
		t.Fatalf("no model in %v", out)
	}
	if body, _ := model["body"].(string); body == "" {
		t.Fatal("the detail has no body")
	}
	if int(model["unfolded"].(float64)) != 1 {
		t.Fatalf("unfolded = %v, want 1", model["unfolded"])
	}
	am, _ := model["amendments"].([]any)
	if len(am) != 1 {
		t.Fatalf("%d amendments, want 1", len(am))
	}
}

// A target with no model is a named 404, not an empty model.
func TestThreatModelMissingTargetIsNamedNotFound(t *testing.T) {
	_, _, request, _, taskID := threatModelFixture(t)
	code, out := request(http.MethodGet, fmt.Sprintf("/api/tasks/%s/threat-models/never-saved.example", taskID), "")
	if code != http.StatusNotFound {
		t.Fatalf("code = %d, want 404: %v", code, out)
	}
	if out["reason"] != "not_found" {
		t.Fatalf("the 404 is not named: %v", out)
	}
	if _, has := out["model"]; has {
		t.Fatal("a 404 carried a model")
	}
}

// Another task's model is not reachable through this task's id: the lookup is
// scoped by task, so the same target key under another task is a different row.
func TestThreatModelIsScopedToItsTask(t *testing.T) {
	_, m, request, _, taskID := threatModelFixture(t)
	other, err := m.CreateTask("threat model api other", "local", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	otherID, _ := strconv.ParseInt(other.ID, 10, 64)
	t.Cleanup(func() { m.pg.DeleteTask(otherID) })

	// The other task does not see this model in its list.
	code, out := request(http.MethodGet, fmt.Sprintf("/api/tasks/%s/threat-models", other.ID), "")
	if code != http.StatusOK {
		t.Fatalf("list refused: code=%d", code)
	}
	if models, _ := out["models"].([]any); len(models) != 0 {
		t.Fatalf("another task's list carries %d models", len(models))
	}
	// And the same key under the other task is not found.
	if code, _ := request(http.MethodGet, fmt.Sprintf("/api/tasks/%s/threat-models/acme.example", other.ID), ""); code != http.StatusNotFound {
		t.Fatalf("another task could read this model: code=%d", code)
	}
	// The owning task still can.
	if code, _ := request(http.MethodGet, fmt.Sprintf("/api/tasks/%s/threat-models/acme.example", taskID), ""); code != http.StatusOK {
		t.Fatalf("the owning task lost its model: code=%d", code)
	}
}

// An unknown task is a 404, and the endpoint never creates anything: a read of
// a target that does not exist leaves no row behind.
func TestThreatModelReadDoesNotCreate(t *testing.T) {
	_, m, request, tid, taskID := threatModelFixture(t)
	if code, _ := request(http.MethodGet, "/api/tasks/99999999/threat-models", ""); code != http.StatusNotFound {
		t.Fatalf("unknown task: code=%d", code)
	}
	if code, _ := request(http.MethodGet, fmt.Sprintf("/api/tasks/%s/threat-models/ghost.example", taskID), ""); code != http.StatusNotFound {
		t.Fatalf("missing target: code=%d, want 404", code)
	}
	models, err := m.pg.ListThreatModels(context.Background(), tid)
	if err != nil {
		t.Fatal(err)
	}
	if len(models) != 1 {
		t.Fatalf("%d models after reading a missing target, want the original 1", len(models))
	}
}

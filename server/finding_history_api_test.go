package server

import (
	"context"
	"fmt"
	"net/http"
	"testing"

	"github.com/abdelrhmansilem/virusai/db"
)

// 020b T016/T017 over HTTP: a triage move records who and why, and the finding's
// event feed answers "what happened to this" with all three trails.
func TestFindingStatusMoveRecordsHistory(t *testing.T) {
	s, m, request := p4aHarness(t)
	pg := m.pg
	task, err := m.CreateTaskWithOptions("triage history", "goal", db.TaskCreateOptions{Role: "validator"})
	if err != nil {
		t.Fatal(err)
	}
	id := reviewFinding(t, pg, delegateTaskID(task.ID), "VirusAI", db.LifecycleCandidate)
	_ = s

	code, out := request(http.MethodPut, fmt.Sprintf("/api/findings/%d/status", id),
		`{"status":"confirmed","reason":"reproduced by hand"}`)
	if code != http.StatusOK {
		t.Fatalf("status move refused: code=%d out=%v", code, out)
	}
	if changed, _ := out["changed"].(bool); !changed {
		t.Fatalf("the move did not report a change: %v", out)
	}

	events, err := pg.TriageEvents(context.Background(), id, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 || events[0].ToStatus != "confirmed" || events[0].Reason != "reproduced by hand" || events[0].Actor == "" {
		t.Fatalf("triage history = %+v", events)
	}

	// Moving to the status it already holds writes nothing.
	code, out = request(http.MethodPut, fmt.Sprintf("/api/findings/%d/status", id), `{"status":"confirmed"}`)
	if code != http.StatusOK {
		t.Fatalf("second move refused: code=%d out=%v", code, out)
	}
	if changed, _ := out["changed"].(bool); changed {
		t.Fatalf("a no-op move reported a change: %v", out)
	}
	if events, _ = pg.TriageEvents(context.Background(), id, 10); len(events) != 1 {
		t.Fatalf("a no-op move wrote history: %+v", events)
	}

	// An unknown status is a bad request, not a stored value.
	if code, _ = request(http.MethodPut, fmt.Sprintf("/api/findings/%d/status", id), `{"status":"looks-fine"}`); code != http.StatusBadRequest {
		t.Fatalf("an unknown status was accepted: code=%d", code)
	}

	// The actor comes from the authenticated request, never from the body: a
	// request that could name its own actor would make the trail worthless.
	code, out = request(http.MethodPut, fmt.Sprintf("/api/findings/%d/status", id),
		`{"status":"fixed","reason":"patched","actor":"someone-else","user":"someone-else"}`)
	if code != http.StatusOK {
		t.Fatalf("move with a body actor refused: code=%d out=%v", code, out)
	}
	events, _ = pg.TriageEvents(context.Background(), id, 10)
	if len(events) != 2 {
		t.Fatalf("expected two moves, got %+v", events)
	}
	if events[0].Actor == "someone-else" {
		t.Fatalf("the body set the actor: %+v", events[0])
	}
	if events[0].Actor == "" {
		t.Fatalf("the actor is empty; it must be the authenticated user: %+v", events[0])
	}

	// The event feed carries the triage trail alongside the lifecycle events.
	code, out = request(http.MethodGet, fmt.Sprintf("/api/findings/%d/events", id), "")
	if code != http.StatusOK {
		t.Fatalf("events refused: code=%d out=%v", code, out)
	}
	triage, _ := out["triage"].([]any)
	if len(triage) != 2 {
		t.Fatalf("event feed does not carry the triage trail: %v", out)
	}
	if _, ok := out["history"]; !ok {
		t.Fatalf("event feed does not carry the revision trail: %v", out)
	}
}

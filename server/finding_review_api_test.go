package server

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/abdelrhmansilem/virusai/db"
)

// The HTTP actor is the JWT subject "VirusAI" (see signJWT). Role comes from the
// task row. These tests reuse p4aHarness from projects_api_test.go.

func TestFindingReviewHTTPSelfValidationViolation(t *testing.T) {
	s, m, request := p4aHarness(t)
	pg := m.pg
	task, err := m.CreateTaskWithOptions("http selfval", "goal", db.TaskCreateOptions{Role: "validator"})
	if err != nil {
		t.Fatal(err)
	}
	taskID := delegateTaskID(task.ID)
	id := reviewFinding(t, pg, taskID, "VirusAI", db.LifecycleCandidate)
	_ = s

	code, out := request(http.MethodPost, fmt.Sprintf("/api/findings/%d/critique", id),
		`{"kill_conditions":[{"condition":"x"}],"verdict":"survives"}`)
	if code != http.StatusForbidden {
		t.Fatalf("finder own HTTP critique must be refused: code=%d out=%v", code, out)
	}
	reason, _ := out["error"].(string)
	if !strings.Contains(reason, "self-validation") {
		t.Fatalf("refusal must name self-validation: %v", out)
	}
	v, _ := pg.GetFindingView(context.Background(), id)
	if v.LifecycleState != db.LifecycleCandidate {
		t.Fatalf("state changed on refused HTTP review: %q", v.LifecycleState)
	}
	events, _ := pg.ListFindingEvents(context.Background(), id)
	var violations int
	for _, e := range events {
		if e.EventType == "violation" {
			violations++
		}
	}
	if violations != 1 {
		t.Fatalf("HTTP self-validation must emit one violation event, got %d", violations)
	}
}
func TestFindingReviewHTTPReviewFlow(t *testing.T) {
	s, m, request := p4aHarness(t)
	_ = s
	pg := m.pg
	task, err := m.CreateTaskWithOptions("http review", "goal", db.TaskCreateOptions{Role: "validator"})
	if err != nil {
		t.Fatal(err)
	}
	taskID := delegateTaskID(task.ID)
	// found_by is a different actor, so the HTTP actor VirusAI may review it.
	id := reviewFinding(t, pg, taskID, "finder", db.LifecycleCandidate)

	code, out := request(http.MethodPost, fmt.Sprintf("/api/findings/%d/critique", id),
		`{"kill_conditions":[{"condition":"repro fails clean"}],"verdict":"survives"}`)
	if code != http.StatusOK {
		t.Fatalf("HTTP critique: code=%d out=%v", code, out)
	}
	code, out = request(http.MethodPost, fmt.Sprintf("/api/findings/%d/validate", id),
		`{"gates":[{"name":"replay","result":"pass"},{"name":"impact","result":"pass"}],"poc_artifact":"poc/1","replay_artifact":"clean/1","verdict":"reproduced"}`)
	if code != http.StatusOK {
		t.Fatalf("HTTP validate: code=%d out=%v", code, out)
	}
	v, _ := pg.GetFindingView(context.Background(), id)
	if v.LifecycleState != db.LifecycleValidated {
		t.Fatalf("state after HTTP review = %q", v.LifecycleState)
	}
	code, out = request(http.MethodGet, fmt.Sprintf("/api/findings/%d/events", id), "")
	if code != http.StatusOK {
		t.Fatalf("GET events: code=%d out=%v", code, out)
	}
	events, ok := out["events"].([]any)
	if !ok || len(events) < 2 {
		t.Fatalf("events response = %v", out)
	}
}
func TestFindingReviewHTTPCoverageGaps(t *testing.T) {
	s, m, request := p4aHarness(t)
	_ = s
	pg := m.pg
	task, err := m.CreateTaskWithOptions("http coverage", "goal", db.TaskCreateOptions{Role: "validator"})
	if err != nil {
		t.Fatal(err)
	}
	taskID := delegateTaskID(task.ID)
	t.Cleanup(func() { _, _ = pg.Exec(`DELETE FROM coverage WHERE task_id=$1`, taskID) })

	code, out := request(http.MethodPost, fmt.Sprintf("/api/tasks/%d/coverage/record", taskID),
		`{"asset":"api.example.com","class":"sqli","state":"blocked","reason":"WAF blocks payloads"}`)
	if code != http.StatusOK {
		t.Fatalf("record coverage: code=%d out=%v", code, out)
	}
	code, out = request(http.MethodPost, fmt.Sprintf("/api/tasks/%d/coverage/record", taskID),
		`{"asset":"api.example.com","class":"ssrf","state":"tested"}`)
	if code != http.StatusOK {
		t.Fatalf("record tested coverage: code=%d out=%v", code, out)
	}
	code, out = request(http.MethodGet, fmt.Sprintf("/api/tasks/%d/squad-coverage", taskID), "")
	if code != http.StatusOK {
		t.Fatalf("manager coverage view: code=%d out=%v", code, out)
	}
	sum, ok := out["summary"].(map[string]any)
	if !ok || sum["Blocked"].(float64) != 1 || sum["Tested"].(float64) != 1 {
		t.Fatalf("coverage summary = %v", out)
	}
	gaps, ok := out["report_gaps"].([]any)
	if !ok || len(gaps) != 1 {
		t.Fatalf("want one blocked report gap, got %v", out["report_gaps"])
	}
	gap := gaps[0].(map[string]any)
	if gap["reason"] != "WAF blocks payloads" {
		t.Fatalf("gap must carry the blocker reason: %v", gap)
	}

	// Blocked without a reason must be refused on the HTTP path too.
	code, out = request(http.MethodPost, fmt.Sprintf("/api/tasks/%d/coverage/record", taskID),
		`{"asset":"x","class":"y","state":"blocked"}`)
	if code != http.StatusForbidden {
		t.Fatalf("blocked without reason must be refused: code=%d out=%v", code, out)
	}
}
func TestFindingReviewHTTPSelfValidateViolation(t *testing.T) {
	s, m, request := p4aHarness(t)
	_ = s
	pg := m.pg
	task, err := m.CreateTaskWithOptions("http self validate", "goal", db.TaskCreateOptions{Role: "validator"})
	if err != nil {
		t.Fatal(err)
	}
	taskID := delegateTaskID(task.ID)
	id := reviewFinding(t, pg, taskID, "VirusAI", db.LifecycleCritiqued)

	code, out := request(http.MethodPost, fmt.Sprintf("/api/findings/%d/validate", id),
		`{"gates":[{"name":"replay","result":"pass"},{"name":"impact","result":"pass"}],"poc_artifact":"poc/1","replay_artifact":"clean/1","verdict":"reproduced"}`)
	if code != http.StatusForbidden {
		t.Fatalf("finder own HTTP validate must be refused: code=%d out=%v", code, out)
	}
	reason, _ := out["error"].(string)
	if !strings.Contains(reason, "self-validation") {
		t.Fatalf("refusal must name self-validation: %v", out)
	}
	v, _ := pg.GetFindingView(context.Background(), id)
	if v.LifecycleState != db.LifecycleCritiqued {
		t.Fatalf("state changed on refused HTTP validate: %q", v.LifecycleState)
	}
	events, _ := pg.ListFindingEvents(context.Background(), id)
	var violations int
	for _, e := range events {
		if e.EventType == "violation" {
			violations++
		}
	}
	if violations != 1 {
		t.Fatalf("HTTP self-validate must emit one violation event, got %d", violations)
	}
}

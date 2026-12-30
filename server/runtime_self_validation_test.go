package server

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"testing"

	actool "github.com/Autumn-27/norma/tool"
	"github.com/abdelrhmansilem/virusai/agent"
	"github.com/abdelrhmansilem/virusai/db"
	"github.com/abdelrhmansilem/virusai/intercept"
)

// TestRuntimeSelfValidationFromRunIdentity drives the production identity chain
// in ONE context: the per-intent label engine.go puts on the run is what
// report_finding records as found_by AND what the critique tool reads as actor.
// A string-injection unit test cannot catch a mismatch between the two schemes.
func TestRuntimeSelfValidationFromRunIdentity(t *testing.T) {
	s, pg := delegateTestServer(t)
	task, err := s.m.CreateTaskWithOptions("runtime selfval", "goal", db.TaskCreateOptions{Role: "validator"})
	if err != nil {
		t.Fatal(err)
	}
	taskID := delegateTaskID(task.ID)
	tid := strconv.FormatInt(taskID, 10)

	// Exactly the label engine.go builds: "<pool> · #<intent>".
	const label = "work#1 · #42"
	ctx := intercept.WithTaskContext(context.Background(), tid, label, nil)

	taskObj, ok := s.m.Task(tid)
	if !ok {
		t.Fatal("task missing from manager")
	}
	// The ToolSet's pool worker is deliberately different from the run label;
	// only the context label may become found_by.
	ts := agent.NewToolSet(taskObj.Store, "work#1")
	ts.SetTaskID(taskID)
	var reportTool actool.CoreTool
	for _, tool := range ts.WorkerTools() {
		if tool.Name() == "report_finding" {
			reportTool = tool
			break
		}
	}
	if reportTool == nil {
		t.Fatal("report_finding tool not found in worker tools")
	}

	payload, merr := json.Marshal(strictReport(map[string]any{"description": "runtime self-validation fixture", "evidence": "poc"}))
	if merr != nil {
		t.Fatal(merr)
	}
	res, err := reportTool.Call(ctx, payload, nil)
	if err != nil || res.IsError {
		t.Fatalf("report_finding: err=%v out=%s", err, res.Flatten())
	}
	parts := strings.SplitN(res.Flatten(), "\n", 2)
	if len(parts) != 2 {
		t.Fatalf("unexpected report_finding result: %s", res.Flatten())
	}
	var recorded db.RecordedFinding
	if err := json.Unmarshal([]byte(parts[1]), &recorded); err != nil {
		t.Fatal(err)
	}
	findingID := recorded.FindingID
	if findingID <= 0 {
		t.Fatalf("no finding id in result: %s", res.Flatten())
	}

	var foundBy string
	if err := pg.QueryRow(`SELECT COALESCE(found_by,'') FROM findings WHERE id=$1`, findingID).Scan(&foundBy); err != nil {
		t.Fatal(err)
	}
	if foundBy != label {
		t.Fatalf("found_by=%q, want the run label %q (not the pool name)", foundBy, label)
	}

	// Drive to candidate with the same context.
	att, err := s.toolAttachEvidence().Call(ctx, json.RawMessage(fmt.Sprintf(
		`{"finding_id":%d,"kind":"path","ref":"poc/1"}`, findingID)), nil)
	if err != nil || att.IsError {
		t.Fatalf("attach_evidence: err=%v out=%s", err, att.Flatten())
	}
	if ok, reason, err := pg.Transition(context.Background(), findingID, "tool", "recon", db.LifecycleCandidate, "setup", "[]"); err != nil || !ok {
		t.Fatalf("drive candidate: ok=%v reason=%q err=%v", ok, reason, err)
	}

	// Same context, same actor: the gate must fire.
	crit, err := s.toolCritiqueFinding().Call(ctx, json.RawMessage(fmt.Sprintf(
		`{"finding_id":%d,"kill_conditions":[{"condition":"x"}],"verdict":"survives"}`, findingID)), nil)
	if err != nil || !crit.IsError || !strings.Contains(crit.Flatten(), "self-validation") {
		t.Fatalf("runtime self-critique must be refused: err=%v out=%s", err, crit.Flatten())
	}
	v, _ := pg.GetFindingView(context.Background(), findingID)
	if v.LifecycleState != db.LifecycleCandidate {
		t.Fatalf("state changed on refused self-review: %q", v.LifecycleState)
	}
	events, _ := pg.ListFindingEvents(context.Background(), findingID)
	var violations int
	for _, e := range events {
		if e.EventType == "violation" {
			violations++
		}
	}
	if violations != 1 {
		t.Fatalf("want exactly one violation event, got %d", violations)
	}
	reviews, _ := pg.ListFindingReviews(context.Background(), findingID)
	if len(reviews) != 0 {
		t.Fatalf("self-review planted a review row: %d", len(reviews))
	}
}

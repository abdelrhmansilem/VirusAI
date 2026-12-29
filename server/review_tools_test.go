package server

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/abdelrhmansilem/virusai/db"
)

func reviewFinding(t *testing.T, pg *db.DB, taskID int64, foundBy, stopAt string) int64 {
	t.Helper()
	ctx := context.Background()
	marker := fmt.Sprintf("__srv_review_%d__", time.Now().UnixNano())
	id, err := pg.AddFinding(taskID, 0, marker, "", db.SeverityHigh, "review test", "poc", foundBy, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = pg.Exec(`DELETE FROM findings WHERE id=$1`, id) })
	if err := pg.AttachFindingEvidence(ctx, id, "tool", "", "path", "poc/1", ""); err != nil {
		t.Fatal(err)
	}
	if stopAt == db.LifecycleDraft {
		return id
	}
	if ok, reason, err := pg.Transition(ctx, id, "tool", "recon", db.LifecycleCandidate, "evidence", "[]"); err != nil || !ok {
		t.Fatalf("drive candidate: ok=%v reason=%q err=%v", ok, reason, err)
	}
	if stopAt == db.LifecycleCandidate {
		return id
	}
	if _, err := pg.Exec(`INSERT INTO finding_reviews(finding_id,stage,verdict,reviewer,role,kill_conditions,gates,evidence)
VALUES ($1,'critique','survives','critic-1','validator','[{"condition":"clean repro fails"}]','[]','[]')`, id); err != nil {
		t.Fatal(err)
	}
	if ok, reason, err := pg.Transition(ctx, id, "critic-1", "validator", db.LifecycleCritiqued, "critique", "[]"); err != nil || !ok {
		t.Fatalf("drive critiqued: ok=%v reason=%q err=%v", ok, reason, err)
	}
	return id
}
func TestReviewToolCritiqueValidateFlow(t *testing.T) {
	s, pg := delegateTestServer(t)
	task, err := s.m.CreateTaskWithOptions("review flow", "goal", db.TaskCreateOptions{Role: "validator"})
	if err != nil {
		t.Fatal(err)
	}
	taskID := delegateTaskID(task.ID)
	id := reviewFinding(t, pg, taskID, "finder", db.LifecycleCandidate)
	ctx := delegateCtx(taskID, "critic-actor")

	res, err := s.toolCritiqueFinding().Call(ctx, json.RawMessage(fmt.Sprintf(
		`{"finding_id":%d,"kill_conditions":[{"condition":"clean repro fails"}],"verdict":"survives","notes":"ok"}`, id)), nil)
	if err != nil || res.IsError {
		t.Fatalf("critique tool: err=%v isError=%v out=%s", err, res.IsError, res.Flatten())
	}
	v, _ := pg.GetFindingView(context.Background(), id)
	if v.LifecycleState != db.LifecycleCritiqued {
		t.Fatalf("state after critique = %q", v.LifecycleState)
	}

	res2, err := s.toolValidateFinding().Call(ctx, json.RawMessage(fmt.Sprintf(
		`{"finding_id":%d,"gates":[{"name":"replay","result":"pass"},{"name":"impact","result":"pass"}],"poc_artifact": "poc/1", "replay_artifact":"clean/1","verdict":"reproduced"}`, id)), nil)
	if err != nil || res2.IsError {
		t.Fatalf("validate tool: err=%v isError=%v out=%s", err, res2.IsError, res2.Flatten())
	}
	v, _ = pg.GetFindingView(context.Background(), id)
	if v.LifecycleState != db.LifecycleValidated || !v.HasValidationProof {
		t.Fatalf("state after validation = %+v", v)
	}
	// Role came from the task row, never from an argument: no role arg was sent.
	if !strings.Contains(res2.Flatten(), "validator") {
		t.Fatalf("result must report the DB role, got %s", res2.Flatten())
	}
}
func TestReviewToolRejectsBadInput(t *testing.T) {
	s, pg := delegateTestServer(t)
	task, err := s.m.CreateTaskWithOptions("review gates", "goal", db.TaskCreateOptions{Role: "validator"})
	if err != nil {
		t.Fatal(err)
	}
	taskID := delegateTaskID(task.ID)
	id := reviewFinding(t, pg, taskID, "finder", db.LifecycleCandidate)
	ctx := delegateCtx(taskID, "critic-actor")

	// No kill condition (FR-005).
	res, _ := s.toolCritiqueFinding().Call(ctx, json.RawMessage(fmt.Sprintf(
		`{"finding_id":%d,"kill_conditions":[],"verdict":"survives"}`, id)), nil)
	if !res.IsError || !strings.Contains(res.Flatten(), "kill condition") {
		t.Fatalf("empty kill conditions must be refused: %s", res.Flatten())
	}
	// Bad verdict (FR-005).
	res, _ = s.toolCritiqueFinding().Call(ctx, json.RawMessage(fmt.Sprintf(
		`{"finding_id":%d,"kill_conditions":[{"condition":"x"}],"verdict":"maybe"}`, id)), nil)
	if !res.IsError || !strings.Contains(res.Flatten(), "survives or broken") {
		t.Fatalf("bad verdict must be refused: %s", res.Flatten())
	}

	reviewFinding(t, pg, taskID, "finder", db.LifecycleCandidate)
	id2, _ := pg.AddFinding(taskID, 0, "__srv_review_val_"+fmt.Sprint(time.Now().UnixNano()), "", db.SeverityHigh, "v", "p", "finder", nil)
	defer pg.Exec(`DELETE FROM findings WHERE id=$1`, id2)
	if err := pg.AttachFindingEvidence(context.Background(), id2, "tool", "", "path", "poc/2", ""); err != nil {
		t.Fatal(err)
	}
	if ok, reason, err := pg.Transition(context.Background(), id2, "tool", "recon", db.LifecycleCandidate, "e", "[]"); err != nil || !ok {
		t.Fatalf("candidate setup failed: ok=%v reason=%q err=%v", ok, reason, err)
	}
	// Both artifacts are required (FR-011), and each refusal names the one that
	// is missing so a validator knows what to add.
	res, _ = s.toolValidateFinding().Call(ctx, json.RawMessage(fmt.Sprintf(
		`{"finding_id":%d,"gates":[{"name":"replay","result":"pass"},{"name":"impact","result":"pass"}],"replay_artifact":"clean/2","verdict":"reproduced"}`, id2)), nil)
	if !res.IsError || !strings.Contains(res.Flatten(), "poc_artifact") {
		t.Fatalf("missing PoC artifact must be refused: %s", res.Flatten())
	}
	res, _ = s.toolValidateFinding().Call(ctx, json.RawMessage(fmt.Sprintf(
		`{"finding_id":%d,"gates":[{"name":"replay","result":"pass"},{"name":"impact","result":"pass"}],"poc_artifact":"poc/2","verdict":"reproduced"}`, id2)), nil)
	if !res.IsError || !strings.Contains(res.Flatten(), "replay_artifact") {
		t.Fatalf("missing replay artifact must be refused: %s", res.Flatten())
	}
}
func TestReviewToolSelfValidationWritesViolation(t *testing.T) {
	s, pg := delegateTestServer(t)
	task, err := s.m.CreateTaskWithOptions("selfval", "goal", db.TaskCreateOptions{Role: "validator"})
	if err != nil {
		t.Fatal(err)
	}
	taskID := delegateTaskID(task.ID)
	id := reviewFinding(t, pg, taskID, "finder", db.LifecycleCandidate)
	// The actor label equals found_by; the role from the task row is validator.
	ctx := delegateCtx(taskID, "finder")
	res, err := s.toolCritiqueFinding().Call(ctx, json.RawMessage(fmt.Sprintf(
		`{"finding_id":%d,"kill_conditions":[{"condition":"x"}],"verdict":"survives"}`, id)), nil)
	if err != nil || !res.IsError || !strings.Contains(res.Flatten(), "self-validation") {
		t.Fatalf("self critique must be refused: err=%v out=%s", err, res.Flatten())
	}
	v, _ := pg.GetFindingView(context.Background(), id)
	if v.LifecycleState != db.LifecycleCandidate {
		t.Fatalf("state changed: %q", v.LifecycleState)
	}
	events, _ := pg.ListFindingEvents(context.Background(), id)
	var violations int
	for _, e := range events {
		if e.EventType == "violation" {
			violations++
		}
	}
	if violations != 1 {
		t.Fatalf("want one violation event, got %d", violations)
	}
	reviews, _ := pg.ListFindingReviews(context.Background(), id)
	if len(reviews) != 0 {
		t.Fatalf("self-review planted a review row: %d", len(reviews))
	}
}
func TestReviewToolRecordCoverageGates(t *testing.T) {
	s, pg := delegateTestServer(t)
	finderTask, err := s.m.CreateTaskWithOptions("coverage finder", "goal", db.TaskCreateOptions{Role: "recon"})
	if err != nil {
		t.Fatal(err)
	}
	finderID := delegateTaskID(finderTask.ID)
	ctx := delegateCtx(finderID, "recon-actor")
	res, _ := s.toolRecordCoverage().Call(ctx, json.RawMessage(
		`{"asset":"api.example.com","class":"sqli","state":"tested"}`), nil)
	if res.IsError {
		t.Fatalf("finder must be able to record coverage: %s", res.Flatten())
	}
	res, _ = s.toolRecordCoverage().Call(ctx, json.RawMessage(
		`{"asset":"api.example.com","class":"ssrf","state":"blocked"}`), nil)
	if !res.IsError || !strings.Contains(res.Flatten(), "reason") {
		t.Fatalf("blocked without reason must be refused: %s", res.Flatten())
	}

	// A report-only role must not record coverage.
	repTask, err := s.m.CreateTaskWithOptions("coverage reporter", "goal", db.TaskCreateOptions{Role: "reporter"})
	if err != nil {
		t.Fatal(err)
	}
	repCtx := delegateCtx(delegateTaskID(repTask.ID), "reporter-actor")
	res, _ = s.toolRecordCoverage().Call(repCtx, json.RawMessage(
		`{"asset":"x","class":"y","state":"tested"}`), nil)
	if !res.IsError || !strings.Contains(res.Flatten(), "find or validate") {
		t.Fatalf("report-only role must be refused: %s", res.Flatten())
	}
	rows, _ := pg.ListCoverage(finderID)
	if len(rows) != 1 || rows[0].State != db.CoverageTested {
		t.Fatalf("unexpected coverage rows: %+v", rows)
	}
}
func TestRecordCoverageManifestGate(t *testing.T) {
	s := manifestTestServer(t)
	ctx := context.Background()
	for _, role := range []string{"recon", "webapp", "api", "critic", "validator", "qa"} {
		if !s.RoleAllowsTool(ctx, role, "record_coverage") {
			t.Errorf("role %s (find or validate) must be granted record_coverage", role)
		}
	}
	for _, role := range []string{"reporter", "manager"} {
		if s.RoleAllowsTool(ctx, role, "record_coverage") {
			t.Errorf("role %s (report only) must NOT be granted record_coverage", role)
		}
	}
}

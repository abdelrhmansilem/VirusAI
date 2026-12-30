package server

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/abdelrhmansilem/virusai/db"
	"github.com/abdelrhmansilem/virusai/intercept"
)

// 024 T036: the reporting role runs after the operator approves the finding.
//
// A validated finding is proven, not accepted. A report written before the human
// decision is a document nobody asked for, and the reporter is exactly the role
// that must not be able to produce one on its own authority.

// reporterReport attempts an update_finding_report as a reporter-role run.
func reporterReport(t *testing.T, s *Server, taskID, nodeID int64, reviewID int64) (string, bool) {
	t.Helper()
	ctx := intercept.WithTaskContext(context.Background(), fmt.Sprint(taskID), "reporter-agent", nil)
	result, err := s.toolUpdateFindingReport().Call(ctx, json.RawMessage(fmt.Sprintf(
		`{"finding_id":%d,"report":"## Report\n\nProven.\n\nValidated by %s"}`, nodeID, db.ReviewRef(reviewID))), nil)
	if err != nil {
		t.Fatalf("call: %v", err)
	}
	text := fmt.Sprint(result)
	return text, result.IsError
}

// A validated finding is not approved: the reporter is refused, by name.
func TestReporterCannotReportBeforeApproval(t *testing.T) {
	s, m, _ := p4aHarness(t)
	pg := m.pg
	task, err := m.CreateTaskWithOptions("t036 report", "goal", db.TaskCreateOptions{Role: "reporter"})
	if err != nil {
		t.Fatal(err)
	}
	taskID := delegateTaskID(task.ID)
	id := reviewFinding(t, pg, taskID, "finder", db.LifecycleDraft)
	validationID := driveFindingToValidated(t, s, id)
	nodeID := nodeIDOf(t, pg, id)

	text, isErr := reporterReport(t, s, taskID, nodeID, validationID)
	if !isErr {
		t.Fatalf("a reporter wrote a report before approval: %s", text)
	}
	for _, want := range []string{"after the operator approves", "no tier"} {
		if !strings.Contains(text, want) {
			t.Fatalf("the refusal does not say %q: %s", want, text)
		}
	}
	// Nothing was written.
	f, err := pg.GetFinding(id)
	if err != nil {
		t.Fatal(err)
	}
	if f.Report != "" {
		t.Fatalf("a refused report was saved: %q", f.Report)
	}
}

// After the operator approves, the same call goes through.
func TestReporterReportsAfterApproval(t *testing.T) {
	s, m, _ := p4aHarness(t)
	pg := m.pg
	task, err := m.CreateTaskWithOptions("t036 approved", "goal", db.TaskCreateOptions{Role: "reporter"})
	if err != nil {
		t.Fatal(err)
	}
	taskID := delegateTaskID(task.ID)
	id := reviewFinding(t, pg, taskID, "finder", db.LifecycleDraft)
	validationID := driveFindingToValidated(t, s, id)
	nodeID := nodeIDOf(t, pg, id)
	// The ladder walks to manual_review, then the operator approves.
	ctx := context.Background()
	if ok, reason, err := pg.SetTier(ctx, id, "finder", "recon", db.TierSpecialistValidated, "mine", "[]", true); err != nil || !ok {
		t.Fatalf("specialist_validated: %s %v", reason, err)
	}
	if ok, reason, err := pg.SetTier(ctx, id, "validator-b", "validator", db.TierManualReview, "ready for the decision", "[]", false); err != nil || !ok {
		t.Fatalf("manual_review: %s %v", reason, err)
	}
	if ok, reason, err := pg.DecideTier(ctx, id, "operator", "qa", "subject=owner; session=s1", db.TierApproved, "reviewed by hand", "[]"); err != nil || !ok {
		t.Fatalf("approve: %s %v", reason, err)
	}

	text, isErr := reporterReport(t, s, taskID, nodeID, validationID)
	if isErr {
		t.Fatalf("a reporter was refused after approval: %s", text)
	}
	f, err := pg.GetFinding(id)
	if err != nil {
		t.Fatal(err)
	}
	if f.Report == "" {
		t.Fatal("the approved report was not saved")
	}
}

// A finder or validator keeps the same tool for its own notes: the rule is about
// the reporting role, not about the tool.
func TestNonReportingRolesStillWriteReports(t *testing.T) {
	s, m, _ := p4aHarness(t)
	pg := m.pg
	task, err := m.CreateTaskWithOptions("t036 validator", "goal", db.TaskCreateOptions{Role: "validator"})
	if err != nil {
		t.Fatal(err)
	}
	taskID := delegateTaskID(task.ID)
	id := reviewFinding(t, pg, taskID, "finder", db.LifecycleDraft)
	validationID := driveFindingToValidated(t, s, id)
	nodeID := nodeIDOf(t, pg, id)
	ctx := intercept.WithTaskContext(context.Background(), fmt.Sprint(taskID), "validator-agent", nil)
	result, err := s.toolUpdateFindingReport().Call(ctx, json.RawMessage(fmt.Sprintf(
		`{"finding_id":%d,"report":"## Report\n\nValidated by %s"}`, nodeID, db.ReviewRef(validationID))), nil)
	if err != nil || result.IsError {
		t.Fatalf("a validator was refused its own report: %v %v", result, err)
	}
}

// nodeIDOf is the exploration node id update_finding_report takes. A finding
// seeded without a node gets one here, because the tool resolves findings through
// their node.
func nodeIDOf(t *testing.T, pg *db.DB, findingID int64) int64 {
	t.Helper()
	f, err := pg.GetFinding(findingID)
	if err != nil || f == nil {
		t.Fatalf("finding %d: %v", findingID, err)
	}
	if f.NodeID != nil {
		return *f.NodeID
	}
	if f.TaskID == nil {
		t.Fatalf("finding %d has neither a node nor a task", findingID)
	}
	var nodeID int64
	if err := pg.QueryRow(`INSERT INTO exploration_nodes(exploration_id, kind, payload, state)
		SELECT exploration_id, 'finding', '{}'::jsonb, 'confirmed' FROM tasks WHERE id=$1 RETURNING id`, *f.TaskID).Scan(&nodeID); err != nil {
		t.Fatalf("create node for finding %d: %v", findingID, err)
	}
	if _, err := pg.Exec(`UPDATE findings SET node_id=$1 WHERE id=$2`, nodeID, findingID); err != nil {
		t.Fatal(err)
	}
	return nodeID
}

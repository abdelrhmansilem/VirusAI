package server

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/abdelrhmansilem/virusai/db"
)

// reportGuardFixture uses trafficEvidenceServer because update_finding_report is
// keyed by node_id and findings.node_id has an FK to exploration_nodes. It
// returns a finding driven to stopAt (candidate or validated), its node id, the
// validation review id (0 when not validated) and its task id (role reporter).
func reportGuardFixture(t *testing.T, stopAt string) (*Server, int64, int64, int64, int64) {
	t.Helper()
	s, f, _ := trafficEvidenceServer(t)
	pg := s.m.pg
	ctx := context.Background()
	var taskID int64
	if err := pg.QueryRow(`SELECT COALESCE(task_id,0) FROM findings WHERE id=$1`, f.FindingID).Scan(&taskID); err != nil {
		t.Fatal(err)
	}
	if taskID == 0 {
		t.Fatal("fixture finding has no task")
	}
	if _, err := pg.Exec(`UPDATE tasks SET role='reporter' WHERE id=$1`, taskID); err != nil {
		t.Fatal(err)
	}
	id, nodeID := f.FindingID, f.NodeID
	if err := pg.AttachFindingEvidence(ctx, id, "tool", "", "path", "poc/1", ""); err != nil {
		t.Fatal(err)
	}
	if ok, reason, err := pg.Transition(ctx, id, "tool", "recon", db.LifecycleCandidate, "setup", "[]"); err != nil || !ok {
		t.Fatalf("drive candidate: ok=%v reason=%q err=%v", ok, reason, err)
	}
	if stopAt == db.LifecycleCandidate {
		return s, id, nodeID, 0, taskID
	}
	if _, err := pg.Exec(`INSERT INTO finding_reviews(finding_id,stage,verdict,reviewer,role,kill_conditions,gates,evidence)
VALUES ($1,'critique','survives','critic-1','validator','[{"condition":"x"}]','[]','[]')`, id); err != nil {
		t.Fatal(err)
	}
	if ok, reason, err := pg.Transition(ctx, id, "critic-1", "validator", db.LifecycleCritiqued, "setup", "[]"); err != nil || !ok {
		t.Fatalf("drive critiqued: ok=%v reason=%q err=%v", ok, reason, err)
	}
	var validationID int64
	if err := pg.QueryRow(`INSERT INTO finding_reviews(finding_id,stage,verdict,reviewer,role,kill_conditions,gates,evidence)
VALUES ($1,'validation','reproduced','validator-1','validator','[]','[{"name":"replay","result":"pass"},{"name":"impact","result":"pass"}]','[{"kind":"poc","ref":"poc/1"},{"kind":"replay","ref":"clean/1"}]') RETURNING id`, id).Scan(&validationID); err != nil {
		t.Fatal(err)
	}
	if ok, reason, err := pg.Transition(ctx, id, "validator-1", "validator", db.LifecycleValidated, "setup", "[]"); err != nil || !ok {
		t.Fatalf("drive validated: ok=%v reason=%q err=%v", ok, reason, err)
	}
	// 024 T035: reporting also requires a positive tier that the latest validation
	// review agrees with. A validated finding on the real path carries one - the
	// validation review is what sets it - so the fixture carries it too, and these
	// tests stay about the report guard.
	if _, err := pg.Exec(`UPDATE finding_reviews SET tier=$1 WHERE id=$2`, db.TierPocVerified, validationID); err != nil {
		t.Fatal(err)
	}
	if _, err := pg.Exec(`UPDATE findings SET validation_tier=$1 WHERE id=$2`, db.TierPocVerified, id); err != nil {
		t.Fatal(err)
	}
	return s, id, nodeID, validationID, taskID
}
func TestReportGuardRequiresValidatedAndCitation(t *testing.T) {
	s, id, nodeID, validationID, taskID := reportGuardFixture(t, db.LifecycleValidated)
	pg := s.m.pg
	ctx := delegateCtx(taskID, "reporter-actor")

	res, err := s.toolUpdateFindingReport().Call(ctx, json.RawMessage(fmt.Sprintf(
		`{"finding_id":%d,"report":"# Report with no review citation"}`, nodeID)), nil)
	if err != nil || !res.IsError || !strings.Contains(res.Flatten(), "validation review marker") {
		t.Fatalf("report without citation must be refused: err=%v out=%s", err, res.Flatten())
	}
	var report string
	_ = pg.QueryRow(`SELECT COALESCE(report,'') FROM findings WHERE id=$1`, id).Scan(&report)
	if report != "" {
		t.Fatalf("refused report must not be saved: %q", report)
	}

	// A bare decimal id must not satisfy the citation guard.
	res, err = s.toolUpdateFindingReport().Call(ctx, json.RawMessage(fmt.Sprintf(
		`{"finding_id":%d,"report":"# Report\nCVE-2021-%d"}`, nodeID, validationID)), nil)
	if err != nil || !res.IsError || !strings.Contains(res.Flatten(), "validation review marker") {
		t.Fatalf("bare-digit report must be refused: err=%v out=%s", err, res.Flatten())
	}

	// 024 T036: a reporting-only role may only write after the operator approves,
	// and this finding is validated rather than approved. This test is about the
	// citation rule, so the cited report is written by a validating role, which
	// keeps the same tool for its own notes.
	if _, err := pg.Exec(`UPDATE tasks SET role='qa' WHERE id=$1`, taskID); err != nil {
		t.Fatal(err)
	}
	res, err = s.toolUpdateFindingReport().Call(ctx, json.RawMessage(fmt.Sprintf(
		`{"finding_id":%d,"report":"# Report\nValidated by %s"}`, nodeID, db.ReviewRef(validationID))), nil)
	if err != nil || res.IsError {
		t.Fatalf("cited report: err=%v isError=%v out=%s", err, res.IsError, res.Flatten())
	}
	v, _ := pg.GetFindingView(context.Background(), id)
	if v.LifecycleState != db.LifecycleReported || !v.HasReportRef {
		t.Fatalf("state after cited report = %+v", v)
	}
}
func TestReportGuardRefusesNonValidatedFinding(t *testing.T) {
	s, id, nodeID, _, taskID := reportGuardFixture(t, db.LifecycleCandidate)
	pg := s.m.pg
	ctx := delegateCtx(taskID, "reporter-actor")
	res, err := s.toolUpdateFindingReport().Call(ctx, json.RawMessage(fmt.Sprintf(
		`{"finding_id":%d,"report":"Validated by %s"}`, nodeID, db.ReviewRef(1))), nil)
	if err != nil || !res.IsError || !strings.Contains(res.Flatten(), "must be validated") {
		t.Fatalf("non-validated report must be refused: err=%v out=%s", err, res.Flatten())
	}
	var report string
	_ = pg.QueryRow(`SELECT COALESCE(report,'') FROM findings WHERE id=$1`, id).Scan(&report)
	if report != "" {
		t.Fatalf("refused report must not be saved: %q", report)
	}
}

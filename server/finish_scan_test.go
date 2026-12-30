package server

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	"github.com/abdelrhmansilem/virusai/db"
)

// 019e T017: finish refuses on an unaccepted follow-up, accepts one with a
// reason, and refuses on a run that never had a threat model. Plus T022's
// TestNoDuplicateCoverage: two writes to one cell leave one row.
func TestFinishBlockedByFollowUp(t *testing.T) {
	s, m, _ := p4aHarness(t)
	task, err := m.CreateTaskWithOptions("019e finish", "goal", db.TaskCreateOptions{Role: "manager"})
	if err != nil {
		t.Fatal(err)
	}
	taskID, err := strconv.ParseInt(task.ID, 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	ctx := delegateCtx(taskID, "root-actor")
	assets := s.m.pg.Assets()

	// Two writes to the same cell: one row, updated in place (FR-015).
	if err := assets.RecordCoverage(taskID, db.CoverageEntry{Surface: "api.example.com", RiskArea: "sqli", Outcome: db.OutcomeReported, Evidence: "first", Worker: "recon"}); err != nil {
		t.Fatal(err)
	}
	if err := assets.RecordCoverage(taskID, db.CoverageEntry{Surface: "api.example.com", RiskArea: "sqli", Outcome: db.OutcomeNeedsFollowUp, Evidence: "second", Worker: "recon"}); err != nil {
		t.Fatal(err)
	}
	ledger, err := assets.CoverageLedger(taskID)
	if err != nil {
		t.Fatal(err)
	}
	cells := 0
	for _, e := range ledger.Entries {
		if e.Surface == "api.example.com" && e.RiskArea == "sqli" {
			cells++
			if e.Outcome != db.OutcomeNeedsFollowUp {
				t.Fatalf("cell not updated in place: %+v", e)
			}
		}
	}
	if cells != 1 {
		t.Fatalf("coverage rows for one cell = %d, want 1", cells)
	}

	// Finish is refused: a follow-up is open and there is no threat model.
	res, err := s.toolFinishScan().Call(ctx, json.RawMessage(`{}`), nil)
	if err != nil {
		t.Fatal(err)
	}
	out := res.Flatten()
	if !strings.Contains(out, "finish_scan refused") {
		t.Fatalf("finish allowed with blockers: %q", out)
	}
	if !strings.Contains(out, "api.example.com / sqli is needs_follow_up") {
		t.Fatalf("refusal does not name the follow-up: %q", out)
	}
	if !strings.Contains(out, "no threat model") {
		t.Fatalf("refusal does not name the missing model: %q", out)
	}

	// An acceptance with no reason is refused.
	res, err = s.toolFinishScan().Call(ctx, json.RawMessage(`{"accept_follow_ups":[{"surface":"api.example.com","risk_area":"sqli","reason":"  "}]}`), nil)
	if err != nil || !strings.Contains(res.Flatten(), "needs a reason") {
		t.Fatalf("acceptance without a reason: err=%v %q", err, res.Flatten())
	}

	// Accept it with a reason, give the run a threat model, and finish.
	model, err := s.m.pg.SaveThreatModel(t.Context(), db.ThreatModel{TaskID: taskID, TargetKey: "api.example.com", Body: "# model\n\n## Scope\nx\n\n## Assets\nx\n\n## Trust boundaries\nx\n\n## Attack surfaces\nx\n\n## Out of scope\nx\n", Mode: "standard"})
	if err != nil {
		t.Fatal(err)
	}
	_ = model
	res, err = s.toolFinishScan().Call(ctx, json.RawMessage(`{"accept_follow_ups":[{"surface":"api.example.com","risk_area":"sqli","reason":"accepted for this release; tracked separately"}]}`), nil)
	if err != nil || res.IsError {
		t.Fatalf("finish with an acceptance: err=%v %q", err, res.Flatten())
	}
	if !strings.Contains(res.Flatten(), `"finished":true`) {
		t.Fatalf("finish did not report success: %q", res.Flatten())
	}

	// A non-manager cannot finish.
	reporter, err := m.CreateTaskWithOptions("019e finish reporter", "goal", db.TaskCreateOptions{Role: "reporter"})
	if err != nil {
		t.Fatal(err)
	}
	repID, err := strconv.ParseInt(reporter.ID, 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	res, err = s.toolFinishScan().Call(delegateCtx(repID, "reporter-actor"), json.RawMessage(`{}`), nil)
	if err != nil || !strings.Contains(res.Flatten(), "only the root finishes a run") {
		t.Fatalf("reporter finished a run: err=%v %q", err, res.Flatten())
	}
}

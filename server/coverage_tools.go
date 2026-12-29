package server

// 019e T016: reading and updating the run's coverage ledger.
//
// The ledger is the one 016 built (db/coverage_ledger.go): one row per (surface,
// risk_area) cell with an outcome, an append-only history behind it, and a gap
// list computed from what is missing. record_coverage creates a cell;
// update_coverage changes one that exists; list_coverage reads the whole ledger
// with its gaps, because "what is left" is the question a hunter actually asks.

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	actool "github.com/Autumn-27/norma/tool"
	"github.com/abdelrhmansilem/virusai/db"
)

// coverageActor resolves the run and the caller's role, the same way the other
// review tools do.
func (s *Server) coverageActor(ctx context.Context) (int64, string) {
	taskID, _, role := reviewActor(ctx, s.m.PG())
	return taskID, role
}

func (s *Server) toolListCoverage() actool.CoreTool {
	return wrTool("list_coverage",
		"Read this run's coverage ledger: every (surface, risk class) cell with its outcome, the gaps that still block a finish - needs_follow_up cells, mandatory classes with no entry, and cells missing their evidence or reason - and the completeness verdict. Use it to decide what is left rather than to confirm what is done.",
		objSchema(map[string]any{}, "task_id"),
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			taskID, _ := s.coverageActor(ctx)
			if taskID <= 0 {
				return actool.Errorf("list_coverage requires a task run"), nil
			}
			ledger, err := s.m.pg.Assets().CoverageLedger(taskID)
			if err != nil {
				return actool.Errorf(err.Error()), nil
			}
			return jsonResult(map[string]any{"task_id": taskID, "ledger": ledger})
		})
}

func (s *Server) toolUpdateCoverage() actool.CoreTool {
	return wrTool("update_coverage",
		"Update an existing coverage cell for this task: change its outcome, its evidence or its reason. The cell must already exist - record_coverage creates one - so an update never silently invents coverage. Outcomes: reported, no_issue_found, ruled_out, not_applicable, needs_follow_up; needs_follow_up blocks a finish until it is resolved or accepted.",
		objSchema(map[string]any{
			"surface":   strParam("the surface the cell is about, spelled as it was recorded"),
			"risk_area": strParam("the risk class of the cell, spelled as it was recorded"),
			"outcome":   strParam("reported, no_issue_found, ruled_out, not_applicable or needs_follow_up"),
			"evidence":  strParam("what shows it: a command, a traffic reference or a note"),
			"reason":    strParam("why, when the outcome is not_applicable or ruled_out"),
		}, "task_id", "surface", "risk_area", "outcome"),
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			var a struct {
				Surface  string `json:"surface"`
				RiskArea string `json:"risk_area"`
				Outcome  string `json:"outcome"`
				Evidence string `json:"evidence"`
				Reason   string `json:"reason"`
			}
			_ = json.Unmarshal(in, &a)
			taskID, role := s.coverageActor(ctx)
			if taskID <= 0 {
				return actool.Errorf("update_coverage requires a task run"), nil
			}
			if role == "" || (!roleHas(ctx, s.m.PG(), role, db.CapabilityFind) && !roleHas(ctx, s.m.PG(), role, db.CapabilityValidate)) {
				return actool.Errorf(fmt.Sprintf("update_coverage refused: role %q lacks find or validate capability", role)), nil
			}
			if strings.TrimSpace(a.Surface) == "" || strings.TrimSpace(a.RiskArea) == "" {
				return actool.Errorf("update_coverage refused: surface and risk_area are required"), nil
			}
			if !db.ValidCoverageOutcome(a.Outcome) {
				return actool.Errorf(fmt.Sprintf("update_coverage refused: unknown outcome %q (reported, no_issue_found, ruled_out, not_applicable, needs_follow_up)", a.Outcome)), nil
			}
			assets := s.m.pg.Assets()
			exists, err := assets.CoverageCellExists(taskID, a.Surface, a.RiskArea)
			if err != nil {
				return actool.Errorf(err.Error()), nil
			}
			if !exists {
				// Creating a cell is record_coverage's job. Refusing here keeps
				// "updated" meaning "this cell was already part of the plan".
				return actool.Errorf(fmt.Sprintf("update_coverage refused: no coverage cell for surface %q and risk_area %q in this run; record it first with record_coverage", a.Surface, a.RiskArea)), nil
			}
			if err := assets.RecordCoverage(taskID, db.CoverageEntry{
				Surface: a.Surface, RiskArea: a.RiskArea, Outcome: a.Outcome,
				Evidence: a.Evidence, Reason: a.Reason, Worker: role,
			}); err != nil {
				return actool.Errorf(err.Error()), nil
			}
			return jsonResult(map[string]any{"task_id": taskID, "surface": a.Surface, "risk_area": a.RiskArea,
				"outcome": a.Outcome, "updated": true})
		})
}

package server

// 019e T017 / 019c T009: the finish gate.
//
// A run finishes when the root says so and nothing is left hanging. Three things
// block it, and each is named in the refusal rather than summarised:
//
//   - a needs_follow_up coverage cell nobody has accepted (FR-016),
//   - a threat-model amendment nobody folded or accepted (019 T009),
//   - a run with no threat model at all, which means hunters were never briefed
//     (FR-005, SC-001).
//
// Acceptance is possible in the same call, with a reason, by a role that carries
// manage. That is deliberate: FR-016 says the operator or the root may accept a
// follow-up explicitly, and making them take a second tool call adds a step
// without adding a decision.

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	actool "github.com/Autumn-27/norma/tool"
	"github.com/abdelrhmansilem/virusai/agent"
	"github.com/abdelrhmansilem/virusai/db"
)

type followUpAcceptance struct {
	Surface  string `json:"surface"`
	RiskArea string `json:"risk_area"`
	Reason   string `json:"reason"`
}

func (s *Server) toolFinishScan() actool.CoreTool {
	return wrTool("finish_scan",
		"Finish this run, if nothing is left hanging. It refuses while a coverage cell is needs_follow_up without an acceptance, while a threat-model amendment is unfolded, or when the run has no threat model. Pass accept_follow_ups with a reason to accept a follow-up explicitly, as the operator or the root may.",
		objSchema(map[string]any{
			"accept_follow_ups": map[string]any{
				"type": "array",
				"items": objSchema(map[string]any{
					"surface":   strParam("the surface of the needs_follow_up cell"),
					"risk_area": strParam("the risk area of that cell"),
					"reason":    strParam("why shipping without it is acceptable"),
				}, "surface", "risk_area", "reason"),
				"description": "optional: accept these follow-ups explicitly, each with a reason",
			},
		}, "task_id"),
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			var a struct {
				AcceptFollowUps []followUpAcceptance `json:"accept_follow_ups"`
			}
			_ = json.Unmarshal(in, &a)

			taskID, _, role := reviewActor(ctx, s.m.PG())
			if taskID <= 0 {
				return actool.Errorf("finish_scan requires a task run"), nil
			}
			if role == "" || !roleHas(ctx, s.m.PG(), role, db.CapabilityManage) {
				return actool.Errorf(fmt.Sprintf("finish_scan refused: role %q lacks the %q capability; only the root finishes a run", role, db.CapabilityManage)), nil
			}

			assets := s.m.pg.Assets()
			for _, acc := range a.AcceptFollowUps {
				if strings.TrimSpace(acc.Surface) == "" || strings.TrimSpace(acc.RiskArea) == "" {
					return actool.Errorf("finish_scan refused: an acceptance needs a surface and a risk_area"), nil
				}
				if strings.TrimSpace(acc.Reason) == "" {
					return actool.Errorf(fmt.Sprintf("finish_scan refused: accepting %s / %s needs a reason", acc.Surface, acc.RiskArea)), nil
				}
				if err := assets.AcceptCoverageFollowUp(taskID, acc.Surface, acc.RiskArea, acc.Reason); err != nil {
					return actool.Errorf("finish_scan refused: " + err.Error()), nil
				}
			}

			// Every blocker is collected before the refusal, so the root sees the
			// whole list rather than one item per call.
			var blockers []string
			followUps, err := assets.UnacceptedFollowUps(taskID)
			if err != nil {
				return actool.Errorf(err.Error()), nil
			}
			for _, f := range followUps {
				blockers = append(blockers, fmt.Sprintf("coverage cell %s / %s is needs_follow_up and has no acceptance", f.Surface, f.RiskArea))
			}

			models, err := s.m.pg.ListThreatModels(ctx, taskID)
			if err != nil {
				return actool.Errorf(err.Error()), nil
			}
			if len(models) == 0 {
				blockers = append(blockers, "this run has no threat model; hunters were never briefed (FR-005)")
			}
			for _, m := range models {
				amendments, err := s.m.pg.ListAmendments(ctx, m.ID)
				if err != nil {
					return actool.Errorf(err.Error()), nil
				}
				if err := agent.FinishBlocker(m.TargetKey, amendments); err != nil {
					blockers = append(blockers, err.Error())
				}
			}

			if len(blockers) > 0 {
				return actool.Text(fmt.Sprintf("finish_scan refused with %d blocker(s):\n- %s", len(blockers), strings.Join(blockers, "\n- "))), nil
			}
			return jsonResult(map[string]any{
				"task_id": taskID, "finished": true, "threat_models": len(models),
				"accepted_follow_ups": len(a.AcceptFollowUps),
			})
		})
}

package server

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	actool "github.com/Autumn-27/norma/tool"
	"github.com/abdelrhmansilem/virusai/db"
	"github.com/abdelrhmansilem/virusai/intercept"
)

// Phase 016 review tools (US2/US3, FR-004..FR-006, FR-009). Identity is NEVER
// taken from a model argument: the actor is the run's agent label from the
// intercept task context, and the role is read from the task row in the DB.
// The HTTP path supplies the authenticated username as actor and reads the
// same task DB role, so FR-004 holds on both paths via one shared db writer.

// reviewActor resolves (taskID, actor, role) from the run context only.
func reviewActor(ctx context.Context, pg *db.DB) (taskID int64, actor, role string) {
	taskIDStr, agentName := intercept.TaskActorFromContext(ctx)
	taskID, _ = strconv.ParseInt(strings.TrimSpace(taskIDStr), 10, 64)
	if taskID <= 0 {
		if scope, ok := intercept.TargetScopeFromContext(ctx); ok {
			taskID, _ = strconv.ParseInt(strings.TrimSpace(scope.TaskID), 10, 64)
		}
	}
	actor = agentName
	if taskID > 0 {
		var r sql.NullString
		if err := pg.QueryRow(`SELECT COALESCE(role, '') FROM tasks WHERE id=$1 AND deleted_at IS NULL`, taskID).Scan(&r); err == nil && r.Valid {
			role = strings.TrimSpace(r.String)
		}
	}
	return taskID, actor, role
}

// roleForFindingTask reads the review role from the finding's own task row.
// Used by the HTTP path, where there is no run context.
func roleForFindingTask(ctx context.Context, pg *db.DB, findingID int64) (taskID int64, role string) {
	var r sql.NullString
	err := pg.QueryRowContext(ctx, `SELECT COALESCE(f.task_id, 0), COALESCE(t.role, '') FROM findings f LEFT JOIN tasks t ON t.id=f.task_id WHERE f.id=$1`, findingID).Scan(&taskID, &r)
	if err != nil {
		return 0, ""
	}
	if r.Valid {
		role = strings.TrimSpace(r.String)
	}
	return taskID, role
}

// roleHas reviews a role's capabilities from its DB row, the same source the
// tool manifest uses. The state machine applies the seed-catalog check again
// at transition time, so a DB edit cannot escalate past the shared gate.
func roleHas(ctx context.Context, pg *db.DB, role, cap string) bool {
	caps, _, err := manifestForRole(ctx, pg, role)
	return err == nil && hasCapability(caps, cap)
}

// doCritique is the shared critique core used by both the tool and HTTP paths.
func doCritique(ctx context.Context, pg *db.DB, findingID int64, actor, role string,
	killsRaw json.RawMessage, verdict, notes string, evidenceRaw json.RawMessage) (map[string]any, error) {
	var kills []json.RawMessage
	if len(killsRaw) == 0 || json.Unmarshal(killsRaw, &kills) != nil || len(kills) == 0 {
		return nil, fmt.Errorf("critique refused: at least one kill condition is required (FR-005)")
	}
	if verdict != "survives" && verdict != "broken" {
		return nil, fmt.Errorf("critique refused: verdict must be survives or broken (FR-005)")
	}
	if role == "" || !roleHas(ctx, pg, role, db.CapabilityValidate) {
		return nil, fmt.Errorf("critique refused: role %q lacks %q capability", role, db.CapabilityValidate)
	}
	killsJSON, _ := json.Marshal(kills)
	evidence := strings.TrimSpace(string(evidenceRaw))
	if evidence == "" || evidence == "null" {
		evidence = "[]"
	}
	reason := "critique verdict " + verdict
	if strings.TrimSpace(notes) != "" {
		reason += ": " + notes
	}
	ok, refusal, err := pg.WriteReviewAndTransition(ctx, &db.ReviewWrite{
		FindingID: findingID, Actor: actor, Role: role, Verdict: verdict,
		KillConditions: string(killsJSON), Evidence: evidence,
		Target: db.LifecycleCritiqued, Reason: reason,
	})
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("critique refused: %s", refusal)
	}
	return map[string]any{"finding_id": findingID, "stage": "critique", "verdict": verdict,
		"state": db.LifecycleCritiqued, "actor": actor, "role": role}, nil
}

type reviewGateArg struct {
	Name   string `json:"name"`
	Result string `json:"result"`
}

// doValidate is the shared validation core used by both the tool and HTTP paths.
// tier is the validation tier the review asserts; empty means the review only
// moves the lifecycle. A named tier goes through the one tier writer, in the
// same transaction as the review row, so the row and the tier event agree.
func doValidate(ctx context.Context, pg *db.DB, findingID int64, actor, role string,
	gatesRaw json.RawMessage, pocArtifact, replayArtifact, verdict, notes, tier string,
	canaryID int64, gatewayEvidence, controlArtifact string) (map[string]any, error) {
	// T034: a negative result is a result, and it carries its own evidence. A
	// positive claim needs the PoC and the replay; a negative one needs the reason
	// it ended that way, plus the artifact that outcome actually leaves.
	if db.IsNegativeTier(tier) {
		if strings.TrimSpace(notes) == "" {
			return nil, fmt.Errorf("validation refused: %s needs a reason in notes saying what was observed; a negative tier with no reason is an assertion, not a result", tier)
		}
		if tier == db.TierNotReproduced && strings.TrimSpace(replayArtifact) == "" {
			return nil, fmt.Errorf("validation refused: not_reproduced needs replay_artifact, the retest that failed to reproduce it")
		}
	} else {
		if strings.TrimSpace(pocArtifact) == "" {
			return nil, fmt.Errorf("validation refused: poc_artifact is required - the artifact that proves the finding is real (FR-011)")
		}
		if strings.TrimSpace(replayArtifact) == "" {
			return nil, fmt.Errorf("validation refused: replay_artifact is required - the artifact that proves it reproduces from a clean session (FR-011)")
		}
	}
	var gates []reviewGateArg
	// A negative result has no gates to report: nothing was proven, so there is no
	// replay or impact gate to name. A positive claim still has to carry them.
	if len(gatesRaw) > 0 && string(gatesRaw) != "null" {
		if err := json.Unmarshal(gatesRaw, &gates); err != nil {
			return nil, fmt.Errorf("validation refused: gates must be an array of {name,result} (FR-006)")
		}
	}
	names := map[string]bool{}
	for _, g := range gates {
		names[strings.ToLower(strings.TrimSpace(g.Name))] = true
	}
	if !db.IsNegativeTier(tier) {
		for _, required := range []string{"replay", "impact"} {
			if !names[required] {
				return nil, fmt.Errorf("validation refused: missing required gate %q (FR-006)", required)
			}
		}
	}
	if role == "" || !roleHas(ctx, pg, role, db.CapabilityValidate) {
		return nil, fmt.Errorf("validation refused: role %q lacks %q capability", role, db.CapabilityValidate)
	}
	if tier != "" && !db.ValidValidationTier(tier) {
		return nil, fmt.Errorf("validation refused: unknown tier %q", tier)
	}
	// FR-007: poc_verified is a canary claim, so the caller has to name the
	// canary and the gateway fetch that reached it. The store decides whether the
	// canary may stand behind this finding; this only checks the claim is made.
	if tier == db.TierPocVerified {
		if canaryID <= 0 {
			return nil, fmt.Errorf("validation refused: poc_verified needs canary_id, the owner-enrolled canary this proof reached (FR-007)")
		}
		if strings.TrimSpace(gatewayEvidence) == "" {
			return nil, fmt.Errorf("validation refused: poc_verified needs gateway_evidence, the independent gateway fetch that reached the canary (FR-007)")
		}
	}
	// T033: replay_stable needs the exact replay and the control baseline, and the
	// refusal names whichever is missing, because "replay_stable is refused" does
	// not tell a validator what to go and capture.
	if tier == db.TierReplayStable {
		if strings.TrimSpace(replayArtifact) == "" {
			return nil, fmt.Errorf("validation refused: replay_stable needs replay_artifact, the exact replay that reproduced the signature")
		}
		if strings.TrimSpace(controlArtifact) == "" {
			return nil, fmt.Errorf("validation refused: replay_stable needs control_artifact, the control baseline that shows what the same request does without the payload")
		}
		var hasControl bool
		for _, g := range gates {
			if strings.EqualFold(strings.TrimSpace(g.Name), "control") {
				hasControl = true
			}
		}
		if !hasControl {
			return nil, fmt.Errorf("validation refused: replay_stable needs a gate named %q recording what the control baseline showed", "control")
		}
	}
	gatesJSON, _ := json.Marshal(gates)
	// FR-011 wants both artifacts, and the state machine reads the kinds: one
	// entry per kind, so a replay alone can no longer stand in for a proof.
	// Always a JSON array, never null: the review row's evidence column is read as
	// an array downstream, and a negative result legitimately carries none.
	refs := make([]map[string]string, 0, 3)
	if strings.TrimSpace(pocArtifact) != "" {
		refs = append(refs, map[string]string{"kind": "poc", "ref": pocArtifact})
	}
	if strings.TrimSpace(replayArtifact) != "" {
		refs = append(refs, map[string]string{"kind": "replay", "ref": replayArtifact})
	}
	if strings.TrimSpace(gatewayEvidence) != "" {
		refs = append(refs, map[string]string{"kind": "gateway_fetch", "ref": gatewayEvidence})
	}
	if strings.TrimSpace(controlArtifact) != "" {
		refs = append(refs, map[string]string{"kind": "control", "ref": controlArtifact})
	}
	evidence, _ := json.Marshal(refs)
	reason := "validation verdict " + verdict
	if strings.TrimSpace(notes) != "" {
		reason += ": " + notes
	}
	target := db.LifecycleValidated
	if db.IsNegativeTier(tier) {
		// A negative result records what the check produced and leaves the lifecycle
		// alone: "validated" would claim a proof nobody produced, and "rejected"
		// would claim a judgement nobody made.
		target = ""
	}
	w := &db.ReviewWrite{
		FindingID: findingID, Actor: actor, Role: role, Verdict: verdict, Tier: tier, CanaryID: canaryID,
		Gates: string(gatesJSON), Evidence: string(evidence),
		Target: target, Reason: reason, ValidatedBy: actor,
	}
	ok, refusal, err := pg.WriteReviewAndTransition(ctx, w)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("validation refused: %s", refusal)
	}
	state := db.LifecycleValidated
	if target == "" {
		state = "" // the lifecycle did not move; the response says so by leaving it out
	}
	out := map[string]any{"finding_id": findingID, "stage": "validation", "verdict": verdict,
		"state": state, "tier": tier, "actor": actor, "role": role}
	if w.PocBlocked != "" {
		// The review stands; the tier claim does not. Saying so is the difference
		// between a capped finding and one that explains itself.
		out["tier"] = ""
		out["poc_blocked_reason"] = w.PocBlocked
	}
	return out, nil
}

// doAttachEvidence is the shared evidence-attach core. Any role that can see
// the finding may attach; no capability gate, but the finding must exist.
func doAttachEvidence(ctx context.Context, pg *db.DB, findingID int64, actor, role, kind, ref string) (map[string]any, error) {
	if strings.TrimSpace(kind) == "" || strings.TrimSpace(ref) == "" {
		return nil, fmt.Errorf("attach_evidence refused: kind and ref are required")
	}
	exists, err := pg.FindingExists(ctx, findingID)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, fmt.Errorf("attach_evidence refused: finding %d not found", findingID)
	}
	v, err := pg.GetFindingView(ctx, findingID)
	if err != nil {
		return nil, err
	}
	if err := pg.AttachFindingEvidence(ctx, findingID, actor, role, kind, ref, v.LifecycleState); err != nil {
		return nil, err
	}
	return map[string]any{"finding_id": findingID, "event_type": "evidence", "kind": kind,
		"ref": ref, "actor": actor, "role": role}, nil
}

// doRecordCoverage is the shared coverage core. Only find OR validate roles may
// record; a blocked cell requires a reason (plan.md section 7, FR-009).
func doRecordCoverage(ctx context.Context, pg *db.DB, taskID int64, role, asset, class, state, reason string) (map[string]any, error) {
	if taskID <= 0 {
		return nil, fmt.Errorf("record_coverage refused: no task in run context")
	}
	if role == "" || (!roleHas(ctx, pg, role, db.CapabilityFind) && !roleHas(ctx, pg, role, db.CapabilityValidate)) {
		return nil, fmt.Errorf("record_coverage refused: role %q lacks find or validate capability", role)
	}
	if strings.TrimSpace(asset) == "" || strings.TrimSpace(class) == "" {
		return nil, fmt.Errorf("record_coverage refused: asset and class are required")
	}
	if !db.ValidCoverageState(state) {
		return nil, fmt.Errorf("record_coverage refused: unknown state %q", state)
	}
	if state == db.CoverageBlocked && strings.TrimSpace(reason) == "" {
		return nil, fmt.Errorf("record_coverage refused: blocked requires a reason")
	}
	if err := pg.UpsertCoverage(taskID, asset, class, state, reason); err != nil {
		return nil, err
	}
	return map[string]any{"task_id": taskID, "asset": asset, "class": class, "state": state,
		"reason": reason, "role": role}, nil
}

// ---- tool wrappers ----------------------------------------------------------

func (s *Server) toolCritiqueFinding() actool.CoreTool {
	return wrTool("critique_finding",
		"Critique a candidate finding as a second agent. Requires a role with validate capability, at least one kill condition and a verdict of survives or broken. Actor and role come from the run context, never from arguments.",
		objSchema(map[string]any{
			"finding_id":      map[string]any{"type": "integer", "description": "id of the finding to critique"},
			"kill_conditions": map[string]any{"type": "array", "description": "at least one what-would-kill-it condition", "items": map[string]any{"type": "object"}},
			"verdict":         strParam("survives or broken"),
			"notes":           strParam("optional critique notes"),
			"evidence":        map[string]any{"type": "array", "items": map[string]any{"type": "object"}},
		}, "finding_id", "kill_conditions", "verdict"),
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			var a struct {
				FindingID      json.RawMessage `json:"finding_id"`
				KillConditions json.RawMessage `json:"kill_conditions"`
				Verdict        string          `json:"verdict"`
				Notes          string          `json:"notes"`
				Evidence       json.RawMessage `json:"evidence"`
			}
			_ = json.Unmarshal(in, &a)
			findingID := parseProfileID(a.FindingID)
			if findingID <= 0 {
				return actool.Errorf("critique refused: finding_id is required"), nil
			}
			_, actor, role := reviewActor(ctx, s.m.PG())
			out, err := doCritique(ctx, s.m.PG(), findingID, actor, role, a.KillConditions, a.Verdict, a.Notes, a.Evidence)
			if err != nil {
				return actool.Errorf(err.Error()), nil
			}
			return jsonResult(out)
		})
}
func (s *Server) toolValidateFinding() actool.CoreTool {
	return wrTool("validate_finding",
		"Validate a critiqued finding as a second agent. Requires a role with validate capability, a replay artifact and two named gates (replay and impact); an optional control_diff gate is recorded when present, and an optional tier names the validation tier the review asserts. Actor and role come from the run context, never from arguments.",
		objSchema(map[string]any{
			"finding_id":       map[string]any{"type": "integer", "description": "id of the finding to validate"},
			"gates":            map[string]any{"type": "array", "description": "gates with name and result; must include replay and impact", "items": map[string]any{"type": "object"}},
			"poc_artifact":     strParam("required: artifact proving the finding is real - the request/response, command output or captured proof of the exploit itself"),
			"replay_artifact":  strParam("required: artifact proving the finding reproduces from a clean session"),
			"verdict":          strParam("validation verdict, e.g. reproduced or remediated"),
			"tier":             strParam("optional: the validation tier this review asserts, e.g. poc_verified or replay_stable. Empty means the review only moves the lifecycle"),
			"canary_id":        map[string]any{"type": "integer", "description": "required for poc_verified: the id of the owner-enrolled canary this proof reached"},
			"gateway_evidence": strParam("required for poc_verified: the independent gateway fetch that reached the canary"),
			"control_artifact": strParam("required for replay_stable: the control baseline, the same request without the payload"),
			"notes":            strParam("optional validation notes"),
		}, "finding_id", "gates", "poc_artifact", "replay_artifact"),
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			var a struct {
				FindingID       json.RawMessage `json:"finding_id"`
				Gates           json.RawMessage `json:"gates"`
				PocArtifact     string          `json:"poc_artifact"`
				ReplayArtifact  string          `json:"replay_artifact"`
				Verdict         string          `json:"verdict"`
				Tier            string          `json:"tier"`
				CanaryID        int64           `json:"canary_id"`
				GatewayEvidence string          `json:"gateway_evidence"`
				ControlArtifact string          `json:"control_artifact"`
				Notes           string          `json:"notes"`
			}
			_ = json.Unmarshal(in, &a)
			findingID := parseProfileID(a.FindingID)
			if findingID <= 0 {
				return actool.Errorf("validate refused: finding_id is required"), nil
			}
			_, actor, role := reviewActor(ctx, s.m.PG())
			out, err := doValidate(ctx, s.m.PG(), findingID, actor, role, a.Gates, a.PocArtifact, a.ReplayArtifact, a.Verdict, a.Notes, a.Tier, a.CanaryID, a.GatewayEvidence, a.ControlArtifact)
			if err != nil {
				return actool.Errorf(err.Error()), nil
			}
			return jsonResult(out)
		})
}
func (s *Server) toolAttachEvidence() actool.CoreTool {
	return wrTool("attach_evidence",
		"Attach an evidence artifact (kind and ref) to a finding. Any role that can see the finding may attach; the artifact is recorded as an evidence event and counts toward the candidate prerequisite.",
		objSchema(map[string]any{
			"finding_id": strParam("id of the finding"),
			"kind":       strParam("artifact kind, e.g. path, traffic, tool_call, replay"),
			"ref":        strParam("artifact reference"),
		}, "finding_id", "kind", "ref"),
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			var a struct {
				FindingID json.RawMessage `json:"finding_id"`
				Kind      string          `json:"kind"`
				Ref       string          `json:"ref"`
			}
			_ = json.Unmarshal(in, &a)
			findingID := parseProfileID(a.FindingID)
			if findingID <= 0 {
				return actool.Errorf("attach_evidence refused: finding_id is required"), nil
			}
			_, actor, role := reviewActor(ctx, s.m.PG())
			out, err := doAttachEvidence(ctx, s.m.PG(), findingID, actor, role, a.Kind, a.Ref)
			if err != nil {
				return actool.Errorf(err.Error()), nil
			}
			return jsonResult(out)
		})
}
func (s *Server) toolRecordCoverage() actool.CoreTool {
	return wrTool("record_coverage",
		"Record one coverage cell for this task as (asset, class, state, reason). State is tested, not_applicable, blocked or untested; blocked requires a reason. Only roles with find or validate capability may record coverage. The task comes from the run context.",
		objSchema(map[string]any{
			"asset":  strParam("in-scope asset name"),
			"class":  strParam("planned vulnerability class"),
			"state":  strParam("tested, not_applicable, blocked or untested"),
			"reason": strParam("required when state is blocked"),
		}, "asset", "class", "state"),
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			var a struct {
				Asset  string `json:"asset"`
				Class  string `json:"class"`
				State  string `json:"state"`
				Reason string `json:"reason"`
			}
			_ = json.Unmarshal(in, &a)
			taskID, _, role := reviewActor(ctx, s.m.PG())
			out, err := doRecordCoverage(ctx, s.m.PG(), taskID, role, a.Asset, a.Class, a.State, a.Reason)
			if err != nil {
				return actool.Errorf(err.Error()), nil
			}
			return jsonResult(out)
		})
}

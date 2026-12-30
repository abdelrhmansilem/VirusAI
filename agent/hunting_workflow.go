package agent

// Phase 019d T011: the hunting chain, as a stage-to-capability mapping.
//
// A run has three steps and each belongs to a different capability: discovery
// finds, validation proves, reporting files. The finding state machine already
// refuses a transition the actor's role cannot make (db.CanTransition); this is
// the same rule stated once for the tool layer, so a tool can ask "may this role
// do this step" without duplicating the matrix.
//
// Capabilities come from the seed catalog (db.RoleCarriesCapability), not the
// editable roles table, for the same reason the spawn gate does: an operator
// edit must not be able to widen a role mid-run.

import (
	"context"
	"fmt"
	"strings"

	"github.com/abdelrhmansilem/virusai/db"
)

// HuntStage is one step of the chain.
type HuntStage string

const (
	StageDiscovery  HuntStage = "discovery"
	StageValidation HuntStage = "validation"
	StageReporting  HuntStage = "reporting"
)

// stageCapability is the one place a stage is tied to a capability.
var stageCapability = map[HuntStage]string{
	StageDiscovery:  db.CapabilityFind,
	StageValidation: db.CapabilityValidate,
	StageReporting:  db.CapabilityReport,
}

// Capability returns the capability a role needs for the stage.
func (s HuntStage) Capability() (string, error) {
	if cap, ok := stageCapability[s]; ok {
		return cap, nil
	}
	return "", fmt.Errorf("unknown hunting stage %q", string(s))
}

// stageTools maps the chain's own tools to their stage. A tool that is not here
// is not a chain step: reading traffic or writing a note is not discovery,
// validation or reporting, and gating it on a stage capability would refuse work
// the run needs.
var stageTools = map[string]HuntStage{
	// Discovery produces candidates.
	"add_finding":     StageDiscovery,
	"insert_assets":   StageDiscovery,
	"record_coverage": StageDiscovery,
	"update_coverage": StageDiscovery,
	"list_coverage":   StageDiscovery,
	// Validation proves them.
	"critique_finding": StageValidation,
	"validate_finding": StageValidation,
	"attach_evidence":  StageValidation,
	// Reporting files them.
	"report_finding":        StageReporting,
	"update_finding_report": StageReporting,
}

// StageOfTool reports the chain stage a tool belongs to, if any.
func StageOfTool(tool string) (HuntStage, bool) {
	stage, ok := stageTools[strings.TrimSpace(tool)]
	return stage, ok
}

// CheckStageCapability refuses a role that cannot act at this stage, naming the
// stage and the capability rather than just the tool: an agent told "you cannot
// call report_finding" retries with another tool; an agent told "reporting needs
// the report capability, and your role has find" knows to hand the work over.
func CheckStageCapability(role string, stage HuntStage) error {
	capability, err := stage.Capability()
	if err != nil {
		return err
	}
	if db.RoleCarriesCapability(strings.TrimSpace(role), capability) {
		return nil
	}
	return fmt.Errorf("role %q cannot act at the %s stage: it needs the %q capability", role, stage, capability)
}

// CheckToolForRole is the tool-level form: it refuses a chain tool whose stage
// the role cannot act at, and allows every tool that is not a chain step.
func CheckToolForRole(role, tool string) error {
	stage, ok := StageOfTool(tool)
	if !ok {
		return nil
	}
	return CheckStageCapability(role, stage)
}

// ViolationRecorder is the one write a refused chain step needs.
type ViolationRecorder interface {
	RecordHuntViolation(ctx context.Context, v db.HuntViolation) error
}

// RequireStageForTool is the call-time gate: it refuses a chain tool the caller's
// role cannot act at, and records the attempt before it returns. The tool table
// already decides which tools a role is handed; this is the second line, for a
// role row edited mid-run or a tool reached some other way.
//
// A run with no role header is not gated here: chat and legacy runs carry no role
// to check, and refusing them would break work that has nothing to do with the
// hunting chain. The tools a role actually receives are still filtered by
// role_manifest, so this cannot be used to widen a role.
func RequireStageForTool(ctx context.Context, store ViolationRecorder, taskID int64, agentID, tool string) error {
	ri := RunInfoFrom(ctx)
	role := strings.TrimSpace(ri.Role)
	if role == "" {
		return nil
	}
	err := CheckToolForRole(role, tool)
	if err == nil {
		return nil
	}
	if store != nil {
		stage, _ := StageOfTool(tool)
		_ = store.RecordHuntViolation(ctx, db.HuntViolation{
			TaskID: taskID, AgentID: agentID, Role: role, Tool: tool,
			Stage: string(stage), Reason: err.Error(),
		})
	}
	return err
}

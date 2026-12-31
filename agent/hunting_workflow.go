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

// stageToolRules is the chain's tool-to-stage table, and the capabilities each
// tool actually requires. One tool per line, because the rule is not always the
// stage's single capability: record_coverage belongs to discovery and is
// explicitly open to a reviewer as well (plan.md section 6, FR-009), so a
// finder-only rule here would refuse the critic the manifest lets through.
//
// Only tools whose access the role manifest states as a capability rule belong
// here. Four chain-adjacent tools deliberately do not, because the manifest
// gives them a different rule and a stage rule would contradict it:
//
//   - attach_evidence: 016's contract is that any role that can see the finding
//     may attach (server/review_tools.go, doAttachEvidence). A finder attaching
//     the traffic it saw is the candidate's evidence, not a validation.
//   - list_coverage, update_coverage: the manifest grants these through the
//     hunting family, not through find, so a manager carries them.
//   - insert_assets: unclassified in the manifest, so every role receives it.
//
// Adding one back means deciding its capability rule in server/role_manifest.go
// first; TestStageMapMatchesManifest fails the build otherwise.
var stageToolRules = map[string]struct {
	stage        HuntStage
	capabilities []string
}{
	"add_finding":           {StageDiscovery, []string{db.CapabilityFind}},
	"record_coverage":       {StageDiscovery, []string{db.CapabilityFind, db.CapabilityValidate}},
	"critique_finding":      {StageValidation, []string{db.CapabilityValidate}},
	"validate_finding":      {StageValidation, []string{db.CapabilityValidate}},
	"report_finding":        {StageReporting, []string{db.CapabilityReport}},
	"update_finding_report": {StageReporting, []string{db.CapabilityReport}},
}

// StageTools returns every tool the call-time gate covers, with the stage it
// belongs to. Exported for the manifest test, which asserts that each of these
// tools is gated by the same capability rule the role manifest uses.
func StageTools() map[string]HuntStage {
	out := make(map[string]HuntStage, len(stageToolRules))
	for tool, rule := range stageToolRules {
		out[tool] = rule.stage
	}
	return out
}

// ToolCapabilities returns the capabilities a chain tool requires, any one of
// which grants it, and whether the tool is a chain step at all.
func ToolCapabilities(tool string) ([]string, bool) {
	rule, ok := stageToolRules[strings.TrimSpace(tool)]
	if !ok {
		return nil, false
	}
	return rule.capabilities, true
}

// StageOfTool reports the chain stage a tool belongs to, if any.
func StageOfTool(tool string) (HuntStage, bool) {
	rule, ok := stageToolRules[strings.TrimSpace(tool)]
	if !ok {
		return "", false
	}
	return rule.stage, true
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

// CheckToolForRole is the tool-level form: it refuses a chain tool the role
// carries no capability for, and allows every tool that is not a chain step.
// Where a tool has more than one qualifying capability, any one of them grants
// it, and the refusal names all of them so the caller knows what to hand over.
func CheckToolForRole(role, tool string) error {
	caps, ok := ToolCapabilities(tool)
	if !ok {
		return nil
	}
	role = strings.TrimSpace(role)
	for _, capability := range caps {
		if db.RoleCarriesCapability(role, capability) {
			return nil
		}
	}
	stage, _ := StageOfTool(tool)
	quoted := make([]string, 0, len(caps))
	for _, capability := range caps {
		quoted = append(quoted, fmt.Sprintf("%q", capability))
	}
	return fmt.Errorf("role %q cannot act at the %s stage: it needs the %s capability", role, stage, strings.Join(quoted, " or "))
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

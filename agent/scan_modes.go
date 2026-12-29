package agent

// Scan modes (specs/019-hunting-methodology T003).
//
// A scan mode is the bounded definition of how much hunting a run may do: which
// phases it schedules and in what order, the wall-clock box the run must stay
// inside, the vulnerability classes it tries first, and the work it explicitly
// does not start. The mode exists because the default hunting method is
// unbounded, and on a laptop-sized engine an unbounded run spends its whole
// budget on enumeration and never validates a single finding.
//
// The manifest is Go data rather than prompt text so that the engine, not the
// model, decides what is in scope for a mode: a model that could pick its own
// phases could quietly schedule a deep enumeration in quick mode.

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// ScanMode is one of the four bounded hunting modes.
type ScanMode string

const (
	ScanQuick    ScanMode = "quick"
	ScanStandard ScanMode = "standard"
	ScanDeep     ScanMode = "deep"
	ScanDiff     ScanMode = "diff"
)

// Phase identifiers. They are stable strings because they appear in the tool
// log, the coverage ledger and the finish checklist.
const (
	PhaseScopeConfirm     = "scope-confirm"
	PhaseRecon            = "recon"
	PhaseSurfaceMap       = "surface-map"
	PhaseThreatModel      = "threat-model"
	PhaseSourceAudit      = "source-audit"
	PhaseDiffScope        = "diff-scope"
	PhaseHunt             = "hunt"
	PhaseValidate         = "validate"
	PhaseReport           = "report"
	PhaseCoverageRecovery = "coverage-reconcile"
)

// ScanPlan is what one mode schedules. TimeBox is the run's wall-clock ceiling
// for the mode itself; the run budget still caps it from below, whichever is
// reached first.
type ScanPlan struct {
	Mode            ScanMode
	Phases          []string
	TimeBox         time.Duration
	PriorityClasses []string
	Skip            []string
	// RequiresHistory marks a mode that cannot work without version history to
	// compute a change set (diff mode). A run that cannot produce history must
	// refuse the mode rather than silently widen to a full scan.
	RequiresHistory bool
	// ChangedFilesOnly restricts white-box work to the change set.
	ChangedFilesOnly bool
}

// Time boxes for the four modes. These are the engine's own bounds, not Strix's
// numbers: they are sized so a run on one CPU reaches validation inside the box,
// because validation is the phase that turns a candidate into a finding. No logic
// depends on their magnitudes, so exact parity with Strix, if it is ever
// required, means changing these four values and nothing else.
const (
	QuickTimeBox    time.Duration = 30 * time.Minute
	StandardTimeBox time.Duration = 2 * time.Hour
	DeepTimeBox     time.Duration = 8 * time.Hour
	DiffTimeBox     time.Duration = 60 * time.Minute
)

// scanPlans is the manifest.
var scanPlans = map[ScanMode]ScanPlan{
	ScanQuick: {
		Mode:    ScanQuick,
		Phases:  []string{PhaseScopeConfirm, PhaseRecon, PhaseHunt, PhaseValidate, PhaseReport},
		TimeBox: QuickTimeBox,
		PriorityClasses: []string{
			"broken access control (IDOR/BOLA)",
			"authentication and session bypass",
			"injection reachable without authentication",
			"exposed secrets and source disclosure",
		},
		Skip: []string{
			"exhaustive subdomain enumeration",
			"directory and file brute force",
			"full source audit",
			"post-exploitation",
		},
	},
	ScanStandard: {
		Mode:    ScanStandard,
		Phases:  []string{PhaseScopeConfirm, PhaseRecon, PhaseSurfaceMap, PhaseThreatModel, PhaseHunt, PhaseValidate, PhaseReport, PhaseCoverageRecovery},
		TimeBox: StandardTimeBox,
		PriorityClasses: []string{
			"broken access control (IDOR/BOLA)",
			"authentication and session bypass",
			"injection (SQL, command, template, deserialisation)",
			"server-side request forgery",
			"file upload and path traversal",
			"exposed secrets and source disclosure",
		},
		Skip: []string{
			"full source audit",
			"post-exploitation",
		},
	},
	ScanDeep: {
		Mode:    ScanDeep,
		Phases:  []string{PhaseScopeConfirm, PhaseRecon, PhaseSurfaceMap, PhaseSourceAudit, PhaseThreatModel, PhaseHunt, PhaseValidate, PhaseReport, PhaseCoverageRecovery},
		TimeBox: DeepTimeBox,
		PriorityClasses: []string{
			"broken access control (IDOR/BOLA)",
			"authentication and session bypass",
			"injection (SQL, command, template, deserialisation)",
			"server-side request forgery",
			"file upload and path traversal",
			"deserialisation and memory-safety issues reachable from input",
			"business-logic abuse",
			"exposed secrets and source disclosure",
		},
		Skip: []string{
			"post-exploitation beyond proof of impact",
		},
	},
	ScanDiff: {
		Mode:             ScanDiff,
		Phases:           []string{PhaseScopeConfirm, PhaseDiffScope, PhaseThreatModel, PhaseHunt, PhaseValidate, PhaseReport},
		TimeBox:          DiffTimeBox,
		RequiresHistory:  true,
		ChangedFilesOnly: true,
		PriorityClasses: []string{
			"regressions in the changed files",
			"broken access control introduced by the change",
			"injection introduced by the change",
			"secrets added by the change",
		},
		Skip: []string{
			"full surface enumeration",
			"unchanged code paths",
			"post-exploitation",
		},
	},
}

// ScanModes lists every valid mode in a stable order, for error messages and
// for the operator UI.
func ScanModes() []ScanMode {
	modes := make([]ScanMode, 0, len(scanPlans))
	for mode := range scanPlans {
		modes = append(modes, mode)
	}
	sort.Slice(modes, func(i, j int) bool { return modes[i] < modes[j] })
	return modes
}

// ParseScanMode validates a mode name. An unknown or empty mode is refused with
// the list of valid ones: the default is never inferred, because a run that
// silently widens to deep spends the operator's budget without being asked.
func ParseScanMode(raw string) (ScanMode, error) {
	mode := ScanMode(strings.ToLower(strings.TrimSpace(raw)))
	if plan, ok := scanPlans[mode]; ok {
		return plan.Mode, nil
	}
	names := make([]string, 0, len(scanPlans))
	for _, m := range ScanModes() {
		names = append(names, string(m))
	}
	return "", fmt.Errorf("scan mode %q is not valid (allowed: %s)", raw, strings.Join(names, ", "))
}

// PlanFor returns the plan for a mode. hasHistory says whether the run can
// compute a change set; diff mode without it is refused instead of falling back
// to a wider scan the operator did not ask for.
func PlanFor(mode ScanMode, hasHistory bool) (ScanPlan, error) {
	plan, ok := scanPlans[mode]
	if !ok {
		_, err := ParseScanMode(string(mode))
		return ScanPlan{}, err
	}
	if plan.RequiresHistory && !hasHistory {
		return ScanPlan{}, fmt.Errorf("scan mode %q needs version history to compute the change set, and this target has none", mode)
	}
	return plan, nil
}

// Skips reports whether a phase or work family is explicitly skipped by the
// mode. Callers use it to refuse work rather than to rely on the prompt.
func (p ScanPlan) Skips(item string) bool {
	item = strings.ToLower(strings.TrimSpace(item))
	for _, skip := range p.Skip {
		if strings.ToLower(strings.TrimSpace(skip)) == item {
			return true
		}
	}
	return false
}

// HasPhase reports whether the plan schedules a phase.
func (p ScanPlan) HasPhase(phase string) bool {
	for _, scheduled := range p.Phases {
		if scheduled == phase {
			return true
		}
	}
	return false
}

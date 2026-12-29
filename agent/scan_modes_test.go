package agent

import (
	"strings"
	"testing"
)

// TestModeValidation pins the four valid modes and the refusal shape for
// anything else: the error lists what is allowed, and an empty mode is refused
// rather than defaulted, because a silent default spends the operator's budget.
func TestModeValidation(t *testing.T) {
	for _, name := range []string{"quick", "standard", "deep", "diff", " Quick ", "DEEP"} {
		mode, err := ParseScanMode(name)
		if err != nil {
			t.Fatalf("ParseScanMode(%q): %v", name, err)
		}
		if _, err := PlanFor(mode, true); err != nil {
			t.Fatalf("PlanFor(%q): %v", mode, err)
		}
	}
	if got := ScanModes(); len(got) != 4 {
		t.Fatalf("ScanModes() = %v, want 4 modes", got)
	}
	for _, bad := range []string{"", "fast", "QUICKK", "deep scan"} {
		if _, err := ParseScanMode(bad); err == nil {
			t.Fatalf("ParseScanMode(%q) accepted an invalid mode", bad)
		} else if !strings.Contains(err.Error(), "quick") || !strings.Contains(err.Error(), "diff") {
			t.Fatalf("error for %q does not list the valid modes: %v", bad, err)
		}
	}
}

// TestDiffRequiresHistory covers the fallback rule: diff mode without a change
// set is refused, and the same plan is fine once history exists.
func TestDiffRequiresHistory(t *testing.T) {
	if _, err := PlanFor(ScanDiff, false); err == nil {
		t.Fatal("PlanFor(diff, no history) succeeded, want a refusal")
	} else if !strings.Contains(err.Error(), "history") {
		t.Fatalf("refusal does not explain the history requirement: %v", err)
	}
	plan, err := PlanFor(ScanDiff, true)
	if err != nil {
		t.Fatalf("PlanFor(diff, history): %v", err)
	}
	if !plan.ChangedFilesOnly {
		t.Fatal("diff mode does not restrict white-box work to changed files")
	}
	if !plan.HasPhase(PhaseDiffScope) {
		t.Fatal("diff mode does not schedule the diff-scope phase")
	}
	// Other modes never need history.
	for _, mode := range []ScanMode{ScanQuick, ScanStandard, ScanDeep} {
		if _, err := PlanFor(mode, false); err != nil {
			t.Fatalf("PlanFor(%q, no history): %v", mode, err)
		}
	}
}

// TestPhaseOrdering covers the ordering the method depends on: a mode that
// schedules validation schedules discovery before it, and reporting last.
func TestPhaseOrdering(t *testing.T) {
	for _, mode := range ScanModes() {
		plan, err := PlanFor(mode, true)
		if err != nil {
			t.Fatalf("PlanFor(%q): %v", mode, err)
		}
		index := map[string]int{}
		for i, phase := range plan.Phases {
			index[phase] = i
		}
		if _, ok := index[PhaseHunt]; !ok {
			t.Fatalf("%s does not schedule hunting", mode)
		}
		if _, ok := index[PhaseValidate]; !ok {
			t.Fatalf("%s does not schedule validation", mode)
		}
		if index[PhaseHunt] >= index[PhaseValidate] {
			t.Fatalf("%s schedules validation before hunting", mode)
		}
		if index[PhaseValidate] >= index[PhaseReport] {
			t.Fatalf("%s schedules reporting before validation", mode)
		}
		if plan.Phases[0] != PhaseScopeConfirm {
			t.Fatalf("%s does not start with scope confirmation", mode)
		}
		if plan.TimeBox <= 0 {
			t.Fatalf("%s has no time box", mode)
		}
		if len(plan.PriorityClasses) == 0 {
			t.Fatalf("%s has no priority classes", mode)
		}
	}
	// Deep is the widest mode and must be the longest box.
	quick, _ := PlanFor(ScanQuick, false)
	standard, _ := PlanFor(ScanStandard, false)
	deep, _ := PlanFor(ScanDeep, false)
	if !(quick.TimeBox < standard.TimeBox && standard.TimeBox < deep.TimeBox) {
		t.Fatalf("time boxes are not ordered quick < standard < deep: %v %v %v", quick.TimeBox, standard.TimeBox, deep.TimeBox)
	}
	if len(quick.Phases) >= len(deep.Phases) {
		t.Fatalf("quick schedules as much as deep (%d vs %d phases)", len(quick.Phases), len(deep.Phases))
	}
	if !deep.HasPhase(PhaseSourceAudit) || quick.HasPhase(PhaseSourceAudit) {
		t.Fatal("source audit is not confined to the deep mode")
	}
}

// TestQuickSkipsExhaustiveWork pins the acceptance scenario behind quick mode:
// exhaustive enumeration is refused by the engine, not merely discouraged in a
// prompt.
func TestQuickSkipsExhaustiveWork(t *testing.T) {
	plan, err := PlanFor(ScanQuick, false)
	if err != nil {
		t.Fatalf("PlanFor(quick): %v", err)
	}
	for _, item := range []string{"exhaustive subdomain enumeration", "directory and file brute force", "full source audit"} {
		if !plan.Skips(item) {
			t.Fatalf("quick mode does not skip %q", item)
		}
		if !plan.Skips(strings.ToUpper(item)) {
			t.Fatalf("Skips is case sensitive for %q", item)
		}
	}
	if plan.Skips("hunting") {
		t.Fatal("quick mode claims to skip hunting")
	}
	if plan.HasPhase(PhaseCoverageRecovery) {
		t.Fatal("quick mode schedules coverage reconciliation it cannot reach in its box")
	}
}

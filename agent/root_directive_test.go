package agent

import (
	"strings"
	"testing"
)

func rootPlan(t *testing.T, mode ScanMode) ScanPlan {
	t.Helper()
	plan, err := PlanFor(mode, true)
	if err != nil {
		t.Fatal(err)
	}
	return plan
}

func TestRootDirectiveStatesEveryMode(t *testing.T) {
	for _, mode := range []ScanMode{ScanQuick, ScanStandard, ScanDeep, ScanDiff} {
		plan := rootPlan(t, mode)
		block, err := RootDirectiveBlock(plan)
		if err != nil {
			t.Fatalf("%s: %v", mode, err)
		}
		if !strings.Contains(block, string(plan.Mode)) {
			t.Fatalf("%s: block does not name the mode", mode)
		}
		if !strings.Contains(block, plan.TimeBox.String()) {
			t.Fatalf("%s: block does not state its box %s", mode, plan.TimeBox)
		}
		for _, phase := range plan.Phases {
			if !strings.Contains(block, phase) {
				t.Fatalf("%s: block omits scheduled phase %s", mode, phase)
			}
		}
		for _, skip := range plan.Skip {
			if !strings.Contains(block, skip) {
				t.Fatalf("%s: block omits skipped work %s", mode, skip)
			}
		}
	}
}

func TestRootDirectiveRefusesUnboundedMode(t *testing.T) {
	if _, err := RootDirectiveBlock(ScanPlan{Mode: ScanStandard}); err == nil {
		t.Fatal("a plan with no time box must be refused: the box is what bounds the run")
	}
	if _, err := RootDirectiveBlock(ScanPlan{Mode: "paranoid", TimeBox: StandardTimeBox}); err == nil {
		t.Fatal("an unknown mode must be refused")
	}
}

func TestRootSystemPromptKeepsBodyAndDirective(t *testing.T) {
	body := "You are the root agent.\n"
	full, err := RootSystemPrompt(body, rootPlan(t, ScanQuick))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(full, strings.TrimRight(body, "\n")) {
		t.Fatal("the editable body must stay intact at the front of the prompt")
	}
	if !strings.Contains(full, "## Root directive") || !strings.Contains(full, "## This run's mode") {
		t.Fatal("both directive sections must reach the prompt")
	}
}

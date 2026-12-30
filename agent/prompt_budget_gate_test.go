package agent

import (
	"encoding/json"
	"testing"

	actool "github.com/Autumn-27/norma/tool"
)

// roleTools sums the advertised weight of a tool set the way a model sees it:
// name, description and input schema.
func roleTools(t *testing.T, tools []actool.CoreTool) int {
	t.Helper()
	total := 0
	for _, tool := range tools {
		raw, err := json.Marshal(tool.InputSchema())
		if err != nil {
			t.Fatal(err)
		}
		total += EstimateTokens(tool.Name()) + EstimateTokens(tool.Description()) + EstimateTokens(string(raw))
	}
	return total
}

// TestPromptBudgetHoldsForEveryRole is T024b's gate: every built-in prompt, with
// the tools its role carries and the blocks the engine appends, stays inside the
// budget.
func TestPromptBudgetHoldsForEveryRole(t *testing.T) {
	ts := NewToolSet(nil, "")
	hunter, err := HunterModelBlock(HunterModel{
		TargetKey: "app.example", Mode: ScanStandard, Job: "hunt the id parameter", Body: "the model body",
	})
	if err != nil {
		t.Fatal(err)
	}
	appended := EstimateTokens(hunter)
	budget := PromptBudgetTokens()
	cases := []struct {
		role  string
		body  string
		tools []actool.CoreTool
	}{
		{"pentest", pentestDefaultTmpl, ts.WorkerTools()},
		{"worker", workerDefaultTmpl, ts.WorkerTools()},
		{"planner", plannerDefaultTmpl, ts.PlannerTools()},
		{"mainagent", mainAgentDefaultTmpl, ts.MainAgentTools()},
		{"reporter", ReporterDefaultPrompt, nil},
		{"goals", goalsDefaultTmpl, nil},
		{"auto", autoDefaultTmpl, nil},
		{"assistant", DefaultAssistantPrompt, nil},
	}
	// 024 T011: the nine family prompts carry the same worker tool set as the
	// other finders, so they are held to the same budget.
	familySeeds, err := FamilyPromptSeeds()
	if err != nil {
		t.Fatalf("render the family prompts: %v", err)
	}
	for role, body := range familySeeds {
		cases = append(cases, struct {
			role  string
			body  string
			tools []actool.CoreTool
		}{role, body, ts.WorkerTools()})
	}

	for _, c := range cases {
		total := EstimateTokens(c.body) + roleTools(t, c.tools) + appended
		t.Logf("%-10s ~%6d tokens of %d (%d%% of budget)", c.role, total, budget, total*100/budget)
		if total > budget {
			t.Fatalf("%s prompt is ~%d tokens, over the %d budget: shorten the prompt or raise DefaultPromptBudgetTokens with a reason", c.role, total, budget)
		}
	}
}

// The budget is a constant with an override, not a hardcoded number: a deployment
// that needs a different ceiling changes an environment variable, not the code.
func TestPromptBudgetIsOverridable(t *testing.T) {
	t.Setenv(promptBudgetEnv, "24000")
	if got := PromptBudgetTokens(); got != 24000 {
		t.Fatalf("override ignored: got %d", got)
	}
	t.Setenv(promptBudgetEnv, "not-a-number")
	if got := PromptBudgetTokens(); got != DefaultPromptBudgetTokens {
		t.Fatalf("a typo must fall back to the default, got %d", got)
	}
	t.Setenv(promptBudgetEnv, "-5")
	if got := PromptBudgetTokens(); got != DefaultPromptBudgetTokens {
		t.Fatalf("a negative budget must fall back to the default, got %d", got)
	}
}

// And the gate has to actually fail when a prompt outgrows the budget, or it is
// decoration.
func TestPromptBudgetRefusesAnOversizedPrompt(t *testing.T) {
	t.Setenv(promptBudgetEnv, "100")
	if PromptBudgetTokens() >= EstimateTokens(plannerDefaultTmpl) {
		t.Fatal("the fixture budget is not small enough to prove the gate")
	}
}

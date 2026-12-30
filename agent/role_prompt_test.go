package agent

// 016 role prompts. The contract is additive: a run with no role, or with a role
// that has no prompt text, must render exactly what it renders today. The four
// tests below pin both halves for each run path - the unchanged case and the
// role case - because "the role prompt works" is worthless if it quietly
// replaced the prompt of every existing run.

import (
	"context"
	"strings"
	"testing"
)

// withRole returns a context carrying a run header for the given role.
func withRole(role string) context.Context {
	return WithRunInfo(context.Background(), RunInfo{TaskID: 1, Role: role})
}

func TestRolePromptSeedsCoverTheRegistry(t *testing.T) {
	seeds := RolePromptSeeds()
	for _, role := range []string{"general", "manager", "recon", "webapp", "api", "mobile", "cloud", "critic", "validator", "reporter", "qa", "unassigned"} {
		if strings.TrimSpace(seeds[role]) == "" {
			t.Errorf("role %q has no prompt text; it would fall back to the agent prompt silently", role)
		}
	}
	// A role with no text is not an error - it is the documented fallback - but a
	// role that claims text must actually reach RolePrompt.
	if got := RolePrompt("recon"); !strings.Contains(got, "reconnaissance specialist") {
		t.Fatalf("RolePrompt(recon) = %q", got)
	}
	if got := RolePrompt("no-such-role"); got != "" {
		t.Fatalf("unknown role returned text: %q", got)
	}
}

func TestRolePromptNoRoleIsByteIdentical(t *testing.T) {
	// The old path, straight through renderSystem.
	old := renderSystem("worker", workerDefaultTmpl, WorkerVars{ProxyAddr: "p", DataDir: "d", Now: "n"})
	// A run header that says "no role" must produce the same bytes.
	got := renderSystemFor(context.Background(), "worker", workerDefaultTmpl, WorkerVars{ProxyAddr: "p", DataDir: "d", Now: "n"})
	if got != old {
		t.Fatalf("no-role run changed the prompt:\n old=%q\n got=%q", old, got)
	}
	// And a role with no text falls back the same way.
	if got := renderSystemFor(withRole("no-such-role"), "worker", workerDefaultTmpl, WorkerVars{}); got != renderSystem("worker", workerDefaultTmpl, WorkerVars{}) {
		t.Fatal("a role with no text did not fall back to the agent prompt")
	}
}

func TestWorkerAndPlannerUseTheRolePrompt(t *testing.T) {
	worker := workerSystem(withRole("recon"), "p", "", "d", "r")
	if !strings.Contains(worker, "reconnaissance specialist") {
		t.Fatalf("worker run with role recon did not get the recon prompt")
	}
	if strings.Contains(worker, "You are an \"executor\"") {
		t.Fatal("worker run with role recon still carries the worker body")
	}
	// The no-role worker keeps its body.
	if plain := workerSystem(context.Background(), "p", "", "d", "r"); !strings.Contains(plain, "You are an \"executor\"") {
		t.Fatal("worker run without a role lost its own prompt")
	}

	planner := plannerSystem(withRole("critic"), "goal", "d", "w")
	if !strings.Contains(planner, "You are the critic") {
		t.Fatal("planner run with role critic did not get the critic prompt")
	}
	if plain := plannerSystem(context.Background(), "goal", "d", "w"); !strings.Contains(plain, "planner") && !strings.Contains(plain, "Planner") {
		t.Fatal("planner run without a role lost its own prompt")
	}
}

func TestMainAgentAndGoalsUseTheRolePrompt(t *testing.T) {
	main := mainAgentSystem(withRole("manager"), "goal", "d", "w")
	if !strings.Contains(main, "You are the manager") {
		t.Fatal("mainagent run with role manager did not get the manager prompt")
	}
	if plain := mainAgentSystem(context.Background(), "goal", "d", "w"); !strings.Contains(plain, "main") && !strings.Contains(plain, "Main") {
		t.Fatal("mainagent run without a role lost its own prompt")
	}

	// goals renders through renderSystemFor too; the same two halves hold.
	goalRole := renderSystemFor(withRole("qa"), "goals", goalsDefaultTmpl, GoalsVars{DataDir: "d", Now: "n"})
	if !strings.Contains(goalRole, "You are the quality gate") {
		t.Fatal("goals run with role qa did not get the qa prompt")
	}
	goalPlain := renderSystemFor(context.Background(), "goals", goalsDefaultTmpl, GoalsVars{DataDir: "d", Now: "n"})
	if goalPlain != renderSystem("goals", goalsDefaultTmpl, GoalsVars{DataDir: "d", Now: "n"}) {
		t.Fatal("goals run without a role changed")
	}
}

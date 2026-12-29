package agent

import (
	"strings"
	"testing"
	"time"

	"github.com/abdelrhmansilem/virusai/db"
)

func hunterFixture() HunterModel {
	plan, _ := PlanFor(ScanStandard, true)
	return HunterModel{
		TargetKey: "acme.example",
		Mode:      ScanStandard,
		Plan:      plan,
		Job:       "Hunt the export endpoint for IDOR in the session cookie path.",
		Body:      fullModelBody(),
		Amendments: []*db.ThreatModelAmendment{
			{ID: 1, AgentID: "hunter-a", Body: "New boundary: the webhook ingress."},
			{ID: 2, AgentID: "hunter-b", Body: "already handled", AcceptedAt: &time.Time{}, AcceptedReason: "folded by the root"},
		},
	}
}

// T008/FR-009: the prompt carries the model, the live amendments, the mode with
// its box, and the single job.
func TestHunterPromptCarriesModel(t *testing.T) {
	m := hunterFixture()
	block, err := HunterModelBlock(m)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"## Shared threat model",
		`Target: acme.example. Scan mode: standard (time box 2h0m0s).`,
		"## Trust boundaries",
		"### Amendments since the model was written (1)",
		"hunter-a: New boundary: the webhook ingress.",
		"## Your single job",
		"Hunt the export endpoint for IDOR",
	} {
		if !strings.Contains(block, want) {
			t.Fatalf("hunter block missing %q:\n%s", want, block)
		}
	}
	// An accepted amendment is no longer a live instruction.
	if strings.Contains(block, "already handled") {
		t.Fatalf("accepted amendment leaked into the hunter prompt:\n%s", block)
	}

	// The full prompt is the worker prompt plus the block, so a stored prompt
	// edit cannot drop the model.
	full, err := HunterSystemPrompt("WORKER PROMPT\n", m)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(full, "WORKER PROMPT\n") || !strings.Contains(full, "## Shared threat model") {
		t.Fatalf("full hunter prompt wrong:\n%s", full)
	}
}

// FR-005/FR-013: a hunter without a model or without a single job is refused,
// and the refusal says which.
func TestHunterPromptRefusesMissingModel(t *testing.T) {
	m := hunterFixture()
	m.Body = "  \n "
	_, err := HunterModelBlock(m)
	if err == nil || !strings.Contains(err.Error(), "no threat model for target \"acme.example\"") {
		t.Fatalf("hunter without a model accepted: %v", err)
	}
	if _, err := HunterSystemPrompt("W", m); err == nil {
		t.Fatal("full prompt built without a model")
	}

	m = hunterFixture()
	m.Job = "   "
	if _, err := HunterModelBlock(m); err == nil || !strings.Contains(err.Error(), "single assigned job") {
		t.Fatalf("hunter without a job accepted: %v", err)
	}

	m = hunterFixture()
	m.TargetKey = ""
	if _, err := HunterModelBlock(m); err == nil {
		t.Fatal("hunter without a target accepted")
	}

	m = hunterFixture()
	m.Mode = ScanMode("turbo")
	m.Plan = ScanPlan{}
	if _, err := HunterModelBlock(m); err == nil || !strings.Contains(err.Error(), "not valid") {
		t.Fatalf("unknown mode accepted: %v", err)
	}
}

// The block is derived from the same plan data the run uses, so a mode change
// shows up in the prompt without a second table to keep in step.
func TestHunterPromptUsesPlanData(t *testing.T) {
	m := hunterFixture()
	m.Mode = ScanQuick
	m.Plan = ScanPlan{} // let the block resolve it from the mode
	block, err := HunterModelBlock(m)
	if err != nil {
		t.Fatal(err)
	}
	plan, _ := PlanFor(ScanQuick, true)
	if !strings.Contains(block, string(plan.Mode)) || !strings.Contains(block, plan.TimeBox.String()) {
		t.Fatalf("block did not resolve the plan for %s:\n%s", plan.Mode, block)
	}
}

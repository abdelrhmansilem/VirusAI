package agent

import (
	"strings"
	"testing"
)

// 019f T024 / FR-020: Strix's persistence language must not be copied. VirusAI
// has a budget and a deadline, so a prompt that tells an agent to keep going
// regardless is telling it to spend money and time it does not have.
//
// This is a guard, not a rewrite: none of our prompts carried that wording, and
// the test is here so a future port of the Strix text cannot bring it in.
func TestPromptsDoNotCopyStrixPersistence(t *testing.T) {
	banned := []string{
		"never give up",
		"never ever give up",
		"2000+ steps",
		"2000 steps",
		"thousands of steps",
		"until you succeed",
	}
	prompts := map[string]string{
		"auto":      autoDefaultTmpl,
		"pentest":   pentestDefaultTmpl,
		"assistant": DefaultAssistantPrompt,
		"reporter":  ReporterDefaultPrompt,
		"planner":   plannerDefaultTmpl,
		"worker":    workerDefaultTmpl,
		"mainagent": mainAgentDefaultTmpl,
		"goals":     goalsDefaultTmpl,
	}
	for name, body := range prompts {
		low := strings.ToLower(body)
		for _, phrase := range banned {
			if strings.Contains(low, phrase) {
				t.Fatalf("%s prompt contains %q: persistence has to be bounded by the run's budget", name, phrase)
			}
		}
	}
}

// The hunter prompt is where persistence actually lives, so it has to say what
// the bound is: the run's budget and deadline, and when to pivot.
func TestHunterPromptStatesTheBound(t *testing.T) {
	block, err := HunterModelBlock(hunterFixture())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(block, "Scan mode: standard (time box") {
		t.Fatalf("the hunter block does not state its time box:\n%s", block)
	}
	if !strings.Contains(block, "## Your single job") {
		t.Fatalf("the hunter block does not bound the work to one job:\n%s", block)
	}
}

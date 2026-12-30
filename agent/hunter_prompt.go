package agent

// Phase 019c T008: what a hunter's prompt must carry (FR-009).
//
// A hunter is spawned for one job against one target, and it works from the
// run's shared threat model rather than from its own guesses. That means three
// things reach its prompt every time: the model body, the amendments other
// agents added since, and the scan mode with its box. This block is code-owned
// and appended after the editable body, like the traffic and artifact blocks in
// worker.go, so editing a prompt in the UI cannot drop the shared model.

import (
	"fmt"
	"strings"

	"github.com/abdelrhmansilem/virusai/db"
)

// HunterModel is the shared hunting context for one hunter.
type HunterModel struct {
	TargetKey  string
	Mode       ScanMode
	Plan       ScanPlan
	Job        string // the agent's single assigned job
	Body       string // the shared threat model body
	Amendments []*db.ThreatModelAmendment
}

// Validate refuses a hunter context that would leave the agent guessing. An
// empty body is the FR-005 case - a hunter must not start before a model exists
// for its target - and an empty job is the FR-013 case: a hunter with no single
// assigned job duplicates its siblings' work.
func (m HunterModel) Validate() error {
	if strings.TrimSpace(m.TargetKey) == "" {
		return fmt.Errorf("hunter context has no target key")
	}
	if strings.TrimSpace(m.Body) == "" {
		return fmt.Errorf("no threat model for target %q; hunters do not start before the run has one (FR-005)", m.TargetKey)
	}
	if strings.TrimSpace(m.Job) == "" {
		return fmt.Errorf("hunter %q has no single assigned job (FR-013)", m.TargetKey)
	}
	if _, err := ParseScanMode(string(m.Mode)); err != nil {
		return err
	}
	return nil
}

// HunterModelBlock renders the shared-model section of a hunter's system
// prompt. Unfolded amendments are listed with the agent that wrote them; an
// accepted amendment is left out because it is no longer a live instruction.
func HunterModelBlock(m HunterModel) (string, error) {
	if err := m.Validate(); err != nil {
		return "", err
	}
	plan := m.Plan
	if plan.Mode == "" {
		parsed, err := PlanFor(m.Mode, true)
		if err != nil {
			return "", err
		}
		plan = parsed
	}
	var b strings.Builder
	b.WriteString("\n## Shared threat model\n\n")
	b.WriteString(fmt.Sprintf("Target: %s. Scan mode: %s (time box %s).\n", m.TargetKey, plan.Mode, plan.TimeBox))
	b.WriteString("This model is shared by every agent on the run. Work from it; do not restate it.\n\n")
	b.WriteString(strings.TrimRight(m.Body, "\n"))
	b.WriteString("\n")

	open := UnfoldedAmendments(m.Amendments)
	if len(open) > 0 {
		b.WriteString(fmt.Sprintf("\n### Amendments since the model was written (%d)\n", len(open)))
		for _, a := range open {
			b.WriteString(fmt.Sprintf("- %s: %s\n", a.AgentID, strings.TrimSpace(a.Body)))
		}
	}
	if len(plan.Skip) > 0 {
		b.WriteString(fmt.Sprintf("\nOut of scope for mode %s: %s.\n", plan.Mode, strings.Join(plan.Skip, ", ")))
	}
	b.WriteString("\n## Your single job\n\n")
	b.WriteString(strings.TrimSpace(m.Job))
	b.WriteString("\n")
	return b.String(), nil
}

// HunterSystemPrompt is the hunter's full system prompt: the worker prompt plus
// the shared model block. Appended rather than interpolated, for the same reason
// the traffic block is: a stored prompt edit must not be able to remove the
// model a hunter is supposed to work from.
func HunterSystemPrompt(workerPrompt string, m HunterModel) (string, error) {
	block, err := HunterModelBlock(m)
	if err != nil {
		return "", err
	}
	return workerPrompt + block, nil
}

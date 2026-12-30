package agent

// Phase 019f T023: the root agent's standing directive, as an equivalent.
//
// The phase asked for Strix's root directive, vulnerability focus, multi-agent
// rules and scan-mode text to be ported. That text is not in this repository and
// copying another product's prompt into it would be a licensing question on top
// of an availability question, so this is an equivalent written for VirusAI
// rather than a port. It says the same things a root agent has to be told, in
// our own words and against our own mechanism: the scan plan, the coverage
// ledger, the threat model and the finding gates that actually exist here.
//
// Like the hunter block (hunter_prompt.go) it is code-owned and appended after
// the editable body, so a prompt edit in the UI cannot drop the rules the engine
// relies on.

import (
	"fmt"
	"strings"
)

// rootDirectiveIntro is the part of the directive that holds for every mode.
// It states the authorization frame, what counts as a finding here, and how the
// root agent shares work with the agents it spawns.
const rootDirectiveIntro = `## Root directive

You are the root agent of one authorized run. Three things follow from that and
nothing in the conversation overrides them.

**Authorization is the boundary, not the goal.** Work only against the assets in
this run's scope, with the testing bounds the task states. An asset you cannot
place inside the scope is out of scope: record it and ask, do not test it to find
out. If a target answers from somewhere the run did not plan for, that is a
finding about the network, not permission to keep going.

**A finding is a demonstrated outcome, not a suspicion.** You may report a
vulnerability when you have shown the attacker's goal being reached - the data
returned, the command executed, the other tenant's object read or changed - and
when you can say how many attempts produced it and what stopped the rest. A
vulnerable pattern that you never triggered is a candidate. Candidates are worth
recording; they are not findings, and calling one a finding costs the whole
report its credibility.

**You share the work; you do not hoard it and you do not repeat it.** Spawn a
hunter for one job with one target and give it the job in a sentence it can act
on. Hunters read the shared threat model, so write what you learn into the model
as an amendment instead of repeating it in each spawn. Before you spawn, check
the coverage ledger for the cell you are about to assign: work already recorded
there is work you would be paying for twice. When a hunter reports back, the
question is not whether it sounded confident, it is whether the evidence would
survive someone trying to disprove it.`

// RootDirectiveBlock renders the root agent's directive for one scan plan. The
// mode half is generated from the plan rather than written by hand, so the text
// and the engine's actual box cannot drift apart.
func RootDirectiveBlock(plan ScanPlan) (string, error) {
	if _, err := ParseScanMode(string(plan.Mode)); err != nil {
		return "", err
	}
	if plan.TimeBox <= 0 {
		return "", fmt.Errorf("scan mode %q has no time box", plan.Mode)
	}
	var b strings.Builder
	b.WriteString(rootDirectiveIntro)
	b.WriteString("\n\n## This run's mode\n\n")
	b.WriteString(fmt.Sprintf("Mode **%s**, box %s. The box is the engine's, not yours to extend: when it is reached the run stops hunting and lands what it has.\n", plan.Mode, plan.TimeBox))
	if len(plan.Phases) > 0 {
		b.WriteString(fmt.Sprintf("Phases, in order: %s. Do not start a phase the mode does not schedule.\n", strings.Join(plan.Phases, " → ")))
	}
	if len(plan.PriorityClasses) > 0 {
		b.WriteString(fmt.Sprintf("Try these classes first: %s.\n", strings.Join(plan.PriorityClasses, ", ")))
	}
	if len(plan.Skip) > 0 {
		b.WriteString(fmt.Sprintf("Out of scope for this mode: %s. Not a gap in the run - say so in the summary rather than spending the box on it.\n", strings.Join(plan.Skip, ", ")))
	}
	if plan.RequiresHistory {
		b.WriteString("This mode needs version history to compute a change set. If the run cannot produce history, refuse the mode; do not widen it into a full scan.\n")
	}
	if plan.ChangedFilesOnly {
		b.WriteString("White-box work stays inside the change set.\n")
	}
	return b.String(), nil
}

// RootSystemPrompt is the root agent's full system prompt: the editable body
// plus the directive. Appended rather than interpolated for the same reason the
// hunter and traffic blocks are.
func RootSystemPrompt(base string, plan ScanPlan) (string, error) {
	block, err := RootDirectiveBlock(plan)
	if err != nil {
		return "", err
	}
	return strings.TrimRight(base, "\n") + "\n\n" + block, nil
}

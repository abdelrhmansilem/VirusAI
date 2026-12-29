package agent

// Phase 019c: the shared hunting model's rules, as data and small pure
// functions. The store in db/threat_model.go owns persistence; this file owns
// what the tools accept and what finish_scan has to refuse.
//
// Spec authority: specs/019-hunting-methodology/spec.md
//   FR-002  get_threat_model never creates a model implicitly.
//   FR-003  save_threat_model validates required sections, replaces the body
//           only, and clears amendments only on an explicit fold.
//   FR-004  amend_threat_model appends with the caller's agent id and never
//           overwrites the body.
//   FR-016  finish_scan refuses while any amendment is unfolded, unless it
//           carries an explicit acceptance reason.

import (
	"fmt"
	"strings"

	"github.com/abdelrhmansilem/virusai/db"
)

// RequiredThreatModelSections is the closed set of sections a saved model must
// carry (approved 2026-12-29). It is one exported slice on purpose: a spec
// revision changes this list, not a string literal in each check, and the
// refusal below reads the same list so the two can never drift apart.
var RequiredThreatModelSections = []string{
	"Scope",
	"Assets",
	"Trust boundaries",
	"Attack surfaces",
	"Out of scope",
}

// modelSectionHeading is the Markdown level a section must use. A section is an
// H2 whose text is exactly the section name, so "## Scope" counts and a
// passing mention of the word inside prose does not.
const modelSectionHeading = "## "

// MissingThreatModelSections returns the required sections the body does not
// carry, in RequiredThreatModelSections order. The comparison ignores case and
// surrounding space, and a trailing colon, because those are formatting rather
// than a different section.
func MissingThreatModelSections(body string) []string {
	present := map[string]bool{}
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, modelSectionHeading) {
			continue
		}
		name := strings.TrimSpace(strings.TrimPrefix(line, modelSectionHeading))
		name = strings.TrimSuffix(name, ":")
		present[strings.ToLower(strings.TrimSpace(name))] = true
	}
	var missing []string
	for _, want := range RequiredThreatModelSections {
		if !present[strings.ToLower(want)] {
			missing = append(missing, want)
		}
	}
	return missing
}

// ValidateThreatModelBody refuses a body that is missing required sections and
// names every one of them. A hunter told only "invalid" re-submits the same
// body with different words, so the message has to be actionable.
func ValidateThreatModelBody(body string) error {
	if strings.TrimSpace(body) == "" {
		return fmt.Errorf("threat model is empty; it needs these sections: %s", strings.Join(RequiredThreatModelSections, ", "))
	}
	missing := MissingThreatModelSections(body)
	if len(missing) == 0 {
		return nil
	}
	return fmt.Errorf("threat model is missing %d required section(s): %s (each one is an H2 heading, for example \"## %s\")",
		len(missing), strings.Join(missing, ", "), missing[0])
}

// FoldThreatModel renders the final body: the model body, then every amendment
// attributed to the agent that wrote it. Folding is additive by construction -
// it never rewrites or drops the original text - which is what keeps US1
// acceptance 3 ("the original body is unchanged") true through a fold.
func FoldThreatModel(body string, amendments []db.ThreatModelAmendment) string {
	if len(amendments) == 0 {
		return body
	}
	var b strings.Builder
	b.WriteString(strings.TrimRight(body, "\n"))
	b.WriteString("\n\n## Amendments\n")
	for _, a := range amendments {
		b.WriteString("\n### Amendment ")
		b.WriteString(fmt.Sprintf("%d", a.ID))
		b.WriteString(" (")
		b.WriteString(a.AgentID)
		b.WriteString(")\n\n")
		b.WriteString(strings.TrimRight(a.Body, "\n"))
		b.WriteString("\n")
	}
	return b.String()
}

// UnfoldedAmendments returns the amendments that still block finish_scan: those
// with no acceptance recorded. An accepted amendment is either folded into the
// body by the root or explicitly waved through with a reason, and either way it
// stops blocking.
func UnfoldedAmendments(amendments []db.ThreatModelAmendment) []db.ThreatModelAmendment {
	var open []db.ThreatModelAmendment
	for _, a := range amendments {
		if a.AcceptedAt == nil {
			open = append(open, a)
		}
	}
	return open
}

// FinishBlocker is the finish_scan gate for one model (FR-016). It refuses while
// any amendment is unfolded and names the amendments and their agents, so the
// root can fold or accept specific ones instead of guessing.
func FinishBlocker(targetKey string, amendments []db.ThreatModelAmendment) error {
	open := UnfoldedAmendments(amendments)
	if len(open) == 0 {
		return nil
	}
	ids := make([]string, 0, len(open))
	for _, a := range open {
		ids = append(ids, fmt.Sprintf("%d by %s", a.ID, a.AgentID))
	}
	return fmt.Errorf("threat model %q has %d unfolded amendment(s): %s; fold them into the body or accept each one with a reason",
		targetKey, len(open), strings.Join(ids, ", "))
}

// AcceptAmendmentReason is the operator/root reason that lets an amendment stay
// unfolded at finish. An empty reason is refused: the whole point of the gate is
// that acceptance is a recorded decision, not a click.
func AcceptAmendmentReason(reason string) error {
	if strings.TrimSpace(reason) == "" {
		return fmt.Errorf("accepting an amendment needs a reason")
	}
	return nil
}

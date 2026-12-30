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
	"context"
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
func FoldThreatModel(body string, amendments []*db.ThreatModelAmendment) string {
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
func UnfoldedAmendments(amendments []*db.ThreatModelAmendment) []*db.ThreatModelAmendment {
	var open []*db.ThreatModelAmendment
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
func FinishBlocker(targetKey string, amendments []*db.ThreatModelAmendment) error {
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

// ErrThreatModelNotStored is the named not_found result get_threat_model
// returns. It carries the target key, because a caller that guessed the key
// needs to see which one was looked up before it saves a model under another.
type ThreatModelNotStoredError struct {
	TargetKey string
}

func (e *ThreatModelNotStoredError) Error() string {
	return fmt.Sprintf("no threat model for target %q yet; save one before hunters start (get_threat_model does not create it)", e.TargetKey)
}

// ThreatModelView is what get_threat_model hands back: the body, every
// amendment, and how many are still unfolded so the root knows what finish will
// refuse on.
type ThreatModelView struct {
	TargetKey  string                     `json:"target_key"`
	Body       string                     `json:"body"`
	Amendments []*db.ThreatModelAmendment `json:"amendments"`
	Unfolded   int                        `json:"unfolded"`
	Mode       string                     `json:"mode,omitempty"`
}

// BuildThreatModelView renders the read side (FR-002). A nil model is a named
// not_found, never a create: the only writer is save_threat_model, so a hunter
// cannot invent a model by reading one.
func BuildThreatModelView(model *db.ThreatModel, amendments []*db.ThreatModelAmendment, targetKey string) (ThreatModelView, error) {
	if model == nil {
		return ThreatModelView{}, &ThreatModelNotStoredError{TargetKey: targetKey}
	}
	return ThreatModelView{
		TargetKey:  model.TargetKey,
		Body:       model.Body,
		Amendments: amendments,
		Unfolded:   len(UnfoldedAmendments(amendments)),
		Mode:       model.Mode,
	}, nil
}

// RenderThreatModelText is the text form the tool returns: the body, then the
// amendments that are still unfolded, so reading the model and knowing what
// blocks finish are the same call.
func RenderThreatModelText(v ThreatModelView) string {
	var b strings.Builder
	b.WriteString(fmt.Sprintf("threat model for %q (mode %s)\n\n", v.TargetKey, orDash(v.Mode)))
	b.WriteString(strings.TrimRight(v.Body, "\n"))
	b.WriteString("\n")
	open := UnfoldedAmendments(v.Amendments)
	if len(open) == 0 {
		b.WriteString("\namendments: none unfolded\n")
		return b.String()
	}
	b.WriteString(fmt.Sprintf("\nunfolded amendments (%d):\n", len(open)))
	for _, a := range open {
		b.WriteString(fmt.Sprintf("- %d by %s: %s\n", a.ID, a.AgentID, strings.TrimSpace(a.Body)))
	}
	return b.String()
}

func orDash(s string) string {
	if strings.TrimSpace(s) == "" {
		return "-"
	}
	return s
}

// AmendmentStore is the one store method amend_threat_model needs. Narrow on
// purpose: the tool cannot reach a body writer through this interface, so
// "amend never overwrites the body" is a property of the type it is given.
type AmendmentStore interface {
	AddAmendment(ctx context.Context, modelID int64, agentID, body string) (*db.ThreatModelAmendment, error)
}

// AmendThreatModel appends an addendum attributed to the calling agent (FR-004).
// It refuses an empty addendum and an empty agent id, and it never writes the
// body: SaveThreatModel is the only body writer, and it is not reachable from
// here. A model that does not exist is the same named not_found the read gives,
// so amending never creates a model either.
func AmendThreatModel(ctx context.Context, store AmendmentStore, model *db.ThreatModel, agentID, addendum, targetKey string) (*db.ThreatModelAmendment, error) {
	if model == nil {
		return nil, &ThreatModelNotStoredError{TargetKey: targetKey}
	}
	agentID = strings.TrimSpace(agentID)
	addendum = strings.TrimSpace(addendum)
	if agentID == "" {
		return nil, fmt.Errorf("amending a threat model needs the calling agent id, so the addendum stays attributed")
	}
	if addendum == "" {
		return nil, fmt.Errorf("empty addendum; say what boundary, asset or surface changed")
	}
	return store.AddAmendment(ctx, model.ID, agentID, addendum)
}

package db

// Phase 024 T030: the validation ladder.
//
// The lifecycle column answers "where is this finding in the process". This one
// answers "how strong is the proof", and the two ladders have different rules:
// a finding can be reported while its tier is replay_stable, and a tier can be
// re-attempted without moving the lifecycle back.
//
// Three rules hold whatever the target tier is:
//
//  1. A finder never sets the tier of its own finding, except specialist_validated,
//     which is by definition the finder's own claim.
//  2. No agent path reaches approved or rejected. SetTier refuses those two
//     unconditionally; only DecideTier, called from the authenticated operator
//     endpoint, can set them, and it records the principal that pressed.
//  3. A positive tier never weakens: replay_stable cannot replace poc_verified.
//     A negative tier is new information and passes over any middle tier, which
//     is what a failing retest is.

import "fmt"

// Validation tiers (FR-005).
const (
	TierNone                = ""
	TierSpecialistValidated = "specialist_validated"
	TierPocVerified         = "poc_verified"
	TierReplayStable        = "replay_stable"
	TierNotReproduced       = "not_reproduced"
	TierUnsupported         = "unsupported"
	TierInconclusive        = "inconclusive"
	TierBlocked             = "blocked"
	TierError               = "error"
	TierManualReview        = "manual_review"
	TierApproved            = "approved"
	TierRejected            = "rejected"
)

// validationTiers is the closed set, so a typo is refused rather than stored.
var validationTiers = map[string]bool{
	TierNone: true, TierSpecialistValidated: true, TierPocVerified: true, TierReplayStable: true,
	TierNotReproduced: true, TierUnsupported: true, TierInconclusive: true, TierBlocked: true,
	TierError: true, TierManualReview: true, TierApproved: true, TierRejected: true,
}

// positiveTierRank orders the two proof tiers. poc_verified is the stronger
// claim (an owned canary reached independently); replay_stable is a repeated
// signature and never semantic proof. They are incomparable as kinds of
// evidence, so the only thing the ranking does is stop the weaker one from
// overwriting the stronger.
var positiveTierRank = map[string]int{
	TierReplayStable: 1,
	TierPocVerified:  2,
}

// negativeTiers are the outcomes of a check that did not prove the finding.
// They may replace any middle tier, because a failed retest is new information.
var negativeTiers = map[string]bool{
	TierNotReproduced: true, TierUnsupported: true, TierInconclusive: true, TierBlocked: true, TierError: true,
}

// IsNegativeTier reports whether a tier records a check that did not prove the
// finding. The five are deliberately separate: a target that refused (blocked), a
// check that crashed (error), a retest that did not reproduce (not_reproduced), a
// class no check applies to (unsupported) and a run that could not conclude
// (inconclusive) are five different facts, and collapsing them closes findings
// that are still alive.
func IsNegativeTier(t string) bool { return negativeTiers[t] }

// terminalTiers are the human decision. Nothing moves a finding out of them.
var terminalTiers = map[string]bool{TierApproved: true, TierRejected: true}

// middleTiers are the tiers a validator may set.
var middleTiers = map[string]bool{
	TierPocVerified: true, TierReplayStable: true, TierNotReproduced: true,
	TierUnsupported: true, TierInconclusive: true, TierBlocked: true, TierError: true,
}

// tierTransitions is the ladder. A nil slice is a terminal tier.
var tierTransitions = map[string][]string{
	// A finding with no tier yet can still be checked and come back negative. The
	// five negatives are reachable from here because a validator who tested an
	// unasserted candidate has a real result to record, and refusing it would push
	// them to invent a specialist_validated claim the finder never made. A positive
	// tier still has to start at specialist_validated.
	TierNone:                {TierSpecialistValidated, TierNotReproduced, TierUnsupported, TierInconclusive, TierBlocked, TierError},
	TierSpecialistValidated: {TierPocVerified, TierReplayStable, TierNotReproduced, TierUnsupported, TierInconclusive, TierBlocked, TierError, TierManualReview},
	TierPocVerified:         {TierNotReproduced, TierUnsupported, TierInconclusive, TierBlocked, TierError, TierManualReview},
	TierReplayStable:        {TierPocVerified, TierNotReproduced, TierUnsupported, TierInconclusive, TierBlocked, TierError, TierManualReview},
	TierNotReproduced:       {TierPocVerified, TierReplayStable, TierNotReproduced, TierUnsupported, TierInconclusive, TierBlocked, TierError, TierManualReview},
	TierUnsupported:         {TierPocVerified, TierReplayStable, TierNotReproduced, TierUnsupported, TierInconclusive, TierBlocked, TierError, TierManualReview},
	TierInconclusive:        {TierPocVerified, TierReplayStable, TierNotReproduced, TierUnsupported, TierInconclusive, TierBlocked, TierError, TierManualReview},
	TierBlocked:             {TierPocVerified, TierReplayStable, TierNotReproduced, TierUnsupported, TierInconclusive, TierBlocked, TierError, TierManualReview},
	TierError:               {TierPocVerified, TierReplayStable, TierNotReproduced, TierUnsupported, TierInconclusive, TierBlocked, TierError, TierManualReview},
	TierManualReview:        {TierApproved, TierRejected},
	TierApproved:            nil,
	TierRejected:            nil,
}

// ValidValidationTier reports whether s is a known tier, including the empty
// "no tier yet" value.
func ValidValidationTier(s string) bool { return validationTiers[s] }

// tierLabels are the words a reader sees for a tier, in every export and every
// screen. They exist so the wording is decided once: FR-006 fixes replay_stable's
// phrase, and a label written at each call site is a label that drifts into
// claiming impact.
var tierLabels = map[string]string{
	TierNone:                "",
	TierSpecialistValidated: "a family specialist asserted it for a class it owns",
	TierPocVerified:         "an owner-enrolled canary was reached through the gateway",
	TierReplayStable:        "repeated signature, not semantic proof of impact",
	TierNotReproduced:       "a retest did not reproduce it",
	TierUnsupported:         "no check applies to this class",
	TierInconclusive:        "no objective result was possible",
	TierBlocked:             "the target refused, or the run stopped",
	TierError:               "the check itself failed",
	TierManualReview:        "waiting for a human decision",
	TierApproved:            "approved by an operator",
	TierRejected:            "rejected by an operator",
}

// TierLabel returns the reader-facing words for a tier. An unknown tier gets the
// tier itself rather than an empty string, so a future tier shows up as its name
// instead of vanishing from an export.
func TierLabel(tier string) string {
	if label, ok := tierLabels[tier]; ok {
		return label
	}
	return tier
}

// TierView is the read model the ladder decides on.
type TierView struct {
	ID          int64
	FoundBy     string
	VulnClass   string
	CurrentTier string
}

// tierDecision carries the refusal reason and whether it was a self-validation
// attempt, which Transition records as a violation.
type tierDecision struct {
	allowed        bool
	reason         string
	selfValidation bool
}

// decideTier is the pure check: tier names, terminality, actor, capability,
// monotonicity. It takes the class-ownership answer as a parameter so the db
// package does not import the family manifest and the two stay separable.
func decideTier(f TierView, actor, role, target string, ownsClass, decision bool) tierDecision {
	if !ValidValidationTier(f.CurrentTier) {
		return tierDecision{reason: fmt.Sprintf("unknown current tier %q on finding %d", f.CurrentTier, f.ID)}
	}
	if !ValidValidationTier(target) || target == TierNone {
		return tierDecision{reason: fmt.Sprintf("unknown target tier %q", target)}
	}
	if terminalTiers[f.CurrentTier] {
		return tierDecision{reason: fmt.Sprintf("finding %d is %s; a decided finding does not move again", f.ID, f.CurrentTier)}
	}
	if terminalTiers[target] && !decision {
		// Belt and braces: DecideTier is the only caller allowed to reach these,
		// and this keeps a future caller from reaching them by accident.
		return tierDecision{reason: fmt.Sprintf("%s is a human decision, not a transition", target)}
	}
	if decision && !terminalTiers[target] {
		return tierDecision{reason: fmt.Sprintf("%q is not a human decision", target)}
	}
	if decision {
		// A decision is taken on a finding a validator has finished with, and it
		// needs the reason a reviewer will read a month from now.
		if f.CurrentTier != TierManualReview {
			return tierDecision{reason: fmt.Sprintf("finding %d is %q; only a finding in manual_review can be decided", f.ID, f.CurrentTier)}
		}
		return tierDecision{allowed: true}
	}

	// A finder may not set its own finding's tier beyond its own assertion.
	if target != TierSpecialistValidated && f.FoundBy != "" && actor == f.FoundBy {
		return tierDecision{
			reason:         fmt.Sprintf("self-validation: actor %q recorded finding %d and may not set its tier to %q", actor, f.ID, target),
			selfValidation: true,
		}
	}

	switch target {
	case TierSpecialistValidated:
		// The specialist's own assertion, for a class its family owns.
		if !ownsClass {
			return tierDecision{reason: fmt.Sprintf("role %q does not own class %q, so it cannot assert specialist_validated", role, f.VulnClass)}
		}
		if f.FoundBy != "" && actor != f.FoundBy {
			return tierDecision{reason: fmt.Sprintf("specialist_validated is the finder's own assertion; actor %q did not record finding %d", actor, f.ID)}
		}
	default:
		if middleTiers[target] || target == TierManualReview {
			if !roleHasCapability(role, CapabilityValidate) {
				return tierDecision{reason: fmt.Sprintf("role %q lacks %q capability required for tier %q", role, CapabilityValidate, target)}
			}
		}
	}

	// A positive tier never weakens. A negative tier is new information and
	// passes over any middle tier, which is exactly what a failed retest is.
	if newRank, isPositive := positiveTierRank[target]; isPositive {
		if oldRank, wasPositive := positiveTierRank[f.CurrentTier]; wasPositive && newRank < oldRank {
			return tierDecision{reason: fmt.Sprintf("%s is stronger than %s; a candidate keeps the strongest tier it reached", f.CurrentTier, target)}
		}
	}

	for _, next := range tierTransitions[f.CurrentTier] {
		if next == target {
			return tierDecision{allowed: true}
		}
	}
	return tierDecision{reason: fmt.Sprintf("illegal tier change from %q to %q on finding %d", f.CurrentTier, target, f.ID)}
}

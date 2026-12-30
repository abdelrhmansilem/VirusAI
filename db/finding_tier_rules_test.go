package db

import (
	"strings"
	"testing"
)

// The ladder's rules, tested on the pure decision function: no database, so each
// case is one line of intent and a failure names the rule that broke.
func TestTierRules(t *testing.T) {
	finder := TierView{ID: 7, FoundBy: "hunter-a", VulnClass: "sqli"}

	cases := []struct {
		name    string
		view    TierView
		actor   string
		role    string
		target  string
		owns    bool
		decide  bool
		allowed bool
		reason  string // substring the refusal must carry
	}{
		// The finder's own assertion, for a class its family owns.
		{"the owning finder asserts specialist_validated", finder, "hunter-a", "family-injection", TierSpecialistValidated, true, false, true, ""},
		{"a non-owning family cannot assert it", finder, "hunter-a", "family-api", TierSpecialistValidated, false, false, false, "does not own class"},
		{"a non-finder cannot assert it", finder, "someone-else", "family-injection", TierSpecialistValidated, true, false, false, "the finder's own assertion"},

		// Self-validation: the finder may not set any other tier.
		{"the finder cannot set a middle tier", TierView{ID: 7, FoundBy: "hunter-a", CurrentTier: TierSpecialistValidated}, "hunter-a", "validator", TierPocVerified, false, false, false, "self-validation"},
		{"the finder cannot send it to review", TierView{ID: 7, FoundBy: "hunter-a", CurrentTier: TierSpecialistValidated}, "hunter-a", "validator", TierManualReview, false, false, false, "self-validation"},

		// Capability: a find-only role cannot validate.
		{"a find-only role cannot set a middle tier", TierView{ID: 7, FoundBy: "hunter-a", CurrentTier: TierSpecialistValidated}, "recon-x", "recon", TierReplayStable, false, false, false, "validate"},
		{"a validator sets poc_verified", TierView{ID: 7, FoundBy: "hunter-a", CurrentTier: TierSpecialistValidated}, "validator-b", "validator", TierPocVerified, false, false, true, ""},

		// The positive tiers are ordered.
		{"replay_stable cannot overwrite poc_verified", TierView{ID: 7, FoundBy: "hunter-a", CurrentTier: TierPocVerified}, "validator-b", "validator", TierReplayStable, false, false, false, "strongest tier"},
		{"poc_verified may follow replay_stable", TierView{ID: 7, FoundBy: "hunter-a", CurrentTier: TierReplayStable}, "validator-b", "validator", TierPocVerified, false, false, true, ""},

		// A negative result is new information, not a downgrade.
		{"a failing retest moves poc_verified to not_reproduced", TierView{ID: 7, FoundBy: "hunter-a", CurrentTier: TierPocVerified}, "validator-c", "validator", TierNotReproduced, false, false, true, ""},
		{"a retest may report blocked", TierView{ID: 7, FoundBy: "hunter-a", CurrentTier: TierReplayStable}, "validator-c", "validator", TierBlocked, false, false, true, ""},

		// The human decision is not a transition.
		{"an agent path cannot approve", TierView{ID: 7, CurrentTier: TierManualReview}, "validator-b", "qa", TierApproved, false, false, false, "human decision"},
		{"an agent path cannot reject", TierView{ID: 7, CurrentTier: TierManualReview}, "validator-b", "qa", TierRejected, false, false, false, "human decision"},
		{"a decision from manual_review is allowed", TierView{ID: 7, CurrentTier: TierManualReview}, "operator", "qa", TierApproved, false, true, true, ""},
		{"a decision from a middle tier is not", TierView{ID: 7, CurrentTier: TierPocVerified}, "operator", "qa", TierApproved, false, true, false, "only a finding in manual_review"},
		{"a decision cannot set a middle tier", TierView{ID: 7, CurrentTier: TierManualReview}, "operator", "qa", TierPocVerified, false, true, false, "not a human decision"},

		// Terminal means terminal.
		{"an approved finding does not move", TierView{ID: 7, CurrentTier: TierApproved}, "validator-b", "validator", TierPocVerified, false, false, false, "does not move again"},
		{"a rejected finding does not move", TierView{ID: 7, CurrentTier: TierRejected}, "validator-b", "validator", TierPocVerified, false, false, false, "does not move again"},

		// The ladder itself.
		{"a finding with no tier can only be asserted", TierView{ID: 7}, "validator-b", "validator", TierPocVerified, false, false, false, "illegal tier change"},
		{"a middle tier cannot go back to specialist_validated", TierView{ID: 7, CurrentTier: TierPocVerified}, "hunter-a", "family-injection", TierSpecialistValidated, true, false, false, "illegal tier change"},

		// Bad input.
		{"an unknown current tier is refused", TierView{ID: 7, CurrentTier: "probably_fine"}, "validator-b", "validator", TierPocVerified, false, false, false, "unknown current tier"},
		{"an unknown target tier is refused", TierView{ID: 7, CurrentTier: TierSpecialistValidated}, "validator-b", "validator", "probably_fine", false, false, false, "unknown target tier"},
		{"the empty tier is not a target", TierView{ID: 7, CurrentTier: TierSpecialistValidated}, "validator-b", "validator", TierNone, false, false, false, "unknown target tier"},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			d := decideTier(c.view, c.actor, c.role, c.target, c.owns, c.decide)
			allowed, reason := d.allowed, d.reason
			if allowed != c.allowed {
				t.Fatalf("allowed=%v, want %v (reason %q)", allowed, c.allowed, reason)
			}
			if !c.allowed && c.reason != "" && !strings.Contains(reason, c.reason) {
				t.Fatalf("refusal %q does not mention %q", reason, c.reason)
			}
		})
	}
}

// Every tier the product names is a valid tier, and nothing else is.
func TestTierNamesAreClosed(t *testing.T) {
	for _, tier := range []string{
		TierSpecialistValidated, TierPocVerified, TierReplayStable, TierNotReproduced,
		TierUnsupported, TierInconclusive, TierBlocked, TierError, TierManualReview,
		TierApproved, TierRejected,
	} {
		if !ValidValidationTier(tier) {
			t.Errorf("%q is not a valid tier", tier)
		}
	}
	if !ValidValidationTier(TierNone) {
		t.Error("the empty tier must be valid: it is where a new finding starts")
	}
	if ValidValidationTier("validated") {
		t.Error("the lifecycle state name was accepted as a tier")
	}
}

// 024 T033: the reader-facing words for a tier live in one place, and the phrase
// FR-006 fixes for replay_stable is the one an export or a screen gets.
func TestTierLabels(t *testing.T) {
	for tier := range validationTiers {
		if tier == TierNone {
			if TierLabel(tier) != "" {
				t.Errorf("no tier must have no label, got %q", TierLabel(tier))
			}
			continue
		}
		if TierLabel(tier) == "" {
			t.Errorf("tier %q has no label", tier)
		}
	}
	if got := TierLabel(TierReplayStable); got != "repeated signature, not semantic proof of impact" {
		t.Fatalf("replay_stable label = %q", got)
	}
	if got := TierLabel("some_future_tier"); got != "some_future_tier" {
		t.Fatalf("an unknown tier must read as itself, got %q", got)
	}
}

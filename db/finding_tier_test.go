package db

import (
	"context"
	"strings"
	"testing"
)

// seedTierFinding inserts one finding recorded by "hunter-a" for a class a family
// owns, and returns its id.
func seedTierFinding(t *testing.T, d *DB) int64 {
	t.Helper()
	taskID := seedHuntingTask(t, d)
	var id int64
	if err := d.QueryRowContext(context.Background(), `
INSERT INTO findings(task_id, worker, vulnclass, name, severity, summary, evidence, found_by)
VALUES ($1, 'hunter-a', 'sqli', 'SQL injection in q', 'high', 'summary', 'proof', 'hunter-a')
RETURNING id`, taskID).Scan(&id); err != nil {
		t.Fatalf("seed finding: %v", err)
	}
	return id
}

func tierOf(t *testing.T, d *DB, id int64) string {
	t.Helper()
	var tier string
	if err := d.QueryRowContext(context.Background(), `SELECT validation_tier FROM findings WHERE id=$1`, id).Scan(&tier); err != nil {
		t.Fatal(err)
	}
	return tier
}

// The ladder from a candidate to a decided finding, one step at a time.
func TestTierLadderHappyPath(t *testing.T) {
	d, _ := openBackfillTestDB(t)
	ctx := context.Background()
	id := seedTierFinding(t, d)

	steps := []struct {
		actor, role, target string
		ownsClass           bool
	}{
		{"hunter-a", "family-injection", TierSpecialistValidated, true},
		{"validator-b", "validator", TierPocVerified, false},
		{"validator-b", "validator", TierManualReview, false},
	}
	for _, s := range steps {
		ok, reason, err := d.SetTier(ctx, id, s.actor, s.role, s.target, "test", "", s.ownsClass)
		if err != nil || !ok {
			t.Fatalf("tier %q: ok=%v reason=%q err=%v", s.target, ok, reason, err)
		}
		if got := tierOf(t, d, id); got != s.target {
			t.Fatalf("tier after %q: got %q", s.target, got)
		}
	}

	// The human decision is a different call, with a principal.
	ok, reason, err := d.DecideTier(ctx, id, "operator", "qa", "session:abc123", TierApproved, "looks real", "")
	if err != nil || !ok {
		t.Fatalf("approve: ok=%v reason=%q err=%v", ok, reason, err)
	}
	if got := tierOf(t, d, id); got != TierApproved {
		t.Fatalf("tier after approval: got %q", got)
	}
	// The principal is recorded, not the actor string.
	events, err := d.TierHistory(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	last := events[len(events)-1]
	if last.Principal != "session:abc123" || last.ToTier != TierApproved {
		t.Fatalf("the decision row does not name the principal: %+v", last)
	}
}

// SC-002 on the tier path: the finder cannot move its own finding past its own
// assertion, and the attempt is recorded as a violation.
func TestTierFinderCannotValidateItsOwnFinding(t *testing.T) {
	d, _ := openBackfillTestDB(t)
	ctx := context.Background()
	id := seedTierFinding(t, d)

	if ok, reason, err := d.SetTier(ctx, id, "hunter-a", "family-injection", TierSpecialistValidated, "mine", "", true); err != nil || !ok {
		t.Fatalf("the finder's own assertion should be allowed: ok=%v reason=%q err=%v", ok, reason, err)
	}
	for _, target := range []string{TierPocVerified, TierReplayStable, TierNotReproduced, TierManualReview} {
		ok, reason, err := d.SetTier(ctx, id, "hunter-a", "validator", target, "self", "", false)
		if err != nil {
			t.Fatal(err)
		}
		if ok {
			t.Fatalf("the finder set its own tier to %q", target)
		}
		if !strings.Contains(reason, "self-validation") {
			t.Fatalf("refusal for %q does not name self-validation: %q", target, reason)
		}
	}
	if got := tierOf(t, d, id); got != TierSpecialistValidated {
		t.Fatalf("a refused self-validation changed the tier to %q", got)
	}
	events, err := d.TierHistory(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	violations := 0
	for _, e := range events {
		if e.EventType == "violation" {
			violations++
		}
	}
	if violations != 4 {
		t.Fatalf("violations recorded: want 4, got %d", violations)
	}
}

// No agent path reaches the human decision: SetTier refuses it whatever the
// arguments say.
func TestTierSetTierRefusesTheHumanDecision(t *testing.T) {
	d, _ := openBackfillTestDB(t)
	ctx := context.Background()
	id := seedTierFinding(t, d)
	if ok, _, err := d.SetTier(ctx, id, "hunter-a", "family-injection", TierSpecialistValidated, "mine", "", true); err != nil || !ok {
		t.Fatalf("setup: ok=%v err=%v", ok, err)
	}
	if ok, _, err := d.SetTier(ctx, id, "validator-b", "validator", TierManualReview, "reviewed", "", false); err != nil || !ok {
		t.Fatalf("setup manual_review: ok=%v err=%v", ok, err)
	}
	for _, target := range []string{TierApproved, TierRejected} {
		ok, reason, err := d.SetTier(ctx, id, "validator-b", "qa", target, "trust me", "", false)
		if err != nil {
			t.Fatal(err)
		}
		if ok {
			t.Fatalf("SetTier reached %q", target)
		}
		if !strings.Contains(reason, "human decision") {
			t.Fatalf("refusal for %q does not say it is a human decision: %q", target, reason)
		}
	}
	if got := tierOf(t, d, id); got != TierManualReview {
		t.Fatalf("a refused approval changed the tier to %q", got)
	}
}

// A decision needs someone behind it: an empty principal is refused rather than
// stored as a blank.
func TestTierDecisionNeedsAPrincipal(t *testing.T) {
	d, _ := openBackfillTestDB(t)
	ctx := context.Background()
	id := seedTierFinding(t, d)
	if ok, _, err := d.SetTier(ctx, id, "hunter-a", "family-injection", TierSpecialistValidated, "mine", "", true); err != nil || !ok {
		t.Fatal("setup")
	}
	if ok, _, err := d.SetTier(ctx, id, "validator-b", "validator", TierManualReview, "reviewed", "", false); err != nil || !ok {
		t.Fatal("setup manual_review")
	}
	ok, reason, err := d.DecideTier(ctx, id, "operator", "qa", "   ", TierApproved, "ok", "")
	if err != nil {
		t.Fatal(err)
	}
	if ok || !strings.Contains(reason, "principal") {
		t.Fatalf("a decision with no principal was accepted: ok=%v reason=%q", ok, reason)
	}
	// And DecideTier cannot be used for a non-decision tier.
	if ok, _, err := d.DecideTier(ctx, id, "operator", "qa", "session:x", TierPocVerified, "", ""); err != nil || ok {
		t.Fatalf("DecideTier set a middle tier: ok=%v err=%v", ok, err)
	}
}

// A decided finding does not move again, in either direction.
func TestTierDecidedFindingIsTerminal(t *testing.T) {
	d, _ := openBackfillTestDB(t)
	ctx := context.Background()
	id := seedTierFinding(t, d)
	for _, s := range []struct{ actor, role, target string }{
		{"hunter-a", "family-injection", TierSpecialistValidated},
		{"validator-b", "validator", TierManualReview},
	} {
		if ok, _, err := d.SetTier(ctx, id, s.actor, s.role, s.target, "", "", s.target == TierSpecialistValidated); err != nil || !ok {
			t.Fatalf("setup %q", s.target)
		}
	}
	if ok, _, err := d.DecideTier(ctx, id, "operator", "qa", "session:1", TierRejected, "not real", ""); err != nil || !ok {
		t.Fatal("setup decision")
	}
	if ok, reason, err := d.SetTier(ctx, id, "validator-b", "validator", TierPocVerified, "retest", "", false); err != nil || ok {
		t.Fatalf("a rejected finding moved back to poc_verified: ok=%v reason=%q err=%v", ok, reason, err)
	}
	if ok, _, err := d.DecideTier(ctx, id, "operator", "qa", "session:2", TierApproved, "changed my mind", ""); err != nil || ok {
		t.Fatal("a rejected finding was approved afterwards")
	}
	if got := tierOf(t, d, id); got != TierRejected {
		t.Fatalf("tier is %q after refused changes", got)
	}
}

// The positive tiers are ordered: replay_stable never overwrites poc_verified.
func TestTierPositiveTiersDoNotWeaken(t *testing.T) {
	d, _ := openBackfillTestDB(t)
	ctx := context.Background()
	id := seedTierFinding(t, d)
	for _, s := range []struct {
		actor, role, target string
		owns                bool
	}{
		{"hunter-a", "family-injection", TierSpecialistValidated, true},
		{"validator-b", "validator", TierPocVerified, false},
	} {
		if ok, reason, err := d.SetTier(ctx, id, s.actor, s.role, s.target, "", "", s.owns); err != nil || !ok {
			t.Fatalf("setup %q: %s %v", s.target, reason, err)
		}
	}
	ok, reason, err := d.SetTier(ctx, id, "validator-c", "validator", TierReplayStable, "replay", "", false)
	if err != nil {
		t.Fatal(err)
	}
	if ok {
		t.Fatal("replay_stable overwrote poc_verified")
	}
	if !strings.Contains(reason, "strongest tier") {
		t.Fatalf("refusal does not explain the ordering: %q", reason)
	}
	if got := tierOf(t, d, id); got != TierPocVerified {
		t.Fatalf("tier is %q after the refused downgrade", got)
	}
}

// A failing retest is new information, not a downgrade: poc_verified must be able
// to become not_reproduced.
func TestTierAFailingRetestMovesDownToNotReproduced(t *testing.T) {
	d, _ := openBackfillTestDB(t)
	ctx := context.Background()
	id := seedTierFinding(t, d)
	for _, s := range []struct {
		actor, role, target string
		owns                bool
	}{
		{"hunter-a", "family-injection", TierSpecialistValidated, true},
		{"validator-b", "validator", TierPocVerified, false},
	} {
		if ok, reason, err := d.SetTier(ctx, id, s.actor, s.role, s.target, "", "", s.owns); err != nil || !ok {
			t.Fatalf("setup %q: %s %v", s.target, reason, err)
		}
	}
	ok, reason, err := d.SetTier(ctx, id, "validator-c", "validator", TierNotReproduced, "the canary no longer answers", "", false)
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatalf("a failing retest was refused as a downgrade: %q", reason)
	}
	if got := tierOf(t, d, id); got != TierNotReproduced {
		t.Fatalf("tier is %q after the failing retest", got)
	}
	// And a later working retest climbs back.
	if ok, reason, err := d.SetTier(ctx, id, "validator-c", "validator", TierPocVerified, "answers again", "", false); err != nil || !ok {
		t.Fatalf("a working retest could not restore poc_verified: %s %v", reason, err)
	}
}

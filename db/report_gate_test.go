package db

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"
)

// 024 T035: a report rests on the tier the latest review carries, and no
// automated path reaches approved.
//
// The first half closes the gap T034 named: a positive review that a later
// negative one superseded cannot carry a report, and neither can a tier that no
// review ever set.

func latestValidationReviewID(t *testing.T, d *DB, findingID int64) int64 {
	t.Helper()
	var id int64
	if err := d.QueryRow(`SELECT COALESCE(max(id), 0) FROM finding_reviews WHERE finding_id=$1 AND stage='validation'`, findingID).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if id == 0 {
		t.Fatalf("finding %d has no validation review", findingID)
	}
	return id
}

// positiveReview writes the validation review that carries a replay_stable tier.
func positiveReview(t *testing.T, d *DB, findingID int64) {
	t.Helper()
	// The ladder starts at the finder's own assertion.
	if ok, reason, err := d.SetTier(context.Background(), findingID, "finder", "recon", TierSpecialistValidated, "mine", "[]", true); err != nil || !ok {
		t.Fatalf("specialist_validated: %s %v", reason, err)
	}
	w := &ReviewWrite{
		FindingID: findingID, Actor: "validator-b", Role: "validator", Verdict: "reproduced",
		Tier: TierReplayStable,
		Gates: `[{"name":"replay","result":"pass"},{"name":"impact","result":"pass"},` +
			`{"name":"control","result":"the control returns 200 with no error"}]`,
		Evidence: `[{"kind":"poc","ref":"poc/1"},{"kind":"replay","ref":"clean/1"},{"kind":"control","ref":"control/1"}]`,
		Target:   LifecycleValidated, Reason: "replay reproduced", ValidatedBy: "validator-b",
	}
	if ok, refusal, err := d.WriteReviewAndTransition(context.Background(), w); err != nil || !ok {
		t.Fatalf("positive review: ok=%v refusal=%q err=%v", ok, refusal, err)
	}
}

func citeLatestReview(t *testing.T, d *DB, findingID int64) {
	t.Helper()
	revID := latestValidationReviewID(t, d, findingID)
	if _, err := d.Exec(`UPDATE findings SET report=$1 WHERE id=$2`, "# Report\nValidated by "+ReviewRef(revID), findingID); err != nil {
		t.Fatal(err)
	}
}

// The happy path: the latest review set the tier, so the report may go out.
func TestReportRequiresTheLatestPositiveReview(t *testing.T) {
	d, _ := openBackfillTestDB(t)
	ctx := context.Background()
	marker := fmt.Sprintf("__test_t035_ok_%d__", time.Now().UnixNano())
	defer d.Exec(`DELETE FROM findings WHERE vulnclass=$1`, marker) //nolint:errcheck

	id, _, taskID := buildFindingToState(t, d, marker, LifecycleCritiqued)
	defer d.DeleteTask(taskID) //nolint:errcheck

	positiveReview(t, d, id)
	citeLatestReview(t, d, id)
	ok, reason, err := d.Transition(ctx, id, "reporter", "reporter", LifecycleReported, "", "[]")
	if err != nil || !ok {
		t.Fatalf("report after a positive review: ok=%v reason=%q err=%v", ok, reason, err)
	}
}

// A negative review after the positive one takes the report away: the finding is
// still validated, but nothing carries a positive tier any more.
func TestReportRefusedAfterANegativeReview(t *testing.T) {
	d, _ := openBackfillTestDB(t)
	ctx := context.Background()
	marker := fmt.Sprintf("__test_t035_neg_%d__", time.Now().UnixNano())
	defer d.Exec(`DELETE FROM findings WHERE vulnclass=$1`, marker) //nolint:errcheck

	id, _, taskID := buildFindingToState(t, d, marker, LifecycleCritiqued)
	defer d.DeleteTask(taskID) //nolint:errcheck

	positiveReview(t, d, id)
	citeLatestReview(t, d, id)
	// The retest says it does not reproduce. That is the state a negative review
	// leaves behind (T034 records it without moving the lifecycle): the tier turns
	// negative while the finding stays validated.
	if ok, reason, err := d.SetTier(ctx, id, "validator-c", "validator", TierNotReproduced, "three clean sessions did not reproduce it", `[{"kind":"replay","ref":"clean/retest"}]`, false); err != nil || !ok {
		t.Fatalf("negative tier: ok=%v reason=%q err=%v", ok, reason, err)
	}
	ok, reason, err := d.Transition(ctx, id, "reporter", "reporter", LifecycleReported, "", "[]")
	if err != nil {
		t.Fatal(err)
	}
	if ok {
		t.Fatal("a report was allowed on a finding whose latest review is negative")
	}
	if !strings.Contains(reason, "positive tier") || !strings.Contains(reason, TierNotReproduced) {
		t.Fatalf("the refusal does not name the negative tier: %q", reason)
	}
}

// A tier set outside a review does not carry a report, even when it is positive.
func TestReportRefusedWhenTheTierDidNotComeFromAReview(t *testing.T) {
	d, _ := openBackfillTestDB(t)
	ctx := context.Background()
	marker := fmt.Sprintf("__test_t035_set_%d__", time.Now().UnixNano())
	defer d.Exec(`DELETE FROM findings WHERE vulnclass=$1`, marker) //nolint:errcheck

	id, _, taskID := buildFindingToState(t, d, marker, LifecycleCritiqued)
	defer d.DeleteTask(taskID) //nolint:errcheck

	positiveReview(t, d, id)
	// The tier moves to the stronger claim through the writer, not through a
	// review: the latest review still says replay_stable.
	if ok, reason, err := d.SetTier(ctx, id, "validator-b", "validator", TierPocVerified, "canary answered", "[]", false); err != nil || !ok {
		t.Fatalf("set tier: ok=%v reason=%q err=%v", ok, reason, err)
	}
	citeLatestReview(t, d, id)
	ok, reason, err := d.Transition(ctx, id, "reporter", "reporter", LifecycleReported, "", "[]")
	if err != nil {
		t.Fatal(err)
	}
	if ok {
		t.Fatal("a report was allowed on a tier no review carries")
	}
	if !strings.Contains(reason, "latest validation review") {
		t.Fatalf("the refusal does not name the mismatch: %q", reason)
	}
}

// SC-004: no automated path reaches approved or rejected. The pure matrix is
// small enough to exhaust, so this walks every tier against every target for
// every role and both actor shapes.
func TestNoAutomatedPathToApproved(t *testing.T) {
	tiers := []string{TierNone, TierSpecialistValidated, TierPocVerified, TierReplayStable,
		TierNotReproduced, TierUnsupported, TierInconclusive, TierBlocked, TierError, TierManualReview}
	roles := []string{"recon", "family-injection", "validator", "critic", "reporter", "qa", ""}
	actors := []string{"hunter-a", "validator-b", "operator"}

	for _, current := range tiers {
		for _, role := range roles {
			for _, actor := range actors {
				f := TierView{ID: 1, FoundBy: "hunter-a", VulnClass: "sqli", CurrentTier: current}
				for _, target := range []string{TierApproved, TierRejected} {
					// The agent-facing writer never reaches these, whatever the caller
					// passes: the decision is a separate function that needs a principal.
					if d := decideTier(f, actor, role, target, true, false); d.allowed {
						t.Fatalf("agent path reached %q from %q (role %q actor %q)", target, current, role, actor)
					}
				}
			}
		}
	}

	// And the operator path only from manual_review, with a decision flag.
	for _, current := range tiers {
		f := TierView{ID: 1, FoundBy: "hunter-a", VulnClass: "sqli", CurrentTier: current}
		for _, target := range []string{TierApproved, TierRejected} {
			allowed := decideTier(f, "operator", "qa", target, false, true).allowed
			if current == TierManualReview && !allowed {
				t.Fatalf("a decision from manual_review to %q was refused", target)
			}
			if current != TierManualReview && allowed {
				t.Fatalf("a decision to %q was allowed from %q", target, current)
			}
		}
	}
}

package db

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"
)

// 024 T035b: the superseded-positive case, through the path a validator actually
// takes.
//
// T035 pinned the rule at the transition: a report rests on the tier the latest
// validation review carries, not on any positive review in history. Its test set
// the negative tier through SetTier. The validator does not call SetTier - it
// writes a review - so this is the same case from the review writer, which is
// where a negative result really arrives (T034 records it without moving the
// lifecycle).

// PG: a positive review carries the report; a later negative review, written the
// way a validator writes it, takes it away.
func TestReportRefusedAfterANegativeReviewFromTheWriter(t *testing.T) {
	d, _ := openBackfillTestDB(t)
	ctx := context.Background()
	marker := fmt.Sprintf("__test_t035b_%d__", time.Now().UnixNano())
	defer d.Exec(`DELETE FROM findings WHERE vulnclass=$1`, marker) //nolint:errcheck

	id, _, taskID := buildFindingToState(t, d, marker, LifecycleCritiqued)
	defer d.DeleteTask(taskID) //nolint:errcheck

	positiveReview(t, d, id)
	citeLatestReview(t, d, id)
	// Before the retest, the report is allowed: this is the state the negative
	// review has to take away.
	before, err := d.GetFindingView(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if ok, reason := CanTransition(before, "reporter", "reporter", LifecycleReported); !ok {
		t.Fatalf("report refused before the retest: %q", reason)
	}

	// The validator retests and cannot reproduce it. Target "" is a review that
	// records the outcome without moving the lifecycle.
	w := &ReviewWrite{
		FindingID: id, Actor: "validator-c", Role: "validator", Verdict: "not_reproduced",
		Tier:     TierNotReproduced,
		Evidence: `[{"kind":"replay","ref":"clean/retest-2"}]`,
		Target:   "",
		Reason:   "three clean sessions did not reproduce it",
	}
	if ok, refusal, err := d.WriteReviewAndTransition(ctx, w); err != nil || !ok {
		t.Fatalf("negative review: ok=%v refusal=%q err=%v", ok, refusal, err)
	}

	view, err := d.GetFindingView(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if view.LatestReviewTier != TierNotReproduced {
		t.Fatalf("latest review tier = %q, want %q", view.LatestReviewTier, TierNotReproduced)
	}
	if view.LifecycleState != LifecycleValidated {
		t.Fatalf("a negative review moved the lifecycle to %q", view.LifecycleState)
	}

	ok, reason, err := d.Transition(ctx, id, "reporter", "reporter", LifecycleReported, "", "[]")
	if err != nil {
		t.Fatal(err)
	}
	if ok {
		t.Fatal("a report was allowed after a negative review written by the validator")
	}
	if !strings.Contains(reason, "positive tier") || !strings.Contains(reason, TierNotReproduced) {
		t.Fatalf("the refusal does not name the negative tier: %q", reason)
	}
}

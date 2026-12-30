package db

import (
	"context"
	"strings"
	"testing"
)

// 024 T033: replay_stable is a claim about a replay, and a replay is the
// reproduction plus a control baseline. One without the other is not a replay,
// so the write path refuses it and names the missing half.

func TestReplayAllowsStable(t *testing.T) {
	cases := []struct {
		name     string
		evidence string
		want     bool
		wantWord string
	}{
		{"both halves", `[{"kind":"replay","ref":"clean/1"},{"kind":"control","ref":"control/1"}]`, true, ""},
		{"no control", `[{"kind":"replay","ref":"clean/1"},{"kind":"poc","ref":"poc/1"}]`, false, "control baseline"},
		{"no replay", `[{"kind":"control","ref":"control/1"}]`, false, "exact replay"},
		{"empty evidence", `[]`, false, "exact replay"},
		{"malformed", `not json`, false, "exact replay"},
		{"a ref with no path", `[{"kind":"replay","ref":""},{"kind":"control","ref":"control/1"}]`, false, "exact replay"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ok, reason := replayAllowsStable(tc.evidence)
			if ok != tc.want {
				t.Fatalf("ok=%v want %v (reason %q)", ok, tc.want, reason)
			}
			if tc.wantWord != "" && !strings.Contains(reason, tc.wantWord) {
				t.Fatalf("the refusal does not name %q: %q", tc.wantWord, reason)
			}
		})
	}
}

// Through the writer: a review that asserts replay_stable without a control
// baseline is refused, and nothing is written.
func TestReviewReplayStableNeedsAControl(t *testing.T) {
	d, _ := openBackfillTestDB(t)
	id := pocFinding(t, d)
	w := &ReviewWrite{
		FindingID: id, Actor: "validator-b", Role: "validator", Verdict: "reproduced",
		Tier:     TierReplayStable,
		Gates:    `[{"name":"replay","result":"pass"},{"name":"impact","result":"pass"}]`,
		Evidence: `[{"kind":"poc","ref":"poc/1"},{"kind":"replay","ref":"clean/1"}]`,
		Target:   LifecycleValidated, Reason: "replay reproduced", ValidatedBy: "validator-b",
	}
	ok, refusal, err := d.WriteReviewAndTransition(context.Background(), w)
	if err != nil {
		t.Fatal(err)
	}
	if ok {
		t.Fatal("replay_stable was accepted without a control baseline")
	}
	if !strings.Contains(refusal, "control baseline") {
		t.Fatalf("refusal = %q", refusal)
	}
	if got := tierOf(t, d, id); got != TierSpecialistValidated {
		t.Fatalf("the tier moved on a refused claim: %q", got)
	}
	rows, err := d.ListFindingReviews(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		if r.Stage == "validation" {
			t.Fatalf("a refused claim wrote a validation row: %+v", r)
		}
	}
}

// With both halves the claim stands.
func TestReviewReplayStableWithBothHalves(t *testing.T) {
	d, _ := openBackfillTestDB(t)
	id := pocFinding(t, d)
	w := &ReviewWrite{
		FindingID: id, Actor: "validator-b", Role: "validator", Verdict: "reproduced",
		Tier: TierReplayStable,
		Gates: `[{"name":"replay","result":"pass"},{"name":"impact","result":"pass"},` +
			`{"name":"control","result":"the control returns 200 with no error"}]`,
		Evidence: `[{"kind":"poc","ref":"poc/1"},{"kind":"replay","ref":"clean/1"},{"kind":"control","ref":"control/1"}]`,
		Target:   LifecycleValidated, Reason: "replay reproduced", ValidatedBy: "validator-b",
	}
	ok, refusal, err := d.WriteReviewAndTransition(context.Background(), w)
	if err != nil || !ok {
		t.Fatalf("ok=%v refusal=%q err=%v", ok, refusal, err)
	}
	if got := tierOf(t, d, id); got != TierReplayStable {
		t.Fatalf("tier = %q", got)
	}
}

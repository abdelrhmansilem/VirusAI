package db

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"testing"
	"time"
)

// The review writer shares transitionInTx with Transition. These tests prove
// the review row is written in the SAME transaction as the state change, and
// that a refused review leaves no orphan row.

func reviewMarker(tag string) string {
	return fmt.Sprintf("__test_review_%s_%d__", tag, time.Now().UnixNano())
}

func TestReviewCritiqueAtomic(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		t.Skipf("postgres unavailable: %v", err)
	}
	defer d.Close()
	ctx := context.Background()
	marker := reviewMarker("critique")
	defer d.Exec(`DELETE FROM findings WHERE vulnclass=$1`, marker)
	id, _, taskID := buildFindingToState(t, d, marker, LifecycleCandidate)
	defer d.DeleteTask(taskID)

	ok, reason, err := d.WriteReviewAndTransition(ctx, &ReviewWrite{
		FindingID: id, Actor: "critic-actor", Role: "critic", Verdict: "survives",
		KillConditions: `[{"condition":"clean-session repro fails"}]`,
		Target:         LifecycleCritiqued, Reason: "critique complete",
	})
	if err != nil || !ok {
		t.Fatalf("critique: ok=%v reason=%q err=%v", ok, reason, err)
	}
	v, err := d.GetFindingView(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if v.LifecycleState != LifecycleCritiqued || !v.HasCritique || !v.HasCritiqueKill {
		t.Fatalf("post-critique view: %+v", v)
	}
	reviews, err := d.ListFindingReviews(ctx, id)
	if err != nil || len(reviews) != 1 {
		t.Fatalf("reviews=%d err=%v", len(reviews), err)
	}
	if reviews[0].Stage != "critique" || reviews[0].Reviewer != "critic-actor" || reviews[0].Role != "critic" {
		t.Fatalf("review row mismatch: %+v", reviews[0])
	}
	events, err := d.ListFindingEvents(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	var transitions int
	for _, e := range events {
		if e.EventType == "transition" && e.ToState == LifecycleCritiqued {
			transitions++
		}
	}
	if transitions != 1 {
		t.Fatalf("want exactly one critique transition event, got %d", transitions)
	}
}

func TestReviewValidationAtomic(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		t.Skipf("postgres unavailable: %v", err)
	}
	defer d.Close()
	ctx := context.Background()
	marker := reviewMarker("validation")
	defer d.Exec(`DELETE FROM findings WHERE vulnclass=$1`, marker)
	id, _, taskID := buildFindingToState(t, d, marker, LifecycleCritiqued)
	defer d.DeleteTask(taskID)

	ok, reason, err := d.WriteReviewAndTransition(ctx, &ReviewWrite{
		FindingID: id, Actor: "validator-actor", Role: "validator", Verdict: "reproduced",
		Gates:    `[{"name":"replay","result":"pass"},{"name":"impact","result":"pass"}]`,
		Evidence: `[{"kind":"poc","ref":"poc/1"},{"kind":"replay","ref":"clean-session/1"}]`,
		Target:   LifecycleValidated, Reason: "validated on clean session",
	})
	if err != nil || !ok {
		t.Fatalf("validate: ok=%v reason=%q err=%v", ok, reason, err)
	}
	v, err := d.GetFindingView(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if v.LifecycleState != LifecycleValidated || !v.HasValidation || !v.HasValidationProof {
		t.Fatalf("post-validation view: %+v", v)
	}
	reviews, err := d.ListFindingReviews(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	var val FindingReview
	for _, r := range reviews {
		if r.Stage == "validation" {
			val = r
			break
		}
	}
	if val.Stage != "validation" || !strings.Contains(val.Gates, "impact") ||
		!strings.Contains(val.Evidence, "clean-session") {
		t.Fatalf("validation row missing or mismatched: %+v", reviews)
	}
}

func TestReviewSelfValidationWritesViolationNoRow(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		t.Skipf("postgres unavailable: %v", err)
	}
	defer d.Close()
	ctx := context.Background()
	marker := reviewMarker("selfval")
	defer d.Exec(`DELETE FROM findings WHERE vulnclass=$1`, marker)
	id, _, taskID := buildFindingToState(t, d, marker, LifecycleCandidate)
	defer d.DeleteTask(taskID)

	// found_by is "finder" (set by buildFindingToState); the finder attempts its
	// own review with an otherwise-valid critique row.
	ok, reason, err := d.WriteReviewAndTransition(ctx, &ReviewWrite{
		FindingID: id, Actor: "finder", Role: "validator", Verdict: "survives",
		KillConditions: `[{"condition":"anything"}]`,
		Target:         LifecycleCritiqued, Reason: "my own finding",
	})
	if err != nil || ok {
		t.Fatalf("self-review: ok=%v reason=%q err=%v", ok, reason, err)
	}
	if !strings.Contains(reason, "self-validation") {
		t.Fatalf("reason must name self-validation: %q", reason)
	}
	v, _ := d.GetFindingView(ctx, id)
	if v.LifecycleState != LifecycleCandidate {
		t.Fatalf("state changed on self-review: %q", v.LifecycleState)
	}
	// The pre-check skips the review row so a finder cannot plant a validation
	// artifact; only the FR-011 violation event is committed.
	reviews, _ := d.ListFindingReviews(ctx, id)
	if len(reviews) != 0 {
		t.Fatalf("self-review planted a review row: %d", len(reviews))
	}
	events, _ := d.ListFindingEvents(ctx, id)
	var violations int
	for _, e := range events {
		if e.EventType == "violation" {
			violations++
		}
	}
	if violations != 1 {
		t.Fatalf("want one violation event, got %d", violations)
	}
}

func TestReviewRefusedLeavesNoOrphanRow(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		t.Skipf("postgres unavailable: %v", err)
	}
	defer d.Close()
	ctx := context.Background()
	marker := reviewMarker("nocap")
	defer d.Exec(`DELETE FROM findings WHERE vulnclass=$1`, marker)
	id, _, taskID := buildFindingToState(t, d, marker, LifecycleCandidate)
	defer d.DeleteTask(taskID)

	// A finder role lacks validate: decide() refuses before any row is written.
	ok, reason, err := d.WriteReviewAndTransition(ctx, &ReviewWrite{
		FindingID: id, Actor: "peer", Role: "recon", Verdict: "survives",
		KillConditions: `[{"condition":"anything"}]`,
		Target:         LifecycleCritiqued, Reason: "nope",
	})
	if err != nil || ok || !strings.Contains(reason, "capability") {
		t.Fatalf("no-cap review: ok=%v reason=%q err=%v", ok, reason, err)
	}
	reviews, _ := d.ListFindingReviews(ctx, id)
	if len(reviews) != 0 {
		t.Fatalf("orphan review row on refusal: %d", len(reviews))
	}
	events, _ := d.ListFindingEvents(ctx, id)
	for _, e := range events {
		if e.EventType == "violation" {
			t.Fatalf("plain capability refusal must not emit a violation: %+v", e)
		}
	}
}
func TestReviewWritesValidatedBy(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		t.Skipf("postgres unavailable: %v", err)
	}
	defer d.Close()
	ctx := context.Background()

	// A critique-only review must leave validated_by NULL.
	m1 := reviewMarker("vb-critique")
	id1, _, taskID1 := buildFindingToState(t, d, m1, LifecycleCandidate)
	defer d.DeleteTask(taskID1)
	if ok, reason, err := d.WriteReviewAndTransition(ctx, &ReviewWrite{
		FindingID: id1, Actor: "critic-actor", Role: "critic", Verdict: "survives",
		KillConditions: `[{"condition":"x"}]`, Target: LifecycleCritiqued, Reason: "critique",
	}); err != nil || !ok {
		t.Fatalf("critique: ok=%v reason=%q err=%v", ok, reason, err)
	}
	var vb sql.NullString
	if err := d.QueryRow(`SELECT validated_by FROM findings WHERE id=$1`, id1).Scan(&vb); err != nil {
		t.Fatal(err)
	}
	if vb.Valid {
		t.Fatalf("critique-only review must leave validated_by NULL, got %q", vb.String)
	}

	// A validation review writes the validator actor in the same tx.
	m2 := reviewMarker("vb-validation")
	id2, _, taskID2 := buildFindingToState(t, d, m2, LifecycleCritiqued)
	defer d.DeleteTask(taskID2)
	if ok, reason, err := d.WriteReviewAndTransition(ctx, &ReviewWrite{
		FindingID: id2, Actor: "validator-actor", Role: "validator", Verdict: "reproduced",
		Gates:    `[{"name":"replay","result":"pass"},{"name":"impact","result":"pass"}]`,
		Evidence: `[{"kind":"poc","ref":"poc/1"},{"kind":"replay","ref":"clean/1"}]`,
		Target:   LifecycleValidated, Reason: "validated", ValidatedBy: "validator-actor",
	}); err != nil || !ok {
		t.Fatalf("validation: ok=%v reason=%q err=%v", ok, reason, err)
	}
	if err := d.QueryRow(`SELECT validated_by FROM findings WHERE id=$1`, id2).Scan(&vb); err != nil {
		t.Fatal(err)
	}
	if !vb.Valid || vb.String != "validator-actor" {
		t.Fatalf("validated_by = %+v, want validator-actor", vb)
	}
}

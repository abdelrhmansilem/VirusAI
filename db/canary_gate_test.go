package db

import (
	"context"
	"strings"
	"testing"
	"time"
)

// 024 T032: poc_verified rests on an owner-enrolled canary. Without one the
// review still stands, but it makes no tier claim and the finding says why.

// pocFinding is a finding whose finder already asserted specialist_validated, so
// the ladder allows a validator to reach a proof tier.
func pocFinding(t *testing.T, d *DB) int64 {
	t.Helper()
	id := seedTierFinding(t, d)
	ctx := context.Background()
	if err := d.AttachFindingEvidence(ctx, id, "tool", "recon", "path", "poc/0", LifecycleDraft); err != nil {
		t.Fatalf("attach evidence: %v", err)
	}
	if ok, reason, err := d.Transition(ctx, id, "tool", "recon", LifecycleCandidate, "evidence attached", "[]"); err != nil || !ok {
		t.Fatalf("candidate: ok=%v reason=%q err=%v", ok, reason, err)
	}
	if ok, reason, err := d.SetTier(ctx, id, "hunter-a", "family-injection", TierSpecialistValidated, "mine", "[]", true); err != nil || !ok {
		t.Fatalf("specialist_validated: %s %v", reason, err)
	}
	// The lifecycle needs its critique before a validation can be written.
	if ok, refusal, err := d.WriteReviewAndTransition(ctx, &ReviewWrite{
		FindingID: id, Actor: "critic-c", Role: "validator", Verdict: "survives",
		KillConditions: `[{"condition":"the canary stops answering"}]`,
		Evidence:       `[{"kind":"path","ref":"critique/1.txt"}]`,
		Target:         LifecycleCritiqued, Reason: "critique survives",
	}); err != nil || !ok {
		t.Fatalf("critique: ok=%v refusal=%q err=%v", ok, refusal, err)
	}
	return id
}

func findingTaskID(t *testing.T, d *DB, id int64) int64 {
	t.Helper()
	var taskID int64
	if err := d.QueryRowContext(context.Background(), `SELECT COALESCE(task_id, 0) FROM findings WHERE id=$1`, id).Scan(&taskID); err != nil {
		t.Fatal(err)
	}
	return taskID
}

// allowFetch records what the guard would have recorded for an allowed tool call
// whose command reaches host, at ts.
func allowFetch(t *testing.T, d *DB, taskID int64, ts int64, command string) {
	t.Helper()
	if err := d.InsertGuardAudit(context.Background(), taskID, ts, "WebFetch", "allow", "", command); err != nil {
		t.Fatal(err)
	}
}

func pocBlockedReason(t *testing.T, d *DB, id int64) string {
	t.Helper()
	var reason string
	if err := d.QueryRowContext(context.Background(), `SELECT poc_blocked_reason FROM findings WHERE id=$1`, id).Scan(&reason); err != nil {
		t.Fatal(err)
	}
	return reason
}

// validateAtPoc runs one validation review that claims poc_verified.
func validateAtPoc(t *testing.T, d *DB, id int64, canaryID int64) *ReviewWrite {
	t.Helper()
	w := &ReviewWrite{
		FindingID: id, Actor: "validator-b", Role: "validator", Verdict: "reproduced",
		Tier: TierPocVerified, CanaryID: canaryID,
		Gates:    `[{"name":"replay","result":"pass"},{"name":"impact","result":"pass"}]`,
		Evidence: `[{"kind":"poc","ref":"poc/1"},{"kind":"replay","ref":"clean/1"},{"kind":"gateway_fetch","ref":"gateway/1"}]`,
		Target:   LifecycleValidated, Reason: "canary answered from an independent host", ValidatedBy: "validator-b",
	}
	if ok, refusal, err := d.WriteReviewAndTransition(context.Background(), w); err != nil || !ok {
		t.Fatalf("review: ok=%v refusal=%q err=%v", ok, refusal, err)
	}
	return w
}

// A live canary enrolled engine-wide backs the claim.
func TestPocVerifiedWithAnEnrolledCanary(t *testing.T) {
	d, _ := openBackfillTestDB(t)
	ctx := context.Background()
	t.Cleanup(func() { _, _ = d.Exec(`DELETE FROM canaries WHERE host='poc.example.test'`) })
	id := pocFinding(t, d)
	c, err := d.EnrollCanary(ctx, CanaryEnroll{Host: "poc.example.test", Path: "/p", Token: "poc-token-00001", Actor: "subject=owner"})
	if err != nil {
		t.Fatal(err)
	}

	allowFetch(t, d, findingTaskID(t, d, id), time.Now().Unix(), "curl -s https://poc.example.test/p")

	w := validateAtPoc(t, d, id, c.ID)
	if w.PocBlocked != "" {
		t.Fatalf("a live canary with a recorded fetch was blocked: %q", w.PocBlocked)
	}
	if got := tierOf(t, d, id); got != TierPocVerified {
		t.Fatalf("tier = %q, want poc_verified", got)
	}
	if got := pocBlockedReason(t, d, id); got != "" {
		t.Fatalf("poc_blocked_reason = %q after a successful claim", got)
	}
	rows, err := d.ListFindingReviews(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	last := rows[len(rows)-1]
	if last.Tier != TierPocVerified {
		t.Fatalf("review row tier = %q", last.Tier)
	}
	if !strings.Contains(last.Evidence, "gateway_fetch") {
		t.Fatalf("the gateway fetch is not in the row's evidence: %s", last.Evidence)
	}
}

// No canary id: the review stands, the tier claim does not, and the finding
// records the reason in its own field instead of being silently capped.
func TestPocVerifiedWithoutACanaryIsRecorded(t *testing.T) {
	d, _ := openBackfillTestDB(t)
	ctx := context.Background()
	id := pocFinding(t, d)

	w := validateAtPoc(t, d, id, 0)
	if !strings.Contains(w.PocBlocked, "enrolled canary") {
		t.Fatalf("blocked reason = %q", w.PocBlocked)
	}
	if got := tierOf(t, d, id); got != TierSpecialistValidated {
		t.Fatalf("the tier moved without a canary: %q", got)
	}
	if got := pocBlockedReason(t, d, id); !strings.Contains(got, "enrolled canary") {
		t.Fatalf("poc_blocked_reason = %q", got)
	}
	rows, err := d.ListFindingReviews(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	last := rows[len(rows)-1]
	if last.Stage != "validation" || last.Tier != "" {
		t.Fatalf("the review row should stand without a tier claim: %+v", last)
	}
}

// A revoked canary cannot back a claim, and the reason names it.
func TestPocVerifiedWithARevokedCanary(t *testing.T) {
	d, _ := openBackfillTestDB(t)
	ctx := context.Background()
	t.Cleanup(func() { _, _ = d.Exec(`DELETE FROM canaries WHERE host='revoked-poc.example.test'`) })
	id := pocFinding(t, d)
	c, err := d.EnrollCanary(ctx, CanaryEnroll{Host: "revoked-poc.example.test", Token: "revoked-token-1", Actor: "op"})
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := d.RevokeCanary(ctx, c.ID, "op"); err != nil || !ok {
		t.Fatalf("revoke: ok=%v err=%v", ok, err)
	}

	w := validateAtPoc(t, d, id, c.ID)
	if !strings.Contains(w.PocBlocked, "revoked") {
		t.Fatalf("blocked reason = %q", w.PocBlocked)
	}
	if got := tierOf(t, d, id); got != TierSpecialistValidated {
		t.Fatalf("a revoked canary moved the tier to %q", got)
	}
}

// A canary enrolled for another engagement cannot verify this finding.
func TestPocVerifiedWithACanaryFromAnotherEngagement(t *testing.T) {
	d, _ := openBackfillTestDB(t)
	ctx := context.Background()
	t.Cleanup(func() { _, _ = d.Exec(`DELETE FROM canaries WHERE host='other-task.example.test'`) })
	id := pocFinding(t, d)
	otherTask := seedHuntingTask(t, d)
	c, err := d.EnrollCanary(ctx, CanaryEnroll{Host: "other-task.example.test", Token: "other-task-token", TaskID: otherTask, Actor: "op"})
	if err != nil {
		t.Fatal(err)
	}

	w := validateAtPoc(t, d, id, c.ID)
	if !strings.Contains(w.PocBlocked, "another engagement") {
		t.Fatalf("blocked reason = %q", w.PocBlocked)
	}
	if got := tierOf(t, d, id); got != TierSpecialistValidated {
		t.Fatalf("a foreign canary moved the tier to %q", got)
	}
}

// An id that was never enrolled is refused with its own reason.
func TestPocVerifiedWithAnUnknownCanary(t *testing.T) {
	d, _ := openBackfillTestDB(t)
	id := pocFinding(t, d)
	w := validateAtPoc(t, d, id, 999999)
	if !strings.Contains(w.PocBlocked, "not enrolled") {
		t.Fatalf("blocked reason = %q", w.PocBlocked)
	}
	if got := tierOf(t, d, id); got != TierSpecialistValidated {
		t.Fatalf("an unknown canary moved the tier to %q", got)
	}
}

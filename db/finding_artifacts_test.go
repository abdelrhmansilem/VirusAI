package db

import (
	"context"
	"strings"
	"testing"
)

// T013 / 019 FR-011: a validation review has to carry a proof of concept AND a
// clean-session replay. One artifact plus two gates used to be enough, which let
// a validator record a replay alone and have the finding treated as proven.
func TestReporterNeedsReplay(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		t.Skipf("postgres unavailable (%v)", err)
	}
	ctx := context.Background()
	task, err := d.CreateTask("019d artifact kinds", "goal", nil, 0, 300)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = d.Exec(`DELETE FROM tasks WHERE id=$1`, task.ID) })
	taskID := task.ID

	id := newLifecycleFinding(t, d, "artifact-kinds", "finder", taskID)
	attachEvidenceEvent(t, d, id, `[{"kind":"path","ref":"poc/1"}]`)
	if ok, reason, err := d.Transition(ctx, id, "tool", "recon", LifecycleCandidate, "evidence", "[]"); err != nil || !ok {
		t.Fatalf("candidate: ok=%v reason=%q err=%v", ok, reason, err)
	}
	if _, err := d.Exec(`
INSERT INTO finding_reviews(finding_id, stage, verdict, reviewer, role, kill_conditions, gates, evidence)
VALUES ($1, 'critique', 'survives', 'critic-1', 'critic', $2, '[]', '[]')`, id,
		`[{"condition":"what would kill it"}]`); err != nil {
		t.Fatal(err)
	}
	if ok, reason, err := d.Transition(ctx, id, "peer", "validator", LifecycleCritiqued, "critique", "[]"); err != nil || !ok {
		t.Fatalf("critiqued: ok=%v reason=%q err=%v", ok, reason, err)
	}

	gates := `[{"name":"replay","result":"pass"},{"name":"impact","result":"pass"}]`
	// A PoC alone: the finding is real but nothing shows it reproduces.
	if _, err := d.Exec(`
INSERT INTO finding_reviews(finding_id, stage, verdict, reviewer, role, kill_conditions, gates, evidence)
VALUES ($1, 'validation', 'reproduced', 'validator-1', 'validator', '[]', $2, $3)`, id,
		gates, `[{"kind":"poc","ref":"poc/1"}]`); err != nil {
		t.Fatal(err)
	}
	ok, reason, err := d.Transition(ctx, id, "validator-1", "validator", LifecycleValidated, "validated", "[]")
	if err != nil {
		t.Fatal(err)
	}
	if ok {
		t.Fatal("a PoC without a clean-session replay was accepted as validation")
	}
	if !strings.Contains(reason, "clean-session replay") {
		t.Fatalf("refusal does not say what is missing: %q", reason)
	}

	// A replay alone: it reproduces, but nothing shows what was reproduced.
	if _, err := d.Exec(`
INSERT INTO finding_reviews(finding_id, stage, verdict, reviewer, role, kill_conditions, gates, evidence)
VALUES ($1, 'validation', 'reproduced', 'validator-2', 'validator', '[]', $2, $3)`, id,
		gates, `[{"kind":"replay","ref":"clean/1"}]`); err != nil {
		t.Fatal(err)
	}
	ok, reason, err = d.Transition(ctx, id, "validator-2", "validator", LifecycleValidated, "validated", "[]")
	if err != nil {
		t.Fatal(err)
	}
	if ok {
		t.Fatal("a clean-session replay without a PoC was accepted as validation")
	}

	// Both kinds, in one review: now it validates.
	if _, err := d.Exec(`
INSERT INTO finding_reviews(finding_id, stage, verdict, reviewer, role, kill_conditions, gates, evidence)
VALUES ($1, 'validation', 'reproduced', 'validator-3', 'validator', '[]', $2, $3)`, id,
		gates, `[{"kind":"poc","ref":"poc/1"},{"kind":"replay","ref":"clean/1"}]`); err != nil {
		t.Fatal(err)
	}
	ok, reason, err = d.Transition(ctx, id, "validator-3", "validator", LifecycleValidated, "validated", "[]")
	if err != nil || !ok {
		t.Fatalf("both artifacts refused: ok=%v reason=%q err=%v", ok, reason, err)
	}

	// Two gates are still required: both artifacts with one gate is refused.
	id2 := newLifecycleFinding(t, d, "artifact-kinds-gates", "finder", taskID)
	attachEvidenceEvent(t, d, id2, `[{"kind":"path","ref":"poc/1"}]`)
	if ok, _, err := d.Transition(ctx, id2, "tool", "recon", LifecycleCandidate, "evidence", "[]"); err != nil || !ok {
		t.Fatalf("candidate 2: ok=%v err=%v", ok, err)
	}
	if _, err := d.Exec(`
INSERT INTO finding_reviews(finding_id, stage, verdict, reviewer, role, kill_conditions, gates, evidence)
VALUES ($1, 'critique', 'survives', 'critic-1', 'critic', $2, '[]', '[]')`, id2,
		`[{"condition":"what would kill it"}]`); err != nil {
		t.Fatal(err)
	}
	if ok, _, err := d.Transition(ctx, id2, "peer", "validator", LifecycleCritiqued, "critique", "[]"); err != nil || !ok {
		t.Fatalf("critiqued 2: ok=%v err=%v", ok, err)
	}
	if _, err := d.Exec(`
INSERT INTO finding_reviews(finding_id, stage, verdict, reviewer, role, kill_conditions, gates, evidence)
VALUES ($1, 'validation', 'reproduced', 'validator-4', 'validator', '[]', $2, $3)`, id2,
		`[{"name":"replay","result":"pass"}]`, `[{"kind":"poc","ref":"poc/1"},{"kind":"replay","ref":"clean/1"}]`); err != nil {
		t.Fatal(err)
	}
	ok, reason, err = d.Transition(ctx, id2, "validator-4", "validator", LifecycleValidated, "validated", "[]")
	if err != nil {
		t.Fatal(err)
	}
	if ok {
		t.Fatalf("one gate was enough with both artifacts: %q", reason)
	}
}

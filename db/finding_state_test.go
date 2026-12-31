package db

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"
)

func transitionRoleFor(target string) string {
	switch target {
	case LifecycleCritiqued, LifecycleValidated, LifecycleRejected:
		return "validator"
	case LifecycleReported:
		return "reporter"
	default:
		return "recon"
	}
}

// TestCanTransitionMatrix enumerates ALL 36 (from, target) pairs. Each fixture
// satisfies every plan.md section 5 prerequisite, so only the state + actor +
// role decision determines the expected result.
func TestCanTransitionMatrix(t *testing.T) {
	allowed := map[string]map[string]bool{
		LifecycleDraft:     {LifecycleCandidate: true},
		LifecycleCandidate: {LifecycleCritiqued: true, LifecycleRejected: true},
		LifecycleCritiqued: {LifecycleValidated: true, LifecycleRejected: true},
		LifecycleValidated: {LifecycleReported: true},
		LifecycleRejected:  {},
		LifecycleReported:  {},
	}
	count := 0
	for _, from := range lifecycleStates {
		for _, target := range lifecycleStates {
			count++
			// A positive tier, agreed by the latest review: reporting needs one
			// (024 T035), and the matrix is about the state machine, not about the
			// tier prerequisite - TestReportedRequiresAPositiveTier covers that.
			f := FindingView{
				ID: 7, TaskID: 42, FoundBy: "finder", LifecycleState: from,
				EvidenceCount: 1, HasCritique: true, HasValidation: true,
				HasCritiqueKill: true, HasValidationProof: true, HasReportRef: true,
				CurrentTier: TierPocVerified, LatestReviewTier: TierPocVerified,
			}
			got, reason := CanTransition(f, "peer-agent", transitionRoleFor(target), target)
			want := allowed[from][target]
			if got != want {
				t.Errorf("%s -> %s: allow=%v (reason %q), want %v", from, target, got, reason, want)
			}
			if !got && reason == "" {
				t.Errorf("%s -> %s: refusal must carry a reason", from, target)
			}
		}
	}
	if count != 36 {
		t.Fatalf("enumerated %d pairs, want 36", count)
	}
}

func newLifecycleFinding(t *testing.T, d *DB, marker, foundBy string, taskID int64) int64 {
	t.Helper()
	id, err := d.AddFinding(taskID, 0, marker, "", SeverityHigh, "lifecycle", "poc", foundBy, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec(`UPDATE findings SET found_by=$1 WHERE id=$2`, foundBy, id); err != nil {
		t.Fatal(err)
	}
	return id
}

// attachEvidenceEvent models B2's attach_evidence tool: an event whose evidence
// JSON array carries a file-path / tool-call artifact.
func attachEvidenceEvent(t *testing.T, d *DB, id int64, evidenceJSON string) {
	t.Helper()
	_, err := d.Exec(`
INSERT INTO finding_events(finding_id, event_type, to_state, actor, evidence)
VALUES ($1, 'evidence', $2, 'tool', $3)`, id, LifecycleDraft, evidenceJSON)
	if err != nil {
		t.Fatal(err)
	}
}

func moveToCandidate(t *testing.T, d *DB, id int64) {
	t.Helper()
	attachEvidenceEvent(t, d, id, `[{"kind":"path","ref":"poc/1"}]`)
	ok, reason, err := d.Transition(context.Background(), id, "tool", "recon", LifecycleCandidate,
		"evidence attached", "[]")
	if err != nil || !ok {
		t.Fatalf("draft -> candidate: ok=%v reason=%q err=%v", ok, reason, err)
	}
}

// buildFindingToState drives a finding through the full prerequisite chain up
// to stopAt. It returns (findingID, validationReviewID, taskID).
func buildFindingToState(t *testing.T, d *DB, marker, stopAt string) (int64, int64, int64) {
	t.Helper()
	ctx := context.Background()
	task, err := d.CreateTask("prereq chain", "goal", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	id := newLifecycleFinding(t, d, marker, "finder", task.ID)
	attachEvidenceEvent(t, d, id, `[{"kind":"path","ref":"poc/1"}]`)
	if stopAt == LifecycleDraft {
		return id, 0, task.ID
	}
	if ok, reason, err := d.Transition(ctx, id, "tool", "recon", LifecycleCandidate, "evidence", "[]"); err != nil || !ok {
		t.Fatalf("drive to candidate: ok=%v reason=%q err=%v", ok, reason, err)
	}
	if stopAt == LifecycleCandidate {
		return id, 0, task.ID
	}
	if _, err := d.Exec(`
INSERT INTO finding_reviews(finding_id, stage, verdict, reviewer, role, kill_conditions, gates, evidence)
VALUES ($1, 'critique', 'survives', 'critic-1', 'critic', $2, '[]', '[]')`, id,
		`[{"condition":"what would kill it"}]`); err != nil {
		t.Fatal(err)
	}
	if ok, reason, err := d.Transition(ctx, id, "peer", "validator", LifecycleCritiqued, "critique", "[]"); err != nil || !ok {
		t.Fatalf("drive to critiqued: ok=%v reason=%q err=%v", ok, reason, err)
	}
	if stopAt == LifecycleCritiqued {
		return id, 0, task.ID
	}
	var validationID int64
	if err := d.QueryRow(`
INSERT INTO finding_reviews(finding_id, stage, verdict, reviewer, role, evidence, gates, kill_conditions)
VALUES ($1, 'validation', 'reproduced', 'validator-1', 'validator', $2, $3, '[]') RETURNING id`, id,
		`[{"kind":"poc","ref":"poc/1"},{"kind":"replay","ref":"clean-session/1"}]`,
		`[{"name":"replay","result":"pass"},{"name":"impact","result":"pass"}]`).Scan(&validationID); err != nil {
		t.Fatal(err)
	}
	if ok, reason, err := d.Transition(ctx, id, "peer", "validator", LifecycleValidated, "validated", "[]"); err != nil || !ok {
		t.Fatalf("drive to validated: ok=%v reason=%q err=%v", ok, reason, err)
	}
	return id, validationID, task.ID
}

func TestTransitionSelfValidationWritesViolationEvent(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		t.Skipf("postgres unavailable (%v) - skipping", err)
	}
	defer d.Close()
	ctx := context.Background()
	marker := fmt.Sprintf("__test_lifecycle_selfval_%d__", time.Now().UnixNano())
	defer d.Exec(`DELETE FROM findings WHERE vulnclass=$1`, marker) //nolint:errcheck

	task, err := d.CreateTask("self-validation", "goal", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer d.DeleteTask(task.ID) //nolint:errcheck

	id := newLifecycleFinding(t, d, marker, "finder", task.ID)
	moveToCandidate(t, d, id)

	// No critique review exists, so BOTH the self-validation rule and the
	// critique-prerequisite are missing. Self-validation must be detected first.
	var killReviews int
	if err := d.QueryRow(`SELECT count(*) FROM finding_reviews WHERE finding_id=$1 AND stage='critique'`, id).Scan(&killReviews); err != nil {
		t.Fatal(err)
	}
	if killReviews != 0 {
		t.Fatalf("setup: expected no critique review, got %d", killReviews)
	}

	ok, reason, err := d.Transition(ctx, id, "finder", "validator", LifecycleCritiqued, "my own finding", "[]")
	if err != nil {
		t.Fatal(err)
	}
	if ok {
		t.Fatal("finder must not critique its own finding")
	}
	if !strings.Contains(reason, "self-validation") {
		t.Fatalf("reason must name self-validation: %q", reason)
	}
	f, err := d.GetFindingView(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if f.LifecycleState != LifecycleCandidate {
		t.Fatalf("state changed on refused transition: %q", f.LifecycleState)
	}

	var violations int
	if err := d.QueryRow(`SELECT count(*) FROM finding_events WHERE finding_id=$1 AND event_type='violation' AND to_state=$2`,
		id, LifecycleCandidate).Scan(&violations); err != nil {
		t.Fatal(err)
	}
	if violations != 1 {
		t.Fatalf("want 1 violation event, got %d", violations)
	}
	var evidence, message string
	if err := d.QueryRow(`SELECT evidence::text, reason FROM finding_events WHERE finding_id=$1 AND event_type='violation'`, id).
		Scan(&evidence, &message); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(evidence, LifecycleCritiqued) {
		t.Fatalf("evidence must carry attempted target: %s", evidence)
	}
	if !strings.Contains(message, LifecycleCritiqued) || !strings.Contains(message, "self-validation") {
		t.Fatalf("reason must carry attempted target: %s", message)
	}
	var transitions int
	if err := d.QueryRow(`SELECT count(*) FROM finding_events WHERE finding_id=$1 AND event_type='transition'`, id).
		Scan(&transitions); err != nil {
		t.Fatal(err)
	}
	if transitions != 1 {
		t.Fatalf("want only the setup transition event, got %d", transitions)
	}
}

func TestTransitionNoTaskFindingRefused(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		t.Skipf("postgres unavailable (%v) - skipping", err)
	}
	defer d.Close()
	ctx := context.Background()
	marker := fmt.Sprintf("__test_lifecycle_notask_%d__", time.Now().UnixNano())
	defer d.Exec(`DELETE FROM findings WHERE vulnclass=$1`, marker) //nolint:errcheck

	id := newLifecycleFinding(t, d, marker, "finder", 0)
	moveToCandidate(t, d, id)
	ok, reason, err := d.Transition(ctx, id, "peer", "validator", LifecycleCritiqued, "", "[]")
	if err != nil {
		t.Fatal(err)
	}
	if ok || !strings.Contains(reason, "no task") {
		t.Fatalf("imported finding: ok=%v reason=%q", ok, reason)
	}
	f, _ := d.GetFindingView(ctx, id)
	if f.LifecycleState != LifecycleCandidate {
		t.Fatalf("state changed: %q", f.LifecycleState)
	}
}

func TestTransitionRoleWithoutValidateRefused(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		t.Skipf("postgres unavailable (%v) - skipping", err)
	}
	defer d.Close()
	ctx := context.Background()
	marker := fmt.Sprintf("__test_lifecycle_nocap_%d__", time.Now().UnixNano())
	defer d.Exec(`DELETE FROM findings WHERE vulnclass=$1`, marker) //nolint:errcheck

	task, err := d.CreateTask("no capability", "goal", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer d.DeleteTask(task.ID) //nolint:errcheck

	id := newLifecycleFinding(t, d, marker, "finder", task.ID)
	moveToCandidate(t, d, id)
	ok, reason, err := d.Transition(ctx, id, "peer", "recon", LifecycleCritiqued, "", "[]")
	if err != nil {
		t.Fatal(err)
	}
	if ok || !strings.Contains(reason, "capability") {
		t.Fatalf("role without validate: ok=%v reason=%q", ok, reason)
	}
	f, _ := d.GetFindingView(ctx, id)
	if f.LifecycleState != LifecycleCandidate {
		t.Fatalf("state changed: %q", f.LifecycleState)
	}
}

func TestTransitionEventAndColumnAtomic(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		t.Skipf("postgres unavailable (%v) - skipping", err)
	}
	defer d.Close()
	ctx := context.Background()
	marker := fmt.Sprintf("__test_lifecycle_atomic_%d__", time.Now().UnixNano())
	defer d.Exec(`DELETE FROM findings WHERE vulnclass=$1`, marker) //nolint:errcheck

	task, err := d.CreateTask("atomic transition", "goal", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer d.DeleteTask(task.ID) //nolint:errcheck

	id := newLifecycleFinding(t, d, marker, "finder", task.ID)
	attachEvidenceEvent(t, d, id, `[{"kind":"path","ref":"poc/1"}]`)
	ok, reason, err := d.Transition(ctx, id, "tool", "recon", LifecycleCandidate,
		"evidence attached", `[{"kind":"path","ref":"poc/1"}]`)
	if err != nil || !ok {
		t.Fatalf("draft -> candidate: ok=%v reason=%q err=%v", ok, reason, err)
	}
	f, err := d.GetFindingView(ctx, id)
	if err != nil || f.LifecycleState != LifecycleCandidate {
		t.Fatalf("denormalised column: %+v, %v", f, err)
	}
	var from, to, eventType, actor, role, msg, evidence string
	if err := d.QueryRow(`SELECT from_state, to_state, event_type, actor, role, reason, evidence::text
		FROM finding_events WHERE finding_id=$1 AND event_type='transition' ORDER BY id`, id).
		Scan(&from, &to, &eventType, &actor, &role, &msg, &evidence); err != nil {
		t.Fatal(err)
	}
	if from != LifecycleDraft || to != LifecycleCandidate || eventType != "transition" ||
		actor != "tool" || role != "recon" || !strings.Contains(evidence, "poc/1") {
		t.Fatalf("event mismatch: from=%q to=%q type=%q actor=%q role=%q evidence=%q",
			from, to, eventType, actor, role, evidence)
	}

	// A matrix-denied attempt leaves both the event log and the column untouched.
	ok2, reason2, err2 := d.Transition(ctx, id, "peer", "validator", LifecycleReported, "skip", "[]")
	if err2 != nil || ok2 || reason2 == "" {
		t.Fatalf("illegal candidate -> reported: ok=%v reason=%q err=%v", ok2, reason2, err2)
	}
	var events int
	if err := d.QueryRow(`SELECT count(*) FROM finding_events WHERE finding_id=$1 AND event_type='transition'`, id).
		Scan(&events); err != nil {
		t.Fatal(err)
	}
	if events != 1 {
		t.Fatalf("refused transition wrote a transition event: %d", events)
	}
	f, _ = d.GetFindingView(ctx, id)
	if f.LifecycleState != LifecycleCandidate {
		t.Fatalf("refused transition changed the column: %q", f.LifecycleState)
	}
}

func TestPrerequisiteCandidateRequiresEvidence(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		t.Skipf("postgres unavailable (%v) - skipping", err)
	}
	defer d.Close()
	ctx := context.Background()
	marker := fmt.Sprintf("__test_prereq_evidence_%d__", time.Now().UnixNano())
	defer d.Exec(`DELETE FROM findings WHERE vulnclass=$1`, marker) //nolint:errcheck

	task, err := d.CreateTask("no evidence", "goal", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer d.DeleteTask(task.ID) //nolint:errcheck
	id := newLifecycleFinding(t, d, marker, "finder", task.ID)

	ok, reason, err := d.Transition(ctx, id, "tool", "recon", LifecycleCandidate, "", "[]")
	if err != nil || ok || !strings.Contains(reason, "candidate requires at least one evidence artifact") {
		t.Fatalf("no evidence: ok=%v reason=%q err=%v", ok, reason, err)
	}
	var events int
	d.QueryRow(`SELECT count(*) FROM finding_events WHERE finding_id=$1 AND event_type='transition'`, id).Scan(&events)
	if events != 0 {
		t.Fatalf("refused transition wrote an event: %d", events)
	}

	// A file-path / tool-call artifact arrives as an 'evidence' event.
	attachEvidenceEvent(t, d, id, `[{"kind":"path","ref":"/tmp/poc.sh"}]`)
	v, err := d.GetFindingView(ctx, id)
	if err != nil || v.EvidenceCount != 1 {
		t.Fatalf("evidence event not counted: %+v, %v", v, err)
	}
	ok, reason, err = d.Transition(ctx, id, "tool", "recon", LifecycleCandidate, "", "[]")
	if err != nil || !ok {
		t.Fatalf("after evidence: ok=%v reason=%q err=%v", ok, reason, err)
	}
}

func TestPrerequisiteCritiqueRequiresKillCondition(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		t.Skipf("postgres unavailable (%v) - skipping", err)
	}
	defer d.Close()
	ctx := context.Background()
	marker := fmt.Sprintf("__test_prereq_kill_%d__", time.Now().UnixNano())
	defer d.Exec(`DELETE FROM findings WHERE vulnclass=$1`, marker) //nolint:errcheck

	id, _, taskID := buildFindingToState(t, d, marker, LifecycleCandidate)
	defer d.DeleteTask(taskID) //nolint:errcheck

	var reviewID int64
	if err := d.QueryRow(`
INSERT INTO finding_reviews(finding_id, stage, verdict, reviewer, role, kill_conditions, gates, evidence)
VALUES ($1, 'critique', 'survives', 'critic-1', 'critic', '[]', '[]', '[]') RETURNING id`, id).Scan(&reviewID); err != nil {
		t.Fatal(err)
	}

	ok, reason, err := d.Transition(ctx, id, "peer", "validator", LifecycleCritiqued, "", "[]")
	if err != nil || ok || !strings.Contains(reason, "critiqued requires a critique review with a kill condition") {
		t.Fatalf("critique without kill condition: ok=%v reason=%q err=%v", ok, reason, err)
	}

	_, err = d.Exec(`UPDATE finding_reviews SET kill_conditions=$1 WHERE id=$2`, `[{"condition":"repro fails on clean session"}]`, reviewID)
	if err != nil {
		t.Fatal(err)
	}
	ok, reason, err = d.Transition(ctx, id, "peer", "validator", LifecycleCritiqued, "", "[]")
	if err != nil || !ok {
		t.Fatalf("after kill condition: ok=%v reason=%q err=%v", ok, reason, err)
	}
}

func TestPrerequisiteValidationRequiresProof(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		t.Skipf("postgres unavailable (%v) - skipping", err)
	}
	defer d.Close()
	ctx := context.Background()
	marker := fmt.Sprintf("__test_prereq_proof_%d__", time.Now().UnixNano())
	defer d.Exec(`DELETE FROM findings WHERE vulnclass=$1`, marker) //nolint:errcheck

	id, _, taskID := buildFindingToState(t, d, marker, LifecycleCritiqued)
	defer d.DeleteTask(taskID) //nolint:errcheck

	var reviewID int64
	if err := d.QueryRow(`
INSERT INTO finding_reviews(finding_id, stage, verdict, reviewer, role, evidence, gates, kill_conditions)
VALUES ($1, 'validation', 'reproduced', 'validator-1', 'validator', '[]', '[]', '[]') RETURNING id`, id).Scan(&reviewID); err != nil {
		t.Fatal(err)
	}

	ok, reason, err := d.Transition(ctx, id, "peer", "validator", LifecycleValidated, "", "[]")
	if err != nil || ok || !strings.Contains(reason, "validated requires a PoC artifact") {
		t.Fatalf("validation without proof: ok=%v reason=%q err=%v", ok, reason, err)
	}

	_, err = d.Exec(`UPDATE finding_reviews SET evidence=$1, gates=$2 WHERE id=$3`,
		`[{"kind":"poc","ref":"poc/1"},{"kind":"replay","ref":"clean-session/1"}]`,
		`[{"name":"replay","result":"pass"},{"name":"impact","result":"pass"}]`, reviewID)
	if err != nil {
		t.Fatal(err)
	}
	ok, reason, err = d.Transition(ctx, id, "peer", "validator", LifecycleValidated, "", "[]")
	if err != nil || !ok {
		t.Fatalf("after proof: ok=%v reason=%q err=%v", ok, reason, err)
	}
}

func TestPrerequisiteReportRequiresReviewRef(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		t.Skipf("postgres unavailable (%v) - skipping", err)
	}
	defer d.Close()
	ctx := context.Background()
	marker := fmt.Sprintf("__test_prereq_reportref_%d__", time.Now().UnixNano())
	defer d.Exec(`DELETE FROM findings WHERE vulnclass=$1`, marker) //nolint:errcheck

	id, validationID, taskID := buildFindingToState(t, d, marker, LifecycleValidated)
	defer d.DeleteTask(taskID) //nolint:errcheck

	// 024 T035: reporting also requires a positive tier that the latest validation
	// review agrees with. A validated finding on the real path carries one; this
	// test is about the report reference, so give the fixture the tier it would
	// have had. TestReportedRequiresAPositiveTier covers the missing-tier case.
	if _, err := d.Exec(`UPDATE finding_reviews SET tier=$1 WHERE finding_id=$2 AND stage='validation'`, TierPocVerified, id); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec(`UPDATE findings SET validation_tier=$1 WHERE id=$2`, TierPocVerified, id); err != nil {
		t.Fatal(err)
	}

	_, err = d.Exec(`UPDATE findings SET report='report body with no review id' WHERE id=$1`, id)
	if err != nil {
		t.Fatal(err)
	}
	ok, reason, err := d.Transition(ctx, id, "reporter", "reporter", LifecycleReported, "", "[]")
	if err != nil || ok || !strings.Contains(reason, "reported requires a validated review") {
		t.Fatalf("report without ref: ok=%v reason=%q err=%v", ok, reason, err)
	}

	// A bare decimal id inside unrelated text (or a longer id sharing the
	// prefix) is NOT a structured citation.
	for _, bad := range []string{
		fmt.Sprintf("# Report\nCVE-2021-%d is unrelated", validationID),
		ReviewRef(validationID) + "9",
	} {
		if _, err := d.Exec(`UPDATE findings SET report=$1 WHERE id=$2`, bad, id); err != nil {
			t.Fatal(err)
		}
		v, err := d.GetFindingView(ctx, id)
		if err != nil || v.HasReportRef {
			t.Fatalf("bare/longer id must not satisfy citation: %q -> %+v, %v", bad, v, err)
		}
		ok, reason, err := d.Transition(ctx, id, "reporter", "reporter", LifecycleReported, "", "[]")
		if err != nil || ok || !strings.Contains(reason, "reported requires a validated review") {
			t.Fatalf("bare/longer id report must be refused: ok=%v reason=%q err=%v", ok, reason, err)
		}
	}

	_, err = d.Exec(`UPDATE findings SET report=$1 WHERE id=$2`, "# Report\nValidated by "+ReviewRef(validationID), id)
	if err != nil {
		t.Fatal(err)
	}
	v, err := d.GetFindingView(ctx, id)
	if err != nil || !v.HasReportRef {
		t.Fatalf("HasReportRef not derived: %+v, %v", v, err)
	}
	ok, reason, err = d.Transition(ctx, id, "reporter", "reporter", LifecycleReported, "", "[]")
	if err != nil || !ok {
		t.Fatalf("after report ref: ok=%v reason=%q err=%v", ok, reason, err)
	}
}
func TestReviewRefCitationBoundary(t *testing.T) {
	const id int64 = 1234
	if got := ReviewRef(id); got != "review:1234" {
		t.Fatalf("ReviewRef(%d) = %q", id, got)
	}
	cases := []struct {
		report string
		want   bool
	}{
		{"review:1234", true},
		{"# Report\nValidated by review:1234 (clean session)", true},
		{"review:1234x", true},   // non-digit terminator
		{"1review:1234", false},  // digit before the marker
		{"CVE-2021-1234", false}, // bare decimal id
		{"review:12345", false},  // longer id must not match shorter
		{"review:123", false},    // shorter id must not match longer
		{"", false},
	}
	for _, tc := range cases {
		if got := HasReviewRef(tc.report, id); got != tc.want {
			t.Errorf("HasReviewRef(%q, %d) = %v, want %v", tc.report, id, got, tc.want)
		}
	}
}

// 024 T035 regression: a finding with no validation tier at all must not be
// reported. The critic found the hole in merged #184: the latest-review checks
// were wrapped in "if there is a tier", so the empty tier was the one value that
// skipped them - a finding with a PoC, a replay and a report reference, and no
// tier, went to reported.
func TestReportedRequiresAPositiveTier(t *testing.T) {
	base := FindingView{
		ID: 7, TaskID: 42, FoundBy: "finder", LifecycleState: LifecycleValidated,
		EvidenceCount: 1, HasCritique: true, HasValidation: true,
		HasCritiqueKill: true, HasValidationProof: true, HasReportRef: true,
	}
	cases := []struct {
		name     string
		tier     string
		latest   string
		want     bool
		wantWord string
	}{
		{name: "no tier at all", tier: "", latest: "", want: false, wantWord: "has no tier"},
		{name: "no tier, latest review says poc_verified", tier: "", latest: TierPocVerified, want: false, wantWord: "has no tier"},
		{name: "no tier, latest review says not_reproduced", tier: "", latest: TierNotReproduced, want: false, wantWord: "has no tier"},
		{name: "negative tier", tier: TierNotReproduced, latest: TierNotReproduced, want: false, wantWord: "positive tier"},
		{name: "positive tier, superseded by a later review", tier: TierPocVerified, latest: TierNotReproduced, want: false, wantWord: "latest validation review"},
		{name: "positive tier, set by the latest review", tier: TierPocVerified, latest: TierPocVerified, want: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := base
			f.CurrentTier, f.LatestReviewTier = tc.tier, tc.latest
			ok, reason := CanTransition(f, "reporter", transitionRoleFor(LifecycleReported), LifecycleReported)
			if ok != tc.want {
				t.Fatalf("allow=%v (%s), want %v", ok, reason, tc.want)
			}
			if !tc.want && tc.wantWord != "" && !strings.Contains(reason, tc.wantWord) {
				t.Fatalf("the refusal does not name the problem (%q): %q", tc.wantWord, reason)
			}
		})
	}
}

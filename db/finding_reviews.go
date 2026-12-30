package db

import (
	"context"
	"encoding/json"
	"fmt"
	"time"
)

// FindingReview is one critique/validation row (finding_reviews, migration 0009).
// The JSON columns are kept as text so the server layer can pass them through
// verbatim; the transition gate in finding_state.go interprets them.
type FindingReview struct {
	ID             int64     `json:"id"`
	FindingID      int64     `json:"finding_id"`
	Stage          string    `json:"stage"`
	Verdict        string    `json:"verdict"`
	Reviewer       string    `json:"reviewer"`
	Role           string    `json:"role"`
	Tier           string    `json:"tier"`
	Gates          string    `json:"gates"`
	KillConditions string    `json:"kill_conditions"`
	Evidence       string    `json:"evidence"`
	CreatedAt      time.Time `json:"created_at"`
}

// FindingEvent is one row of the append-only finding event log.
type FindingEvent struct {
	ID        int64     `json:"id"`
	FindingID int64     `json:"finding_id"`
	FromState string    `json:"from_state"`
	ToState   string    `json:"to_state"`
	Actor     string    `json:"actor"`
	Role      string    `json:"role"`
	Reason    string    `json:"reason"`
	EventType string    `json:"event_type"`
	Evidence  string    `json:"evidence"`
	CreatedAt time.Time `json:"created_at"`
}

// ReviewWrite is the input to the atomic review+transition writer. Actor and
// Role MUST come from the run context and the task's DB role, never from a
// model-supplied tool argument. Target is the state the review moves to.
type ReviewWrite struct {
	FindingID      int64
	Actor          string
	Role           string
	Verdict        string
	Tier           string // the validation tier this review asserts; empty means no tier claim
	CanaryID       int64  // required when Tier is poc_verified: the owner-enrolled canary behind it
	PocBlocked     string // out: why a poc_verified claim could not stand, empty when it did
	Gates          string
	KillConditions string
	Evidence       string
	Target         string
	Reason         string
	ValidatedBy    string // set only for Target == LifecycleValidated; validator actor
}

func stageForReviewTarget(target string) (string, error) {
	switch target {
	case LifecycleCritiqued:
		return "critique", nil
	case LifecycleValidated, "":
		// An empty target is a validation review that records an outcome without
		// moving the lifecycle: a negative result (T034) is a fact about the proof,
		// not a step in the process. "validated" would claim a proof that was not
		// produced, and "rejected" would claim a judgement nobody made.
		return "validation", nil
	default:
		return "", fmt.Errorf("review writer: unsupported target state %q", target)
	}
}

// WriteReviewAndTransition writes a review row AND performs the lifecycle
// transition in ONE transaction. B1b's evaluate() checks HasCritiqueKill and
// HasValidationProof at transition time, so the review row must be visible in
// the same snapshot the gate decides on. Both paths share transitionInTx, so
// there is exactly one decision/write implementation for reviews and plain
// transitions alike.
//
// A safety pre-check skips the review row for an actor decide() already refuses
// (self-validation, illegal matrix step, missing capability). The shared helper
// is still called so an FR-011 self-validation attempt records its violation
// even when a prerequisite is also missing (decide detects self-validation first).
// On an ordinary refusal the tx is rolled back, writing neither row nor event.
func (d *DB) WriteReviewAndTransition(ctx context.Context, w *ReviewWrite) (bool, string, error) {
	stage, err := stageForReviewTarget(w.Target)
	if err != nil {
		return false, "", err
	}
	tx, err := d.BeginTx(ctx, nil)
	if err != nil {
		return false, "", err
	}
	defer tx.Rollback()

	before, err := loadFindingView(ctx, tx, w.FindingID)
	if err == nil {
		if w.Target == "" {
			// No lifecycle move, so decide() has no state to judge; FR-004 still
			// holds, because a finder may not review its own finding even when the
			// review records an outcome instead of a step.
			if before.FoundBy != "" && w.Actor == before.FoundBy {
				return false, fmt.Sprintf("self-validation: actor %q recorded finding %d and may not review it", w.Actor, w.FindingID), nil
			}
		} else if !decide(before, w.Actor, w.Role, w.Target).allowed {
			return transitionInTx(ctx, tx, w.FindingID, w.Actor, w.Role, w.Target, w.Reason, "[]")
		}
	}

	gates, kills, evidence := w.Gates, w.KillConditions, w.Evidence
	if gates == "" {
		gates = "[]"
	}
	if kills == "" {
		kills = "[]"
	}
	if evidence == "" {
		evidence = "[]"
	}
	// T032: poc_verified has to rest on an owner-enrolled canary. Without one the
	// review still stands - the verdict, the kill condition and the evidence are
	// real - but it makes no tier claim, and the finding records why in its own
	// field rather than being silently capped at a lower tier.
	if w.Tier == TierPocVerified {
		allowed, blocked, err := canaryAllowsPoc(ctx, tx, w.FindingID, w.CanaryID)
		if err != nil {
			return false, "", err
		}
		if !allowed {
			w.Tier = ""
			w.PocBlocked = blocked
			if err := setPocBlocked(ctx, tx, w.FindingID, blocked); err != nil {
				return false, "", err
			}
		} else if err := setPocBlocked(ctx, tx, w.FindingID, ""); err != nil {
			return false, "", err
		}
	}
	// T033: replay_stable is a claim about a replay, and a replay needs both the
	// reproduction and a control baseline. The refusal names the missing half.
	if w.Tier == TierReplayStable {
		if ok, reason := replayAllowsStable(evidence); !ok {
			return false, reason, nil
		}
	}
	// T031: a review that asserts a tier goes through the one tier writer first,
	// inside this same transaction. A refusal commits only the violation row it
	// wrote and stops here, so a refused escalation leaves no review row behind.
	if w.Tier != "" {
		ok, refusal, err := writeTierInTx(ctx, tx, w.FindingID, w.Actor, w.Role, "", w.Tier, w.Reason, evidence, false, false)
		if err != nil {
			return false, "", err
		}
		if !ok {
			if err := tx.Commit(); err != nil {
				return false, "", err
			}
			return false, refusal, nil
		}
	}
	if _, err := tx.ExecContext(ctx, `
INSERT INTO finding_reviews(finding_id, stage, verdict, reviewer, role, tier, gates, kill_conditions, evidence)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
		w.FindingID, stage, w.Verdict, w.Actor, w.Role, w.Tier, gates, kills, evidence); err != nil {
		return false, "", err
	}
	// FR-008: validated_by is a separate field from the lifecycle state, so this
	// write does NOT touch findings.lifecycle_state (still owned solely by
	// transitionInTx). It is in the same tx as the review row and the transition.
	if w.Target == LifecycleValidated {
		if _, err := tx.ExecContext(ctx, `UPDATE findings SET validated_by=NULLIF($1, '') WHERE id=$2`,
			w.ValidatedBy, w.FindingID); err != nil {
			return false, "", err
		}
	}
	if w.Target == "" {
		// No lifecycle move: the review row is the whole record. A negative result
		// leaves the finding where it was, so a human still decides what happens to
		// a finding whose check could not prove it.
		if err := tx.Commit(); err != nil {
			return false, "", err
		}
		return true, "", nil
	}
	return transitionInTx(ctx, tx, w.FindingID, w.Actor, w.Role, w.Target, w.Reason, "[]")
}

// ListFindingReviews returns all review rows for a finding, oldest first.
func (d *DB) ListFindingReviews(ctx context.Context, findingID int64) ([]FindingReview, error) {
	rows, err := d.QueryContext(ctx, `
SELECT id, finding_id, stage, verdict, reviewer, role, tier,
       gates::text, kill_conditions::text, evidence::text, created_at
FROM finding_reviews WHERE finding_id=$1 ORDER BY id`, findingID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []FindingReview
	for rows.Next() {
		var r FindingReview
		if err := rows.Scan(&r.ID, &r.FindingID, &r.Stage, &r.Verdict, &r.Reviewer, &r.Role, &r.Tier,
			&r.Gates, &r.KillConditions, &r.Evidence, &r.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ListFindingEvents returns the full event log for a finding, oldest first.
// Violation events (FR-011) are included so the operator sees every refusal.
func (d *DB) ListFindingEvents(ctx context.Context, findingID int64) ([]FindingEvent, error) {
	rows, err := d.QueryContext(ctx, `
SELECT id, finding_id, COALESCE(from_state, ''), to_state, actor,
       COALESCE(role, ''), COALESCE(reason, ''), event_type, evidence::text, created_at
FROM finding_events WHERE finding_id=$1 ORDER BY id`, findingID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []FindingEvent
	for rows.Next() {
		var e FindingEvent
		if err := rows.Scan(&e.ID, &e.FindingID, &e.FromState, &e.ToState, &e.Actor,
			&e.Role, &e.Reason, &e.EventType, &e.Evidence, &e.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// AttachFindingEvidence appends a non-empty 'evidence' event. loadFindingView
// counts these toward candidate's evidence prerequisite, so an attach on a
// draft finding is what makes it eligible to move to candidate.
func (d *DB) AttachFindingEvidence(ctx context.Context, findingID int64, actor, role, kind, ref, state string) error {
	if state == "" {
		state = LifecycleDraft
	}
	ev, _ := json.Marshal([]map[string]string{{"kind": kind, "ref": ref}})
	_, err := d.ExecContext(ctx, `
INSERT INTO finding_events(finding_id, from_state, to_state, actor, role, reason, event_type, evidence)
VALUES ($1, $2, $2, $3, $4, $5, 'evidence', $6)`,
		findingID, state, actor, role, "evidence attached", string(ev))
	return err
}

// FindingExists reports whether a finding row exists.
func (d *DB) FindingExists(ctx context.Context, findingID int64) (bool, error) {
	var ok bool
	err := d.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM findings WHERE id=$1)`, findingID).Scan(&ok)
	return ok, err
}

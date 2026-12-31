package db

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strconv"
	"strings"
)

// Finding lifecycle states (FR-003). Validated by this server-side whitelist;
// the findings.lifecycle_state column deliberately has no CHECK (it matches the
// findings.status convention, where old databases cannot backfill a CHECK).
const (
	LifecycleDraft     = "draft"
	LifecycleCandidate = "candidate"
	LifecycleCritiqued = "critiqued"
	LifecycleValidated = "validated"
	LifecycleRejected  = "rejected"
	LifecycleReported  = "reported"
)

var lifecycleStates = [...]string{
	LifecycleDraft, LifecycleCandidate, LifecycleCritiqued,
	LifecycleValidated, LifecycleRejected, LifecycleReported,
}

// ValidLifecycleState reports whether s is a known lifecycle state.
func ValidLifecycleState(s string) bool {
	for _, state := range lifecycleStates {
		if s == state {
			return true
		}
	}
	return false
}

// ReviewRefMarker is the structured citation token a report must carry to cite
// a validation review id (FR-007). It is shared by the SQL gate below and the
// update_finding_report guard so the two cannot drift. A bare decimal id is NOT
// a citation: "CVE-2021-1234" must not satisfy review id 1234.
const ReviewRefMarker = "review:"

// ReviewRef renders the exact citation token for a review id.
func ReviewRef(id int64) string { return ReviewRefMarker + strconv.FormatInt(id, 10) }

// HasReviewRef reports whether report cites reviewID as a complete marker token.
// A token is complete only when it ends at the string boundary or is followed by
// a non-digit, so a longer id cannot satisfy a shorter one.
func HasReviewRef(report string, reviewID int64) bool {
	token := ReviewRef(reviewID)
	for off := 0; off <= len(report)-len(token); {
		i := strings.Index(report[off:], token)
		if i < 0 {
			return false
		}
		pos := off + i
		leadOK := pos == 0 || report[pos-1] < '0' || report[pos-1] > '9'
		end := pos + len(token)
		tailOK := end == len(report) || report[end] < '0' || report[end] > '9'
		if leadOK && tailOK {
			return true
		}
		off = pos + 1
	}
	return false
}

// transitionMatrix is the exact 6x6 state machine from plan.md section 5.
// A nil slice is a terminal state.
var transitionMatrix = map[string][]string{
	LifecycleDraft:     {LifecycleCandidate},
	LifecycleCandidate: {LifecycleCritiqued, LifecycleRejected},
	LifecycleCritiqued: {LifecycleValidated, LifecycleRejected},
	LifecycleValidated: {LifecycleReported},
	LifecycleRejected:  nil,
	LifecycleReported:  nil,
}

// FindingView is the read model the shared gate decides on. The evidence and
// review fields are derived in loadFindingView so both the tool path and the
// HTTP path are held to plan.md section 5 without relying on either caller.
type FindingView struct {
	ID             int64
	TaskID         int64 // 0 means imported, no attached task
	FoundBy        string
	LifecycleState string
	Report         string

	EvidenceCount int

	HasCritique   bool // any critique review row
	HasValidation bool // any validation review row

	HasCritiqueKill    bool // critique review with at least one kill condition
	HasValidationProof bool // validation review with replay artifact and >= 2 gates
	HasReportRef       bool // report body cites a validation review id

	// The ladder's view (024 T035). CurrentTier is what the finding claims now;
	// LatestReviewTier is what the newest validation review said. Reporting needs
	// the two to agree and to be positive, so a report cannot rest on a positive
	// review that a later negative one superseded.
	CurrentTier      string
	LatestReviewTier string
}

// transitionDecision carries the refusal reason plus a flag identifying the
// FR-004 self-validation case (which Transition must record as a violation).
type transitionDecision struct {
	allowed        bool
	reason         string
	selfValidation bool
}

// decide is the pure state + actor + role check. Check order matters:
// self-validation is detected before the matrix so a finder's attempted review
// is recorded even when a prerequisite (or the matrix) would also refuse it.
func decide(f FindingView, actor, role, target string) transitionDecision {
	if !ValidLifecycleState(f.LifecycleState) {
		return transitionDecision{reason: fmt.Sprintf("unknown current state %q on finding %d", f.LifecycleState, f.ID)}
	}
	if !ValidLifecycleState(target) {
		return transitionDecision{reason: fmt.Sprintf("unknown target state %q", target)}
	}

	// FR-004 / FR-011: a finder may never critique, validate or reject its own
	// finding. The empty FoundBy case (legacy/tool rows) has no owner to conflict.
	switch target {
	case LifecycleCritiqued, LifecycleValidated, LifecycleRejected:
		if f.FoundBy != "" && actor == f.FoundBy {
			return transitionDecision{
				reason:         fmt.Sprintf("self-validation: actor %q is found_by on finding %d and may not move it to %q", actor, f.ID, target),
				selfValidation: true,
			}
		}
	}

	// Edge case: an imported finding with no task cannot be reviewed until it
	// has been attached. Rejection is still allowed to discard it.
	switch target {
	case LifecycleCritiqued, LifecycleValidated:
		if f.TaskID == 0 {
			return transitionDecision{reason: fmt.Sprintf("finding %d has no task; attach it before moving to %q", f.ID, target)}
		}
	}

	// Capability gate. Capabilities come from the seed catalog (see roles.go),
	// not from an operator-editable row, so a role cannot escalate mid-run.
	switch target {
	case LifecycleCritiqued, LifecycleValidated, LifecycleRejected:
		if !roleHasCapability(role, CapabilityValidate) {
			return transitionDecision{reason: fmt.Sprintf("role %q lacks %q capability required for target %q", role, CapabilityValidate, target)}
		}
	case LifecycleReported:
		if !roleHasCapability(role, CapabilityReport) {
			return transitionDecision{reason: fmt.Sprintf("role %q lacks %q capability required for target %q", role, CapabilityReport, target)}
		}
	}

	for _, next := range transitionMatrix[f.LifecycleState] {
		if next == target {
			return transitionDecision{allowed: true}
		}
	}
	return transitionDecision{reason: fmt.Sprintf("illegal transition from %q to %q on finding %d", f.LifecycleState, target, f.ID)}
}

// evaluate is the full shared gate: decide() first, then the plan.md section 5
// prerequisites. Self-validation is detected inside decide() before any
// prerequisite, so the violation event is still written for a finder's attempt.
func evaluate(f FindingView, actor, role, target string) transitionDecision {
	d := decide(f, actor, role, target)
	if !d.allowed {
		return d
	}
	switch target {
	case LifecycleCandidate:
		if f.EvidenceCount == 0 {
			return transitionDecision{reason: "candidate requires at least one evidence artifact"}
		}
	case LifecycleCritiqued:
		if !f.HasCritiqueKill {
			return transitionDecision{reason: "critiqued requires a critique review with a kill condition"}
		}
	case LifecycleValidated:
		if !f.HasValidationProof {
			return transitionDecision{reason: "validated requires a PoC artifact, a clean-session replay artifact and two named gates (evidence kinds: poc / proof_of_concept / exploit, and replay / clean_session)"}
		}
	case LifecycleReported:
		if !f.HasValidationProof || !f.HasReportRef {
			return transitionDecision{reason: "reported requires a validated review with a PoC and a clean-session replay, cited by the report body"}
		}
		// 024 T035: the report rests on the tier the latest review carries, not on
		// any positive review in history. A positive review that a later negative
		// one superseded cannot carry a report.
		//
		// The requirement is unconditional. A finding with no tier at all has
		// nothing to rest on, and wrapping these checks in "if there is a tier"
		// made the empty tier the one value that skipped them: a finding with a PoC
		// and a replay and no validation tier was reported.
		if _, positive := positiveTierRank[f.CurrentTier]; !positive {
			if f.CurrentTier == "" {
				return transitionDecision{reason: "reported requires a positive validation tier; the finding has no tier"}
			}
			return transitionDecision{reason: fmt.Sprintf("reported requires a positive tier; the finding is %q", f.CurrentTier)}
		}
		if f.LatestReviewTier != f.CurrentTier {
			return transitionDecision{reason: fmt.Sprintf("reported requires the latest validation review to be the one that set the tier: the finding is %q and the latest review recorded %q", f.CurrentTier, f.LatestReviewTier)}
		}
	}
	return d
}

// CanTransition is the shared gate for every tool and HTTP path. It returns a
// human-readable reason on refusal and never mutates anything.
func CanTransition(f FindingView, actor, role, target string) (bool, string) {
	d := evaluate(f, actor, role, target)
	return d.allowed, d.reason
}

// findingViewQuerier is satisfied by both *sql.DB and *sql.Tx.
type findingViewQuerier interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

// loadFindingView reads the denormalised state plus every prerequisite inside
// the caller's transaction, so the decision and the write see one snapshot.
// EvidenceCount counts traffic bindings plus 'evidence' events with a non-empty
// JSON array (attach_evidence in slice B2 writes the latter).
func loadFindingView(ctx context.Context, q findingViewQuerier, findingID int64) (FindingView, error) {
	var f FindingView
	err := q.QueryRowContext(ctx, `
SELECT COALESCE(f.task_id, 0),
       COALESCE(f.found_by, ''),
       COALESCE(f.lifecycle_state, 'draft'),
       COALESCE(f.report, ''),
       (SELECT count(*) FROM finding_traffic_bindings b WHERE b.finding_id = f.id)
         + (SELECT count(*) FROM finding_events fe
            WHERE fe.finding_id = f.id AND fe.event_type = 'evidence'
              AND jsonb_typeof(fe.evidence) = 'array'
              AND jsonb_array_length(fe.evidence) > 0),
       EXISTS(SELECT 1 FROM finding_reviews r WHERE r.finding_id = f.id AND r.stage = 'critique'),
       EXISTS(SELECT 1 FROM finding_reviews r WHERE r.finding_id = f.id AND r.stage = 'validation'),
       EXISTS(SELECT 1 FROM finding_reviews r
              WHERE r.finding_id = f.id AND r.stage = 'critique'
                AND jsonb_typeof(r.kill_conditions) = 'array'
                AND jsonb_array_length(r.kill_conditions) > 0),
       EXISTS(SELECT 1 FROM finding_reviews r
              WHERE r.finding_id = f.id AND r.stage = 'validation'
                AND jsonb_typeof(r.evidence) = 'array' AND jsonb_array_length(r.evidence) > 0
                -- 019 FR-011: a proof of concept AND a clean-session replay, not
                -- just "some evidence". One artifact plus two gates used to be
                -- enough, which let a validator record a replay alone and call
                -- the finding proven.
                AND EXISTS (SELECT 1 FROM jsonb_array_elements(r.evidence) e
                            WHERE lower(e->>'kind') IN ('poc','proof_of_concept','proof-of-concept','exploit'))
                AND EXISTS (SELECT 1 FROM jsonb_array_elements(r.evidence) e
                            WHERE lower(replace(coalesce(e->>'kind',''),'-','_')) IN ('replay','clean_replay','clean_session','clean'))
                AND jsonb_typeof(r.gates) = 'array' AND jsonb_array_length(r.gates) >= 2),
       (COALESCE(f.report, '') <> '' AND EXISTS(
          SELECT 1 FROM finding_reviews vr
          WHERE vr.finding_id = f.id AND vr.stage = 'validation'
            AND f.report ~ ('(^|[^0-9])' || $2 || vr.id::text || '([^0-9]|$)'))) ,
       COALESCE(f.validation_tier, ''),
       COALESCE((SELECT r.tier FROM finding_reviews r
                 WHERE r.finding_id = f.id AND r.stage = 'validation'
                 ORDER BY r.id DESC LIMIT 1), '')
FROM findings f WHERE f.id = $1`, findingID, ReviewRefMarker).Scan(
		&f.TaskID, &f.FoundBy, &f.LifecycleState, &f.Report, &f.EvidenceCount,
		&f.HasCritique, &f.HasValidation, &f.HasCritiqueKill, &f.HasValidationProof, &f.HasReportRef,
		&f.CurrentTier, &f.LatestReviewTier,
	)
	if err != nil {
		return f, err
	}
	f.ID = findingID
	return f, nil
}

// GetFindingView loads a FindingView outside a transaction (read-only helpers).
func (d *DB) GetFindingView(ctx context.Context, findingID int64) (FindingView, error) {
	return loadFindingView(ctx, d, findingID)
}

func violationEvidence(target, actor, role string) string {
	b, _ := json.Marshal([]map[string]string{
		{"attempted_target": target, "actor": actor, "role": role},
	})
	return string(b)
}

// Transition is the ONLY writer of findings.lifecycle_state and finding_events.
// One transaction: evaluate the full gate, then either record an FR-011
// violation (no state change) or append a transition event and update the
// denormalised column. evidenceJSON must be a JSON array string; empty is
// normalised to "[]".
func (d *DB) Transition(ctx context.Context, findingID int64, actor, role, target, reason, evidenceJSON string) (bool, string, error) {
	tx, err := d.BeginTx(ctx, nil)
	if err != nil {
		return false, "", err
	}
	defer tx.Rollback()

	return transitionInTx(ctx, tx, findingID, actor, role, target, reason, evidenceJSON)
}

// transitionInTx is the single decision and write path shared by Transition and
// the atomic review writer in finding_reviews.go. It loads the finding view
// INSIDE the caller transaction, evaluates the full gate, and writes either
// an FR-011 violation event (no state change) or a transition event plus the
// denormalised column update. It commits the caller transaction on both write
// paths and rolls it back on a plain refusal; so a review row inserted before
// this call is committed only when the transition is allowed or is an FR-011
// violation, and is rolled back on an ordinary refusal (no orphan row).
// After calling it the tx is done; the caller must not use it again.
func transitionInTx(ctx context.Context, tx *sql.Tx, findingID int64, actor, role, target, reason, evidenceJSON string) (bool, string, error) {
	f, err := loadFindingView(ctx, tx, findingID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return false, "finding not found", nil
		}
		return false, "", err
	}

	decision := evaluate(f, actor, role, target)
	if !decision.allowed {
		if !decision.selfValidation {
			return false, decision.reason, nil
		}
		message := fmt.Sprintf("attempted transition to %q refused: %s", target, decision.reason)
		if _, err := tx.ExecContext(ctx, `
INSERT INTO finding_events(finding_id, from_state, to_state, actor, role, reason, event_type, evidence)
VALUES ($1, $2, $2, $3, $4, $5, 'violation', $6)`,
			findingID, f.LifecycleState, actor, role, message,
			violationEvidence(target, actor, role)); err != nil {
			return false, "", err
		}
		if err := tx.Commit(); err != nil {
			return false, "", err
		}
		return false, message, nil
	}

	if evidenceJSON == "" {
		evidenceJSON = "[]"
	}
	if _, err := tx.ExecContext(ctx, `
INSERT INTO finding_events(finding_id, from_state, to_state, actor, role, reason, event_type, evidence)
VALUES ($1, $2, $3, $4, $5, $6, 'transition', $7)`,
		findingID, f.LifecycleState, target, actor, role, reason, evidenceJSON); err != nil {
		return false, "", err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE findings SET lifecycle_state=$1 WHERE id=$2`, target, findingID); err != nil {
		return false, "", err
	}
	if err := tx.Commit(); err != nil {
		return false, "", err
	}
	return true, "", nil
}

const findingLifecycleBackfillFlag = "finding_lifecycle_backfill_v1"

// BackfillLegacyFindingStates promotes pre-phase-016 findings to candidate.
//
// Decision (supersedes plan.md section 10): findings that already carry a report
// body are ALSO set to candidate, not reported. A pre-phase report was written
// with no validation row, so marking it reported would break SC-003 (100% of
// reported findings have a validated review row), and a `legacy` flag would be
// a bypass flag the state machine could not defend. Candidate keeps those rows
// honest: they still need a real review before they can be reported.
//
// Gated by a settings flag so a restart never promotes a newly created draft
// finding. Idempotent and logged with the promoted count.
func (d *DB) BackfillLegacyFindingStates(ctx context.Context) (int64, error) {
	present, err := d.phase016SchemaPresent(ctx)
	if err != nil {
		return 0, fmt.Errorf("check phase-016 schema: %w", err)
	}
	if !present {
		return 0, nil
	}
	if v, ok, err := d.GetSetting(findingLifecycleBackfillFlag); err != nil {
		return 0, fmt.Errorf("read finding lifecycle backfill flag: %w", err)
	} else if ok && v == "done" {
		return 0, nil
	}
	res, err := d.ExecContext(ctx, `UPDATE findings SET lifecycle_state='candidate' WHERE lifecycle_state='draft'`)
	if err != nil {
		return 0, fmt.Errorf("backfill finding lifecycle: %w", err)
	}
	n, _ := res.RowsAffected()
	log.Printf("[finding-state] legacy backfill promoted %d finding(s) to candidate", n)
	if err := d.SetSetting(findingLifecycleBackfillFlag, "done"); err != nil {
		return n, fmt.Errorf("record finding lifecycle backfill flag: %w", err)
	}
	return n, nil
}

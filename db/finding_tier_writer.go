package db

// Phase 024 T030: the writer for the validation ladder.
//
// One function decides and writes, in one transaction, so the decision and the
// row cannot disagree. Refusals are recorded as well as returned: a finder
// reaching for a tier it may not assert, or a caller trying to approve, is
// exactly what an operator needs to see later.

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
)

// TierCheck is the exported form of the decision, for a caller that wants to ask
// without writing (the review tools do this before composing a verdict).
func TierCheck(f TierView, actor, role, target string, ownsClass bool) (bool, string) {
	d := decideTier(f, actor, role, target, ownsClass, false)
	return d.allowed, d.reason
}

func loadTierView(ctx context.Context, q findingViewQuerier, findingID int64) (TierView, error) {
	var f TierView
	err := q.QueryRowContext(ctx, `
SELECT f.id, COALESCE(f.found_by, ''), COALESCE(f.vulnclass, ''), COALESCE(f.validation_tier, '')
FROM findings f WHERE f.id = $1`, findingID).Scan(&f.ID, &f.FoundBy, &f.VulnClass, &f.CurrentTier)
	return f, err
}

// SetTier is the agent-facing writer: every tier except the human decision. It
// refuses approved and rejected unconditionally, whatever the caller passes, so
// there is no argument an agent could supply to reach them.
func (d *DB) SetTier(ctx context.Context, findingID int64, actor, role, target, reason, evidenceJSON string, ownsClass bool) (bool, string, error) {
	if terminalTiers[target] {
		return false, fmt.Sprintf("%q is a human decision; no agent path sets it", target), nil
	}
	return d.writeTier(ctx, findingID, actor, role, "", target, reason, evidenceJSON, ownsClass, false)
}

// DecideTier is the operator-facing writer for the human decision. It requires a
// principal: the authenticated session that made the decision, not the actor
// string the request carried. An empty principal is refused rather than stored
// as a blank, because a decision row with no one behind it is not a decision.
func (d *DB) DecideTier(ctx context.Context, findingID int64, actor, role, principal, target, reason, evidenceJSON string) (bool, string, error) {
	if !terminalTiers[target] {
		return false, fmt.Sprintf("%q is not a human decision", target), nil
	}
	if strings.TrimSpace(principal) == "" {
		return false, "a decision needs the authenticated principal that made it", nil
	}
	return d.writeTier(ctx, findingID, actor, role, principal, target, reason, evidenceJSON, false, true)
}

// writeTier is the single decision and write path for findings.validation_tier.
// One transaction: load, decide, then either record the refusal as a violation or
// append the tier event and update the denormalised column.
func (d *DB) writeTier(ctx context.Context, findingID int64, actor, role, principal, target, reason, evidenceJSON string, ownsClass, decision bool) (bool, string, error) {
	tx, err := d.BeginTx(ctx, nil)
	if err != nil {
		return false, "", err
	}
	defer tx.Rollback()
	ok, refusal, err := writeTierInTx(ctx, tx, findingID, actor, role, principal, target, reason, evidenceJSON, ownsClass, decision)
	if err != nil {
		return false, "", err
	}
	if err := tx.Commit(); err != nil {
		return false, "", err
	}
	return ok, refusal, nil
}

// writeTierInTx is the same decision and write inside a caller's transaction, so
// a review row, its tier event and its lifecycle transition are one commit. A
// refusal still writes the violation row; the caller commits that row even when
// the rest of its work is abandoned, which is how an attempted escalation
// survives the refusal that stopped it.
func writeTierInTx(ctx context.Context, tx *sql.Tx, findingID int64, actor, role, principal, target, reason, evidenceJSON string, ownsClass, decision bool) (bool, string, error) {
	f, err := loadTierView(ctx, tx, findingID)
	if err != nil {
		if err == sql.ErrNoRows {
			return false, "finding not found", nil
		}
		return false, "", err
	}
	verdict := decideTier(f, actor, role, target, ownsClass, decision)
	if evidenceJSON == "" {
		evidenceJSON = "[]"
	}
	if !verdict.allowed {
		message := verdict.reason
		if verdict.selfValidation {
			message = fmt.Sprintf("attempted tier change to %q refused: %s", target, verdict.reason)
		}
		if _, err := tx.ExecContext(ctx, `
INSERT INTO finding_tier_events(finding_id, from_tier, to_tier, actor, role, principal, reason, evidence, event_type)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, 'violation')`,
			findingID, f.CurrentTier, target, actor, role, principal, message, evidenceJSON); err != nil {
			return false, "", err
		}
		return false, message, nil
	}

	if _, err := tx.ExecContext(ctx, `
INSERT INTO finding_tier_events(finding_id, from_tier, to_tier, actor, role, principal, reason, evidence, event_type)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, 'tier')`,
		findingID, f.CurrentTier, target, actor, role, principal, reason, evidenceJSON); err != nil {
		return false, "", err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE findings SET validation_tier=$1 WHERE id=$2`, target, findingID); err != nil {
		return false, "", err
	}
	return true, "", nil
}

// TierEvent is one row of the tier history.
type TierEvent struct {
	FromTier  string
	ToTier    string
	Actor     string
	Role      string
	Principal string
	Reason    string
	EventType string
	Evidence  json.RawMessage
}

// TierHistory returns the tier events for a finding, oldest first.
func (d *DB) TierHistory(ctx context.Context, findingID int64) ([]TierEvent, error) {
	rows, err := d.QueryContext(ctx, `
SELECT from_tier, to_tier, actor, role, principal, reason, event_type, evidence
FROM finding_tier_events WHERE finding_id=$1 ORDER BY id`, findingID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []TierEvent
	for rows.Next() {
		var e TierEvent
		if err := rows.Scan(&e.FromTier, &e.ToTier, &e.Actor, &e.Role, &e.Principal, &e.Reason, &e.EventType, &e.Evidence); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

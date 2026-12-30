package db

// Phase 024 T032: the canary gate on poc_verified.
//
// The only canary that can back poc_verified is one an operator enrolled for
// this engagement or engine-wide (see canary.go). This file answers the one
// question the review writer asks: may this canary stand behind this finding?
//
// The answer is deliberately a reason, not just a boolean. "No enrolled canary"
// is the expected outcome on most engagements, and the finding has to say so in
// its own field rather than quietly stay at a lower tier.

import (
	"context"
	"database/sql"
	"fmt"
)

// canaryAllowsPoc reports whether canaryID may back poc_verified for findingID.
// A false answer carries the reason to record on the finding.
func canaryAllowsPoc(ctx context.Context, q findingViewQuerier, findingID, canaryID int64) (bool, string, error) {
	if canaryID <= 0 {
		return false, "poc_verified needs the id of an owner-enrolled canary; VirusAI does not create canaries itself", nil
	}
	var taskID int64
	if err := q.QueryRowContext(ctx, `SELECT COALESCE(task_id, 0) FROM findings WHERE id=$1`, findingID).Scan(&taskID); err != nil {
		if err == sql.ErrNoRows {
			return false, "finding not found", nil
		}
		return false, "", err
	}
	var canaryTask int64
	var host, path string
	var revoked sql.NullTime
	err := q.QueryRowContext(ctx, `
SELECT COALESCE(task_id, 0), host, path, revoked_at FROM canaries WHERE id=$1`, canaryID).
		Scan(&canaryTask, &host, &path, &revoked)
	if err == sql.ErrNoRows {
		return false, fmt.Sprintf("canary %d is not enrolled; an operator has to enroll it in their own application first", canaryID), nil
	}
	if err != nil {
		return false, "", err
	}
	if revoked.Valid {
		return false, fmt.Sprintf("canary %d (%s%s) was revoked at %s", canaryID, host, path, revoked.Time.Format("2006-01-02T15:04:05Z07:00")), nil
	}
	if canaryTask != 0 && canaryTask != taskID {
		return false, fmt.Sprintf("canary %d is enrolled for another engagement, so it cannot verify this finding", canaryID), nil
	}
	return true, "", nil
}

// setPocBlocked records why a poc_verified claim could not stand, or clears the
// field when a claim succeeds.
func setPocBlocked(ctx context.Context, tx *sql.Tx, findingID int64, reason string) error {
	_, err := tx.ExecContext(ctx, `UPDATE findings SET poc_blocked_reason=$1 WHERE id=$2`, reason, findingID)
	return err
}

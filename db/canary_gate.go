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
	"time"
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
	var enrolledAt time.Time
	var revoked sql.NullTime
	err := q.QueryRowContext(ctx, `
SELECT COALESCE(task_id, 0), host, path, enrolled_at, revoked_at FROM canaries WHERE id=$1`, canaryID).
		Scan(&canaryTask, &host, &path, &enrolledAt, &revoked)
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
	// T032c: the fetch has to be in the guard's own record, not only in the
	// validator's evidence. A path a caller typed proves that someone can type;
	// an allowed tool call that names the canary proves the fetch happened.
	if taskID <= 0 {
		return false, fmt.Sprintf("finding %d has no task, so there is no guard record that could witness the canary fetch", findingID), nil
	}
	return canaryFetchWitness(ctx, q, taskID, canaryID, host, enrolledAt)
}

// canaryFetchWitness looks for one allowed tool call on the finding's own task,
// recorded after the canary was enrolled, whose command reaches the canary host.
//
// The command check is the part that carries weight. An allowed entry on its own
// proves only that some gated tool ran; the host in the command is what ties
// that call to this canary.
func canaryFetchWitness(ctx context.Context, q findingViewQuerier, taskID, canaryID int64, host string, enrolledAt time.Time) (bool, string, error) {
	var n int
	err := q.QueryRowContext(ctx, `
SELECT count(*) FROM guard_audit
WHERE task_id = $1
  AND action = 'allow'
  AND ts >= $2
  AND position(lower($3) in lower(command)) > 0`,
		taskID, enrolledAt.Unix(), host).Scan(&n)
	if err != nil {
		return false, "", err
	}
	if n == 0 {
		return false, fmt.Sprintf("no allowed guard_audit entry for task %d after canary %d was enrolled whose command reaches %s", taskID, canaryID, host), nil
	}
	return true, "", nil
}

// setPocBlocked records why a poc_verified claim could not stand, or clears the
// field when a claim succeeds.
func setPocBlocked(ctx context.Context, tx *sql.Tx, findingID int64, reason string) error {
	_, err := tx.ExecContext(ctx, `UPDATE findings SET poc_blocked_reason=$1 WHERE id=$2`, reason, findingID)
	return err
}

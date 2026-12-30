package db

// Phase 024 T041: the ephemeral fence and the requeue of a dead one.
//
// FR-008: a dead fence invalidates in-flight work and requeues the task. T040
// hands out the fence on every claim; this file is what a submission asks before
// it is allowed to count, and what puts the task back in the queue when the
// answer is "your claim ended".
//
// The two questions are different and both are needed:
//
//   - FenceLive answers "may this worker's work still count?" A no means the
//     submission is refused. It does not mean the task is free: somebody else may
//     hold it now, in which case the work is refused and the task is left alone.
//   - RequeueDeadFence answers "should the task go back in the queue?" Only when
//     the dead fence is the newest one on the row. A worker that was overtaken
//     must not drag the task back out from under the worker that overtook it.

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// FenceLive reports whether fence is the fence on a live lease for the task.
// False means the caller's claim ended: expired, released, or taken over.
func (d *DB) FenceLive(ctx context.Context, taskID int64, fence int64) (bool, error) {
	if taskID <= 0 || fence <= 0 {
		return false, fmt.Errorf("fence check: task %d fence %d is not a claim", taskID, fence)
	}
	var live bool
	err := d.QueryRowContext(ctx, `SELECT EXISTS (
		SELECT 1 FROM leases
		 WHERE task_id = $1 AND fence = $2 AND released_at IS NULL AND expires_at > now())`,
		taskID, fence).Scan(&live)
	if err != nil {
		return false, fmt.Errorf("fence check task %d fence %d: %w", taskID, fence, err)
	}
	return live, nil
}

// RequeueDeadFence puts the task back in the queue when the caller's fence is the
// newest one on the row and is no longer live. It returns true when it requeued.
//
// It is false, with no error, in three cases that a caller should not treat as a
// failure: there is no lease on the task at all, the caller's fence is older than
// the live one (somebody else holds the task, so putting it back would be taking
// it from them), and the fence is still live (nothing died).
func (d *DB) RequeueDeadFence(ctx context.Context, taskID int64, fence int64, reason string) (bool, error) {
	reason = strings.TrimSpace(reason)
	if taskID <= 0 || fence <= 0 {
		return false, fmt.Errorf("requeue: task %d fence %d is not a claim", taskID, fence)
	}
	if reason == "" {
		return false, fmt.Errorf("requeue: a reason is required; a task that bounces with no reason is a mystery for the next reader")
	}
	tx, err := d.BeginTx(ctx, nil)
	if err != nil {
		return false, fmt.Errorf("requeue task %d: %w", taskID, err)
	}
	defer func() { _ = tx.Rollback() }()

	var (
		rowFence   int64
		releasedAt sql.NullTime
		expiresAt  time.Time
	)
	err = tx.QueryRowContext(ctx, `SELECT fence, released_at, expires_at FROM leases
		WHERE task_id = $1 FOR UPDATE`, taskID).Scan(&rowFence, &releasedAt, &expiresAt)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("requeue task %d: read lease: %w", taskID, err)
	}
	if rowFence > fence {
		// Overtaken. The task belongs to the newer claim; the caller's work is
		// refused by FenceLive and the task is not touched here.
		return false, nil
	}
	if !releasedAt.Valid && expiresAt.After(time.Now()) {
		return false, nil
	}

	if _, err := tx.ExecContext(ctx, `UPDATE leases
		SET released_at = COALESCE(released_at, now()),
		    released_by = CASE WHEN released_by = '' THEN 'fence-death' ELSE released_by END,
		    requeued_at = COALESCE(requeued_at, now()),
		    requeue_reason = CASE WHEN requeue_reason = '' THEN $2 ELSE requeue_reason END
		WHERE task_id = $1 AND fence = $3`, taskID, reason, fence); err != nil {
		return false, fmt.Errorf("requeue task %d: close the lease: %w", taskID, err)
	}
	// A terminal task is not requeued: it finished, and a dead fence after that
	// is late work on a task that is over. The queue flags stay as they are.
	res, err := tx.ExecContext(ctx, `UPDATE tasks
		SET queued = true,
		    queued_at = COALESCE(queued_at, now()),
		    queue_mode = 'resume',
		    status = 'created',
		    completed_at = NULL
		WHERE id = $1 AND status NOT IN ('done','failed','timeout')`, taskID)
	if err != nil {
		return false, fmt.Errorf("requeue task %d: put it back in the queue: %w", taskID, err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("requeue task %d: %w", taskID, err)
	}
	if err := tx.Commit(); err != nil {
		return false, fmt.Errorf("requeue task %d: %w", taskID, err)
	}
	return n > 0, nil
}

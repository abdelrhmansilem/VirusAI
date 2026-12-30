package db

// Phase 024 T040: the scheduler's claim.
//
// FR-008: the scheduler claims a task before launch, with a lease row carrying
// an owner and an expiry, and a dead fence invalidates in-flight work. This file
// is the claim itself; the fence check on submissions is T041's, and it reads the
// fence value this file hands out.
//
// The claim has to be one statement. Reading "is it free?" and then writing "it
// is mine" is two round trips with a window between them, and the window is
// exactly where two instances both launch the same task.

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Lease is one claim on a task. Fence is the ephemeral token: it goes up on
// every claim of the same task, so a worker holding an older fence is holding a
// claim somebody else has since taken over.
type Lease struct {
	ID         int64      `json:"id"`
	TaskID     int64      `json:"task_id"`
	Owner      string     `json:"owner"`
	Fence      int64      `json:"fence"`
	AcquiredAt time.Time  `json:"acquired_at"`
	ExpiresAt  time.Time  `json:"expires_at"`
	ReleasedAt *time.Time `json:"released_at,omitempty"`
}

// ErrLeaseHeld is returned when a live lease stands in the way of a claim.
var ErrLeaseHeld = errors.New("lease held")

// ErrLeaseStale is returned when a release names a fence or owner that is no
// longer the live one: the lease expired and someone else took the task, so the
// caller's claim ended without it noticing.
var ErrLeaseStale = errors.New("lease stale")

// LeaseHeldError says who holds the task and until when, because "already
// claimed" does not tell a caller whether to wait or to look for a stuck worker.
type LeaseHeldError struct {
	Owner     string
	ExpiresAt time.Time
}

func (e *LeaseHeldError) Error() string {
	return fmt.Sprintf("lease held by %q until %s", e.Owner, e.ExpiresAt.UTC().Format(time.RFC3339))
}

func (e *LeaseHeldError) Unwrap() error { return ErrLeaseHeld }

const leaseColumns = `id, task_id, owner, fence, acquired_at, expires_at, released_at`

func scanLease(row interface{ Scan(...any) error }) (*Lease, error) {
	var l Lease
	var released sql.NullTime
	if err := row.Scan(&l.ID, &l.TaskID, &l.Owner, &l.Fence, &l.AcquiredAt, &l.ExpiresAt, &released); err != nil {
		return nil, err
	}
	if released.Valid {
		l.ReleasedAt = &released.Time
	}
	return &l, nil
}

// ClaimTask takes the task for owner for ttl and returns the lease, including
// the fence the caller must present when it submits.
//
// A live lease is never taken over: the claim fails with a LeaseHeldError. An
// expired one is, in the same statement that would otherwise have inserted, and
// the fence goes up, so the worker that let it expire loses its claim the moment
// anybody else asks for the task.
func (d *DB) ClaimTask(ctx context.Context, taskID int64, owner string, ttl time.Duration) (*Lease, error) {
	owner = strings.TrimSpace(owner)
	if taskID <= 0 {
		return nil, fmt.Errorf("claim: task id must be positive")
	}
	if owner == "" {
		return nil, fmt.Errorf("claim: an owner is required; an anonymous lease cannot be fenced")
	}
	if ttl <= 0 {
		return nil, fmt.Errorf("claim: a lease needs a positive ttl, otherwise it is expired on arrival")
	}
	const q = `
		INSERT INTO leases (task_id, owner, fence, expires_at)
		VALUES ($1, $2, 1, now() + make_interval(secs => $3))
		ON CONFLICT (task_id)
		DO UPDATE SET owner = EXCLUDED.owner,
		              fence = leases.fence + 1,
		              acquired_at = now(),
		              expires_at = EXCLUDED.expires_at,
		              released_at = NULL,
		              released_by = ''
		WHERE leases.released_at IS NOT NULL OR leases.expires_at <= now()
		RETURNING ` + leaseColumns
	lease, err := scanLease(d.QueryRowContext(ctx, q, taskID, owner, ttl.Seconds()))
	if err == nil {
		return lease, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("claim task %d: %w", taskID, err)
	}
	// No row came back: the conflict fired and the WHERE said the lease is
	// neither released nor expired. Read it so the refusal can name the holder.
	live, liveErr := d.LiveLease(ctx, taskID)
	if liveErr != nil || live == nil {
		return nil, fmt.Errorf("claim task %d: refused and the live lease could not be read: %v", taskID, liveErr)
	}
	return nil, &LeaseHeldError{Owner: live.Owner, ExpiresAt: live.ExpiresAt}
}

// LiveLease returns the lease currently standing in the way of a claim, or nil
// when the task is free. An expired lease that nobody has taken over yet is not
// live: the next claim walks over it.
func (d *DB) LiveLease(ctx context.Context, taskID int64) (*Lease, error) {
	const q = `SELECT ` + leaseColumns + ` FROM leases
		WHERE task_id = $1 AND released_at IS NULL AND expires_at > now()`
	lease, err := scanLease(d.QueryRowContext(ctx, q, taskID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("live lease for task %d: %w", taskID, err)
	}
	return lease, nil
}

// ReleaseLease gives the task up. The fence and owner have to match the live
// lease: a worker whose claim expired has no business releasing the claim
// somebody else now holds.
func (d *DB) ReleaseLease(ctx context.Context, taskID int64, owner string, fence int64) error {
	owner = strings.TrimSpace(owner)
	if owner == "" {
		return fmt.Errorf("release: an owner is required")
	}
	res, err := d.ExecContext(ctx, `UPDATE leases SET released_at = now(), released_by = $3
		WHERE task_id = $1 AND owner = $2 AND fence = $4 AND released_at IS NULL`,
		taskID, owner, owner, fence)
	if err != nil {
		return fmt.Errorf("release lease on task %d: %w", taskID, err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("release lease on task %d: %w", taskID, err)
	}
	if n == 0 {
		return fmt.Errorf("release lease on task %d as %q fence %d: %w", taskID, owner, fence, ErrLeaseStale)
	}
	return nil
}

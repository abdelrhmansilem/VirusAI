package db

// Phase 024 T052: the hunting mode of one engagement, and the cached evidence a
// misconfig-mode run is allowed to read.

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

// Hunting modes.
const (
	HuntingLive            = "live"
	HuntingMisconfigCached = "misconfig_cached"
)

// HuntingMode reads the engagement's mode. A task that does not exist reads as
// live, which is the behaviour every engagement had before this column.
func (d *DB) HuntingMode(ctx context.Context, taskID int64) (string, error) {
	if taskID <= 0 {
		return HuntingLive, nil
	}
	var mode string
	if err := d.QueryRowContext(ctx, `SELECT hunting_mode FROM tasks WHERE id = $1`, taskID).Scan(&mode); err != nil {
		// A row that is not there is not a row that cannot be read. The default is
		// live, and an engagement the database has no row for - an older task, a
		// scope whose id no longer resolves - is exactly the engagement that was
		// running before this column existed. Only a row that exists and cannot be
		// read, or a value that is not a mode, is an error.
		if errors.Is(err, sql.ErrNoRows) {
			return HuntingLive, nil
		}
		return "", fmt.Errorf("hunting mode of task %d: %w", taskID, err)
	}
	if mode == "" {
		return HuntingLive, nil
	}
	if mode != HuntingLive && mode != HuntingMisconfigCached {
		return "", fmt.Errorf("hunting mode of task %d is %q, which is not a mode", taskID, mode)
	}
	return mode, nil
}

// SetHuntingMode writes the mode, refusing anything the column does not allow.
func (d *DB) SetHuntingMode(ctx context.Context, taskID int64, mode string) error {
	if taskID <= 0 {
		return fmt.Errorf("hunting mode: a task id is required")
	}
	mode = strings.ToLower(strings.TrimSpace(mode))
	if mode != HuntingLive && mode != HuntingMisconfigCached {
		return fmt.Errorf("hunting mode %q is not one of %q or %q", mode, HuntingLive, HuntingMisconfigCached)
	}
	if _, err := d.ExecContext(ctx, `UPDATE tasks SET hunting_mode = $2 WHERE id = $1`, taskID, mode); err != nil {
		return fmt.Errorf("hunting mode of task %d: %w", taskID, err)
	}
	return nil
}

// CachedEvidenceCount is how much traffic this engagement already captured, as
// snapshots bound to its findings. It is the only evidence a misconfig-mode run
// may read, so zero is the answer that says "nothing to analyse".
func (d *DB) CachedEvidenceCount(ctx context.Context, taskID int64) (int, error) {
	if taskID <= 0 {
		return 0, nil
	}
	var n int
	err := d.QueryRowContext(ctx, `SELECT count(*) FROM traffic_evidence_snapshots s
		WHERE EXISTS (SELECT 1 FROM finding_traffic_bindings b
		              JOIN findings f ON f.id = b.finding_id
		              WHERE b.snapshot_id = s.id AND f.task_id = $1)`, taskID).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("cached evidence of task %d: %w", taskID, err)
	}
	return n, nil
}

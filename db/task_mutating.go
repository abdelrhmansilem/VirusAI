package db

// Phase 024 T051: the mutating-probe opt-in of one engagement.
//
// Both halves are needed and neither implies the other: the flag says mutating
// probes were agreed to, the method list says which ones. An engagement with the
// flag on and no methods allows nothing, which is the safe reading of a
// half-configured scope.

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// MutatingProbes reads an engagement's opt-in.
func (d *DB) MutatingProbes(ctx context.Context, taskID int64) (allow bool, methods []string, err error) {
	if taskID <= 0 {
		return false, nil, nil
	}
	var raw []byte
	err = d.QueryRowContext(ctx, `SELECT allow_mutating_probes, mutating_probe_methods
		FROM tasks WHERE id = $1`, taskID).Scan(&allow, &raw)
	if err != nil {
		// A row that is not there is not a row that cannot be read: the default is
		// "no opt-in", which is what an engagement the database has no row for was
		// doing before this column existed. Only a row that exists and cannot be
		// read is an error.
		if errors.Is(err, sql.ErrNoRows) {
			return false, nil, nil
		}
		return false, nil, fmt.Errorf("mutating policy of task %d: %w", taskID, err)
	}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &methods); err != nil {
			return false, nil, fmt.Errorf("mutating policy of task %d: %w", taskID, err)
		}
	}
	return allow, methods, nil
}

// SetMutatingProbes writes the opt-in. Methods are upper-cased and de-duplicated;
// an empty list is stored as-is, because "allowed POST but no methods listed"
// must not be silently widened into "allowed POST".
func (d *DB) SetMutatingProbes(ctx context.Context, taskID int64, allow bool, methods []string) error {
	if taskID <= 0 {
		return fmt.Errorf("mutating policy: a task id is required")
	}
	clean := make([]string, 0, len(methods))
	seen := map[string]bool{}
	for _, m := range methods {
		m = strings.ToUpper(strings.TrimSpace(m))
		if m == "" || seen[m] {
			continue
		}
		seen[m] = true
		clean = append(clean, m)
	}
	encoded, err := json.Marshal(clean)
	if err != nil {
		return fmt.Errorf("mutating policy of task %d: %w", taskID, err)
	}
	if _, err := d.ExecContext(ctx, `UPDATE tasks
		SET allow_mutating_probes = $2, mutating_probe_methods = $3
		WHERE id = $1`, taskID, allow, encoded); err != nil {
		return fmt.Errorf("mutating policy of task %d: %w", taskID, err)
	}
	return nil
}

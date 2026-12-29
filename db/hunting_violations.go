package db

// Phase 019d T012: refused chain steps, recorded where an operator can see them.

import (
	"context"
	"time"
)

// HuntViolation is one refused attempt to act outside a role's chain stage.
type HuntViolation struct {
	ID        int64     `json:"id"`
	TaskID    int64     `json:"task_id"`
	AgentID   string    `json:"agent_id"`
	Role      string    `json:"role"`
	Tool      string    `json:"tool"`
	Stage     string    `json:"stage"`
	Reason    string    `json:"reason"`
	CreatedAt time.Time `json:"created_at"`
}

// RecordHuntViolation writes one refused attempt. It is called on the refusal
// path, so it never fails the caller's turn: the caller already has its refusal
// to return, and a failure to record must not turn a refusal into an error the
// model can retry around.
func (d *DB) RecordHuntViolation(ctx context.Context, v HuntViolation) error {
	_, err := d.ExecContext(ctx, `
INSERT INTO hunting_violations(task_id, agent_id, role, tool, stage, reason)
VALUES ($1, $2, $3, $4, $5, $6)`, v.TaskID, v.AgentID, v.Role, v.Tool, v.Stage, v.Reason)
	return err
}

// ListHuntViolations returns the refusals for a run, newest first.
func (d *DB) ListHuntViolations(ctx context.Context, taskID int64, limit int) ([]HuntViolation, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := d.QueryContext(ctx, `
SELECT id, task_id, agent_id, role, tool, stage, reason, created_at
FROM hunting_violations WHERE task_id=$1 ORDER BY created_at DESC, id DESC LIMIT $2`, taskID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []HuntViolation
	for rows.Next() {
		var v HuntViolation
		if err := rows.Scan(&v.ID, &v.TaskID, &v.AgentID, &v.Role, &v.Tool, &v.Stage, &v.Reason, &v.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// RecordHuntViolation on the exploration store: the tool set holds a store, not
// the DB handle, and a refused tool call still has to be recorded.
func (s *ExplorationStore) RecordHuntViolation(ctx context.Context, v HuntViolation) error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.RecordHuntViolation(ctx, v)
}

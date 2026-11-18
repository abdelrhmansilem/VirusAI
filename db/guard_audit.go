package db

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// GuardAuditEntry is the persisted form of one guard audit record (PERF-01).
type GuardAuditEntry struct {
	ID      int64  `json:"id"`
	TaskID  int64  `json:"task_id"`
	TS      int64  `json:"ts"`
	Tool    string `json:"tool"`
	Action  string `json:"action"`
	Reason  string `json:"reason"`
	Command string `json:"command"`
}

// GuardAuditFilter defines filtering parameters for the structured audit query (FR-14 / T3.6).
type GuardAuditFilter struct {
	TaskID int64
	Tool   string
	Action string
	Since  int64
	Until  int64
	Limit  int
	Offset int
}

// GuardAuditQueryResult returns filtered entries with total matched count.
type GuardAuditQueryResult struct {
	Entries []GuardAuditEntry `json:"entries"`
	Total   int64             `json:"total"`
	Limit   int               `json:"limit"`
	Offset  int               `json:"offset"`
}

// InsertGuardAudit appends one audit record for a task. Parameters are
// deliberately primitives instead of guard.AuditEntry: package guard's own
// test files import db, so db importing guard would form an import cycle.
func (d *DB) InsertGuardAudit(ctx context.Context, taskID, ts int64, tool, action, reason, command string) error {
	_, err := d.ExecContext(ctx,
		`INSERT INTO guard_audit(task_id,ts,tool,action,reason,command) VALUES($1,$2,$3,$4,$5,$6)`,
		taskID, ts, tool, action, reason, command)
	return err
}

// GuardAudit returns the most recent persisted entries for a task in
// chronological order (oldest first, matching Guard.Audit()). limit is clamped
// to [1,2000] to bound the response.
func (d *DB) GuardAudit(ctx context.Context, taskID int64, limit int) ([]GuardAuditEntry, error) {
	if limit <= 0 {
		limit = 200
	}
	if limit > 2000 {
		limit = 2000
	}
	rows, err := d.QueryContext(ctx, `SELECT id,task_id,ts,tool,action,reason,command FROM (
		SELECT id,task_id,ts,tool,action,reason,command FROM guard_audit
		WHERE task_id=$1 ORDER BY ts DESC, id DESC LIMIT $2
	) ORDER BY ts ASC, id ASC`, taskID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []GuardAuditEntry
	for rows.Next() {
		var e GuardAuditEntry
		if err := rows.Scan(&e.ID, &e.TaskID, &e.TS, &e.Tool, &e.Action, &e.Reason, &e.Command); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// QueryGuardAudit performs a parameterized query over guard audit logs with filtering and pagination (FR-14 / T3.6).
func (d *DB) QueryGuardAudit(ctx context.Context, f GuardAuditFilter) (*GuardAuditQueryResult, error) {
	limit := f.Limit
	if limit <= 0 {
		limit = 100
	}
	if limit > 2000 {
		limit = 2000
	}
	offset := f.Offset
	if offset < 0 {
		offset = 0
	}

	var where []string
	var args []any
	argIdx := 1

	if f.TaskID > 0 {
		where = append(where, fmt.Sprintf("task_id = $%d", argIdx))
		args = append(args, f.TaskID)
		argIdx++
	}
	if f.Tool != "" {
		where = append(where, fmt.Sprintf("tool = $%d", argIdx))
		args = append(args, f.Tool)
		argIdx++
	}
	if f.Action != "" {
		where = append(where, fmt.Sprintf("action = $%d", argIdx))
		args = append(args, f.Action)
		argIdx++
	}
	if f.Since > 0 {
		where = append(where, fmt.Sprintf("ts >= $%d", argIdx))
		args = append(args, f.Since)
		argIdx++
	}
	if f.Until > 0 {
		where = append(where, fmt.Sprintf("ts <= $%d", argIdx))
		args = append(args, f.Until)
		argIdx++
	}

	whereClause := ""
	if len(where) > 0 {
		whereClause = "WHERE " + strings.Join(where, " AND ")
	}

	countQ := fmt.Sprintf("SELECT COUNT(*) FROM guard_audit %s", whereClause)
	var total int64
	if err := d.QueryRowContext(ctx, countQ, args...).Scan(&total); err != nil {
		return nil, fmt.Errorf("guard audit count: %w", err)
	}

	queryQ := fmt.Sprintf(`SELECT id, task_id, ts, tool, action, reason, command 
		FROM guard_audit %s 
		ORDER BY ts DESC, id DESC 
		LIMIT $%d OFFSET $%d`, whereClause, argIdx, argIdx+1)
	args = append(args, limit, offset)

	rows, err := d.QueryContext(ctx, queryQ, args...)
	if err != nil {
		return nil, fmt.Errorf("guard audit query: %w", err)
	}
	defer rows.Close()

	entries := make([]GuardAuditEntry, 0)
	for rows.Next() {
		var e GuardAuditEntry
		if err := rows.Scan(&e.ID, &e.TaskID, &e.TS, &e.Tool, &e.Action, &e.Reason, &e.Command); err != nil {
			return nil, err
		}
		entries = append(entries, e)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return &GuardAuditQueryResult{
		Entries: entries,
		Total:   total,
		Limit:   limit,
		Offset:  offset,
	}, nil
}

// PurgeOldGuardAudit removes guard audit rows older than the specified retention duration (FR-05).
func (d *DB) PurgeOldGuardAudit(ctx context.Context, olderThan time.Duration) (int64, error) {
	cutoff := time.Now().Add(-olderThan).Unix()
	res, err := d.ExecContext(ctx, `DELETE FROM guard_audit WHERE ts < $1`, cutoff)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

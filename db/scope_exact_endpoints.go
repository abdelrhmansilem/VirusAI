package db

// Phase 024 T050: the stored exact-endpoint rules of one engagement.
//
// This file only stores what the owner wrote. Parsing and matching live in
// intercept/exact_scope.go, so there is one implementation of the rule language
// and the gate is the only thing that decides what a rule means.

import (
	"context"
	"fmt"
	"strings"
)

// ExactEndpoints returns the rules of a task's exact-endpoint profile, in the
// order they were written. No rows means the engagement did not opt in.
func (d *DB) ExactEndpoints(ctx context.Context, taskID int64) ([]string, error) {
	if taskID <= 0 {
		return nil, nil
	}
	rows, err := d.QueryContext(ctx, `SELECT rule FROM scope_exact_endpoints
		WHERE task_id = $1 ORDER BY position, id`, taskID)
	if err != nil {
		return nil, fmt.Errorf("exact endpoints of task %d: %w", taskID, err)
	}
	defer rows.Close()
	var rules []string
	for rows.Next() {
		var rule string
		if err := rows.Scan(&rule); err != nil {
			return nil, fmt.Errorf("exact endpoints of task %d: %w", taskID, err)
		}
		rules = append(rules, rule)
	}
	return rules, rows.Err()
}

// SetExactEndpoints replaces a task's profile. An empty list removes it, which
// turns the engagement back into a host-level one.
func (d *DB) SetExactEndpoints(ctx context.Context, taskID int64, rules []string) error {
	if taskID <= 0 {
		return fmt.Errorf("exact endpoints: a task id is required")
	}
	tx, err := d.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("exact endpoints of task %d: %w", taskID, err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `DELETE FROM scope_exact_endpoints WHERE task_id = $1`, taskID); err != nil {
		return fmt.Errorf("exact endpoints of task %d: %w", taskID, err)
	}
	for i, rule := range rules {
		rule = strings.TrimSpace(rule)
		if rule == "" {
			return fmt.Errorf("exact endpoints of task %d: rule %d is empty", taskID, i+1)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO scope_exact_endpoints (task_id, position, rule)
			VALUES ($1, $2, $3)`, taskID, i, rule); err != nil {
			return fmt.Errorf("exact endpoints of task %d: %w", taskID, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("exact endpoints of task %d: %w", taskID, err)
	}
	return nil
}

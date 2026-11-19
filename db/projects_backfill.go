package db

import (
	"context"
	"database/sql"
	"fmt"
	"log"
)

// BackfillProjectTaskLinks is the phase-015 data link. It runs once per engine
// startup, after migrations, inside the schema advisory lock (see db.Open), and
// makes the project the single context by linking legacy, unattributed tasks to
// a project.
//
// It is deterministic and idempotent:
//
//   - Orphan tasks (project_id IS NULL) are assigned to the active project.
//   - If no project is active, the most recent existing project is activated
//     (so the one-active invariant holds and the dashboard has a context), and
//     orphans are adopted into it.
//   - If no project exists at all, one "Default" project is created and activated
//     (FR-002), and orphans are adopted into it.
//
// It never rewrites a non-null project_id (a task already bound to a project
// stays bound), never deletes a project, and is a no-op when no orphan task
// exists — so a second run does nothing. The number of rows adopted is returned
// for tests and logged on one line.
func (d *DB) BackfillProjectTaskLinks(ctx context.Context) (int64, error) {
	var orphans int64
	if err := d.QueryRowContext(ctx, `SELECT count(*) FROM tasks WHERE project_id IS NULL`).Scan(&orphans); err != nil {
		return 0, fmt.Errorf("count orphan tasks: %w", err)
	}
	if orphans == 0 {
		return 0, nil
	}

	projectID, err := d.backfillTargetProject(ctx)
	if err != nil {
		return 0, err
	}

	res, err := d.ExecContext(ctx, `UPDATE tasks SET project_id=$1 WHERE project_id IS NULL`, projectID)
	if err != nil {
		return 0, fmt.Errorf("adopt orphan tasks: %w", err)
	}
	adopted, _ := res.RowsAffected()
	log.Printf("[projects] backfill adopted %d orphan task(s) into project %d", adopted, projectID)
	return adopted, nil
}

// backfillTargetProject resolves the project orphan tasks are adopted into. It
// never deletes a project.
//
// Resolution order, first hit wins:
//
//  1. The active project.
//  2. The most recent existing project (activated so the one-active invariant
//     holds; the operator's last engagement is the most likely owner of legacy
//     tasks).
//  3. A freshly created "Default" project, created and activated (FR-002).
func (d *DB) backfillTargetProject(ctx context.Context) (int64, error) {
	if active, err := d.ActiveProject(); err != nil {
		return 0, fmt.Errorf("read active project: %w", err)
	} else if active != nil {
		return active.ID, nil
	}

	// No active project. Prefer an existing project over inventing Default.
	var id int64
	err := d.QueryRowContext(ctx, `SELECT id FROM projects ORDER BY created_at DESC, id DESC LIMIT 1`).Scan(&id)
	switch {
	case err == nil:
		p, err := d.ActivateProject(id)
		if err != nil {
			return 0, fmt.Errorf("activate most recent project: %w", err)
		}
		if p == nil {
			return 0, fmt.Errorf("activate most recent project: project %d vanished", id)
		}
		return id, nil
	case err == sql.ErrNoRows:
		// No project at all: create Default and activate (FR-002).
		p, err := d.CreateProject("Default", "Created by project-context backfill to adopt legacy tasks", "")
		if err != nil {
			return 0, fmt.Errorf("create default project: %w", err)
		}
		if _, err := d.ActivateProject(p.ID); err != nil {
			return 0, fmt.Errorf("activate default project: %w", err)
		}
		return p.ID, nil
	default:
		return 0, fmt.Errorf("read most recent project: %w", err)
	}
}

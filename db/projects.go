package db

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

// Project is one engagement container: it owns sessions and project-bound
// memory facts. At most one project is active at a time — that invariant is the
// partial unique index idx_projects_one_active, not a handler convention.
type Project struct {
	ID            int64     `json:"id"`
	Name          string    `json:"name"`
	Description   string    `json:"description"`
	WorkspaceRoot string    `json:"workspace_root"`
	Active        bool      `json:"active"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
	SessionCount  int       `json:"session_count"`
	FactCount     int       `json:"fact_count"`
}

// ProjectSession is one working block bound to a project. scope_snapshot is
// taken once at start (the active task's scope at that moment) and never
// rewritten, so a later scope edit cannot change what an old session claimed.
type ProjectSession struct {
	ID            int64           `json:"id"`
	ProjectID     int64           `json:"project_id"`
	Title         string          `json:"title"`
	StartedAt     time.Time       `json:"started_at"`
	ClosedAt      *time.Time      `json:"closed_at"`
	Summary       string          `json:"summary"`
	ScopeSnapshot json.RawMessage `json:"scope_snapshot"`
}

var (
	ErrProjectNotFound       = errors.New("project not found")
	ErrProjectNameEmpty      = errors.New("project name cannot be empty")
	ErrProjectNameDuplicate  = errors.New("project name already exists")
	ErrProjectSessionMissing = errors.New("project session not found")
)

// ProjectSessionMismatch reports the real session count of a project whose
// delete was requested with a different confirm_sessions value. The count is
// carried so the caller can put it in the refusal body.
type ProjectSessionMismatch struct{ Count int }

func (e *ProjectSessionMismatch) Error() string {
	return fmt.Sprintf("project has %d sessions", e.Count)
}

const projectCols = `p.id, p.name, p.description, p.workspace_root, p.active, p.created_at, p.updated_at,
 COALESCE((SELECT count(*) FROM project_sessions s WHERE s.project_id=p.id),0),
 COALESCE((SELECT count(*) FROM memory_facts f WHERE f.project_id=p.id),0)`

const projectSessionCols = `id, project_id, title, started_at, closed_at, summary, scope_snapshot`

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func scanProject(sc interface{ Scan(...any) error }) (*Project, error) {
	var p Project
	if err := sc.Scan(&p.ID, &p.Name, &p.Description, &p.WorkspaceRoot, &p.Active,
		&p.CreatedAt, &p.UpdatedAt, &p.SessionCount, &p.FactCount); err != nil {
		return nil, err
	}
	return &p, nil
}

func scanProjectSession(sc interface{ Scan(...any) error }) (*ProjectSession, error) {
	var s ProjectSession
	var snapshot []byte
	if err := sc.Scan(&s.ID, &s.ProjectID, &s.Title, &s.StartedAt, &s.ClosedAt, &s.Summary, &snapshot); err != nil {
		return nil, err
	}
	if len(snapshot) == 0 {
		snapshot = []byte(`{}`)
	}
	s.ScopeSnapshot = json.RawMessage(snapshot)
	return &s, nil
}

// ListProjects returns every project newest first.
func (d *DB) ListProjects() ([]*Project, error) {
	rows, err := d.Query(`SELECT ` + projectCols + ` FROM projects p ORDER BY p.created_at DESC, p.id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Project{}
	for rows.Next() {
		p, err := scanProject(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// CreateProject inserts a project. Names are unique case-insensitively; a
// duplicate is ErrProjectNameDuplicate, backed by idx_projects_name.
func (d *DB) CreateProject(name, description, workspaceRoot string) (*Project, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, ErrProjectNameEmpty
	}
	var id int64
	err := d.QueryRow(`INSERT INTO projects(name, description, workspace_root) VALUES ($1,$2,$3) RETURNING id`,
		name, strings.TrimSpace(description), strings.TrimSpace(workspaceRoot)).Scan(&id)
	if isUniqueViolation(err) {
		return nil, ErrProjectNameDuplicate
	}
	if err != nil {
		return nil, err
	}
	return d.GetProject(id)
}

// GetProject returns one project with its session and fact counts, or nil.
func (d *DB) GetProject(id int64) (*Project, error) {
	p, err := scanProject(d.QueryRow(`SELECT `+projectCols+` FROM projects p WHERE p.id=$1`, id))
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return p, err
}

// ActiveProject returns the current project, or nil when none is active.
func (d *DB) ActiveProject() (*Project, error) {
	p, err := scanProject(d.QueryRow(`SELECT ` + projectCols + ` FROM projects p WHERE p.active LIMIT 1`))
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return p, err
}

// ProjectPatch is a partial project update; nil fields are left untouched.
type ProjectPatch struct {
	Name          *string
	Description   *string
	WorkspaceRoot *string
}

// UpdateProject applies a partial update and returns the fresh row (nil = not
// found). A rename to an existing name is ErrProjectNameDuplicate.
func (d *DB) UpdateProject(id int64, patch ProjectPatch) (*Project, error) {
	if patch.Name != nil {
		name := strings.TrimSpace(*patch.Name)
		if name == "" {
			return nil, ErrProjectNameEmpty
		}
		patch.Name = &name
	}
	var got int64
	err := d.QueryRow(`UPDATE projects SET
	name           = CASE WHEN $2 THEN $3 ELSE name END,
	description    = CASE WHEN $4 THEN $5 ELSE description END,
	workspace_root = CASE WHEN $6 THEN $7 ELSE workspace_root END
WHERE id=$1 RETURNING id`,
		id, patch.Name != nil, patch.Name, patch.Description != nil, patch.Description,
		patch.WorkspaceRoot != nil, patch.WorkspaceRoot).Scan(&got)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if isUniqueViolation(err) {
		return nil, ErrProjectNameDuplicate
	}
	if err != nil {
		return nil, err
	}
	return d.GetProject(id)
}

// ActivateProject makes one project active and deactivates the previous one in
// the same transaction, so the partial unique index never sees two active rows.
// Returns nil when the id does not exist.
func (d *DB) ActivateProject(id int64) (*Project, error) {
	tx, err := d.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`UPDATE projects SET active=false WHERE active AND id<>$1`, id); err != nil {
		return nil, err
	}
	res, err := tx.Exec(`UPDATE projects SET active=true WHERE id=$1`, id)
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return nil, nil
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return d.GetProject(id)
}

// ProjectTaskMismatch reports the real task count when a delete confirmation
// does not match it (015 confirm_tasks guard). Tasks survive project deletion
// (FK ON DELETE SET NULL), so the guard makes un-binding them a deliberate act.
type ProjectTaskMismatch struct{ Count int }

func (m *ProjectTaskMismatch) Error() string {
	return fmt.Sprintf("project has %d tasks", m.Count)
}

// DeleteProject removes a project (sessions and memory facts cascade) only when
// confirmSessions equals the real session count AND confirmTasks equals the real
// bound-task count. Any other value — including the absent defaults while such
// rows exist — is a *ProjectSessionMismatch or *ProjectTaskMismatch.
func (d *DB) DeleteProject(id int64, confirmSessions, confirmTasks int) error {
	tx, err := d.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// The row lock blocks a concurrent session insert (its FK takes KEY SHARE),
	// so the count inspected here is the count deleted.
	var locked int64
	if err := tx.QueryRow(`SELECT id FROM projects WHERE id=$1 FOR UPDATE`, id).Scan(&locked); err != nil {
		if err == sql.ErrNoRows {
			return ErrProjectNotFound
		}
		return err
	}
	var count int
	if err := tx.QueryRow(`SELECT count(*) FROM project_sessions WHERE project_id=$1`, id).Scan(&count); err != nil {
		return err
	}
	if confirmSessions != count {
		return &ProjectSessionMismatch{Count: count}
	}
	var taskCount int
	if err := tx.QueryRow(`SELECT count(*) FROM tasks WHERE project_id=$1`, id).Scan(&taskCount); err != nil {
		return err
	}
	if confirmTasks != taskCount {
		return &ProjectTaskMismatch{Count: taskCount}
	}
	if _, err := tx.Exec(`DELETE FROM projects WHERE id=$1`, id); err != nil {
		return err
	}
	return tx.Commit()
}

// ProjectTaskIDs returns the ids of every task bound to the project, newest
// first (idx_tasks_project). Unknown projects simply return an empty slice.
func (d *DB) ProjectTaskIDs(projectID int64) ([]int64, error) {
	rows, err := d.Query(`SELECT id FROM tasks WHERE project_id=$1 ORDER BY created_at DESC, id DESC`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []int64{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// ProjectOverview is the per-project dashboard snapshot (015 FR-009): the
// counts every dashboard widget renders, all scoped to one project.
type ProjectOverview struct {
	ProjectID    int64  `json:"project_id"`
	Name         string `json:"name"`
	TaskCount    int    `json:"task_count"`
	FindingCount int    `json:"finding_count"`
	SessionCount int    `json:"session_count"`
	AssetCount   int    `json:"asset_count"`
}

// ProjectOverviewCounts aggregates the project's dashboard numbers in one
// query batch. An unknown project returns ErrProjectNotFound.
func (d *DB) ProjectOverviewCounts(projectID int64) (*ProjectOverview, error) {
	ov := &ProjectOverview{ProjectID: projectID}
	if err := d.QueryRow(`SELECT name FROM projects WHERE id=$1`, projectID).Scan(&ov.Name); err != nil {
		if err == sql.ErrNoRows {
			return nil, ErrProjectNotFound
		}
		return nil, err
	}
	if err := d.QueryRow(`SELECT count(*) FROM tasks WHERE project_id=$1`, projectID).Scan(&ov.TaskCount); err != nil {
		return nil, err
	}
	if err := d.QueryRow(`SELECT count(*) FROM findings f LEFT JOIN tasks t ON f.task_id=t.id WHERE t.project_id=$1`, projectID).Scan(&ov.FindingCount); err != nil {
		return nil, err
	}
	if err := d.QueryRow(`SELECT count(*) FROM project_sessions WHERE project_id=$1`, projectID).Scan(&ov.SessionCount); err != nil {
		return nil, err
	}
	if err := d.QueryRow(`SELECT count(*) FROM assets a WHERE EXISTS (
		SELECT 1 FROM tasks t WHERE t.project_id = $1 AND t.id = ANY(a.task_ids)
	)`, projectID).Scan(&ov.AssetCount); err != nil {
		return nil, err
	}
	return ov, nil
}

// ListProjectSessions returns a project's sessions newest first.
func (d *DB) ListProjectSessions(projectID int64) ([]*ProjectSession, error) {
	rows, err := d.Query(`SELECT `+projectSessionCols+` FROM project_sessions WHERE project_id=$1 ORDER BY started_at DESC, id DESC`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*ProjectSession{}
	for rows.Next() {
		s, err := scanProjectSession(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// CreateProjectSession opens a session on a project. snapshot is stored as
// given; empty means {} (no active task at start).
func (d *DB) CreateProjectSession(projectID int64, title string, snapshot json.RawMessage) (*ProjectSession, error) {
	var exists int64
	if err := d.QueryRow(`SELECT id FROM projects WHERE id=$1`, projectID).Scan(&exists); err != nil {
		if err == sql.ErrNoRows {
			return nil, ErrProjectNotFound
		}
		return nil, err
	}
	if len(snapshot) == 0 {
		snapshot = json.RawMessage(`{}`)
	}
	return scanProjectSession(d.QueryRow(`
INSERT INTO project_sessions(project_id, title, scope_snapshot) VALUES ($1,$2,$3)
RETURNING `+projectSessionCols, projectID, strings.TrimSpace(title), string(snapshot)))
}

// ProjectSessionPatch is a partial session update; nil fields are untouched.
type ProjectSessionPatch struct {
	Title   *string
	Summary *string
	Close   bool
}

// UpdateProjectSession applies a partial update (nil = not found). Close stamps
// closed_at once: closing an already closed session is a no-op, not a re-stamp.
func (d *DB) UpdateProjectSession(id int64, patch ProjectSessionPatch) (*ProjectSession, error) {
	s, err := scanProjectSession(d.QueryRow(`UPDATE project_sessions SET
	title     = CASE WHEN $2 THEN $3 ELSE title END,
	summary   = CASE WHEN $4 THEN $5 ELSE summary END,
	closed_at = CASE WHEN $6 THEN COALESCE(closed_at, now()) ELSE closed_at END
WHERE id=$1 RETURNING `+projectSessionCols,
		id, patch.Title != nil, patch.Title, patch.Summary != nil, patch.Summary, patch.Close))
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return s, err
}

// DeleteProjectSession removes one session; rows==0 means it was already gone.
func (d *DB) DeleteProjectSession(id int64) (bool, error) {
	res, err := d.Exec(`DELETE FROM project_sessions WHERE id=$1`, id)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// SessionScopeSnapshot renders a session's start snapshot from the task's
// current scope rows: {task_id, scope:[{kind,value}], captured_at}. No task
// (taskID <= 0) or an unreadable scope yields {} — the snapshot is evidence,
// never a reason to fail opening a session.
func (d *DB) SessionScopeSnapshot(taskID int64) json.RawMessage {
	if taskID <= 0 {
		return json.RawMessage(`{}`)
	}
	type scopeRow struct {
		Kind  string `json:"kind"`
		Value string `json:"value"`
	}
	rows, err := d.Query(`SELECT kind, COALESCE(domain,''), COALESCE(net::text,''), COALESCE(value,'')
FROM task_scope WHERE task_id=$1 ORDER BY id`, taskID)
	if err != nil {
		return json.RawMessage(`{}`)
	}
	defer rows.Close()
	scope := []scopeRow{}
	for rows.Next() {
		var kind, domain, net, value string
		if err := rows.Scan(&kind, &domain, &net, &value); err != nil {
			return json.RawMessage(`{}`)
		}
		v := domain
		if v == "" {
			v = net
		}
		if v == "" {
			v = value
		}
		scope = append(scope, scopeRow{Kind: kind, Value: v})
	}
	if err := rows.Err(); err != nil {
		return json.RawMessage(`{}`)
	}
	snapshot, err := json.Marshal(map[string]any{
		"task_id":     taskID,
		"scope":       scope,
		"captured_at": time.Now().UTC().Format(time.RFC3339),
	})
	if err != nil {
		return json.RawMessage(`{}`)
	}
	return snapshot
}

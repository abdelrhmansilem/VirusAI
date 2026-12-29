package db

// Phase 019: the run's shared hunting state — one threat model per target, its
// append-only amendments, and the run's notes and todos (spec T002).
//
// The store deliberately has no "replace the model body" call that an agent can
// reach: SaveThreatModel is the writer for the initial body and for a fold, and
// AddAmendment is the only way an agent contributes after that. That is what
// makes "the original body is unchanged" (US1 acceptance 3) a property of the
// schema and the API rather than a convention.

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// ErrThreatModelNotFound is returned by lookups for a target that has no model
// yet. Callers turn it into the named not_found result the tool contract wants.
var ErrThreatModelNotFound = errors.New("threat model not found")

// ThreatModel is the shared model for one target in one run.
type ThreatModel struct {
	ID        int64     `json:"id"`
	TaskID    int64     `json:"task_id"`
	TargetKey string    `json:"target_key"`
	Body      string    `json:"body"`
	Mode      string    `json:"mode"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// ThreatModelAmendment is one attributed addition to a model.
type ThreatModelAmendment struct {
	ID             int64      `json:"id"`
	ModelID        int64      `json:"model_id"`
	AgentID        string     `json:"agent_id"`
	Body           string     `json:"body"`
	AcceptedAt     *time.Time `json:"accepted_at,omitempty"`
	AcceptedReason string     `json:"accepted_reason,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`
}

// RunNote is one attributed note in a run.
type RunNote struct {
	ID        int64     `json:"id"`
	TaskID    int64     `json:"task_id"`
	AgentID   string    `json:"agent_id"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"created_at"`
}

// RunTodo is one owned work item in a run.
type RunTodo struct {
	ID        int64     `json:"id"`
	TaskID    int64     `json:"task_id"`
	Owner     string    `json:"owner"`
	Surface   string    `json:"surface"`
	State     string    `json:"state"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// runTodoStates is the closed set of todo states; the column carries no CHECK,
// following the package convention that text enums are validated in Go.
var runTodoStates = map[string]bool{"open": true, "in_progress": true, "done": true, "dropped": true}

// SaveThreatModel inserts the model for (task, target) or replaces its body and
// mode when it already exists. It returns the stored row either way, so the
// caller can report the id and timestamps it will be amending.
func (d *DB) SaveThreatModel(ctx context.Context, m ThreatModel) (*ThreatModel, error) {
	if m.TaskID <= 0 {
		return nil, fmt.Errorf("save threat model: task id is required")
	}
	if m.TargetKey == "" {
		return nil, fmt.Errorf("save threat model: target key is required")
	}
	row := d.QueryRowContext(ctx, `
		INSERT INTO threat_models (task_id, target_key, body, mode)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (task_id, target_key) DO UPDATE
		SET body = EXCLUDED.body, mode = EXCLUDED.mode, updated_at = now()
		RETURNING id, task_id, target_key, body, mode, created_at, updated_at`,
		m.TaskID, m.TargetKey, m.Body, m.Mode)
	var out ThreatModel
	if err := row.Scan(&out.ID, &out.TaskID, &out.TargetKey, &out.Body, &out.Mode, &out.CreatedAt, &out.UpdatedAt); err != nil {
		return nil, fmt.Errorf("save threat model: %w", err)
	}
	return &out, nil
}

// GetThreatModel returns the model for a target, or ErrThreatModelNotFound.
func (d *DB) GetThreatModel(ctx context.Context, taskID int64, targetKey string) (*ThreatModel, error) {
	row := d.QueryRowContext(ctx, `
		SELECT id, task_id, target_key, body, mode, created_at, updated_at
		FROM threat_models WHERE task_id = $1 AND target_key = $2`, taskID, targetKey)
	var m ThreatModel
	err := row.Scan(&m.ID, &m.TaskID, &m.TargetKey, &m.Body, &m.Mode, &m.CreatedAt, &m.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrThreatModelNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get threat model: %w", err)
	}
	return &m, nil
}

// ListThreatModels returns every model of a task in creation order.
func (d *DB) ListThreatModels(ctx context.Context, taskID int64) ([]*ThreatModel, error) {
	rows, err := d.QueryContext(ctx, `
		SELECT id, task_id, target_key, body, mode, created_at, updated_at
		FROM threat_models WHERE task_id = $1 ORDER BY id`, taskID)
	if err != nil {
		return nil, fmt.Errorf("list threat models: %w", err)
	}
	defer rows.Close()
	var out []*ThreatModel
	for rows.Next() {
		var m ThreatModel
		if err := rows.Scan(&m.ID, &m.TaskID, &m.TargetKey, &m.Body, &m.Mode, &m.CreatedAt, &m.UpdatedAt); err != nil {
			return nil, fmt.Errorf("list threat models: %w", err)
		}
		out = append(out, &m)
	}
	return out, rows.Err()
}

// AddAmendment appends an attributed amendment to a model and returns it. The
// model body is never touched here.
func (d *DB) AddAmendment(ctx context.Context, modelID int64, agentID, body string) (*ThreatModelAmendment, error) {
	if body == "" {
		return nil, fmt.Errorf("add amendment: body is required")
	}
	row := d.QueryRowContext(ctx, `
		INSERT INTO threat_model_amendments (model_id, agent_id, body)
		VALUES ($1, $2, $3)
		RETURNING id, model_id, agent_id, body, accepted_at, accepted_reason, created_at`,
		modelID, agentID, body)
	var a ThreatModelAmendment
	if err := row.Scan(&a.ID, &a.ModelID, &a.AgentID, &a.Body, &a.AcceptedAt, &a.AcceptedReason, &a.CreatedAt); err != nil {
		return nil, fmt.Errorf("add amendment: %w", err)
	}
	return &a, nil
}

// ListAmendments returns a model's amendments oldest first.
func (d *DB) ListAmendments(ctx context.Context, modelID int64) ([]*ThreatModelAmendment, error) {
	rows, err := d.QueryContext(ctx, `
		SELECT id, model_id, agent_id, body, accepted_at, accepted_reason, created_at
		FROM threat_model_amendments WHERE model_id = $1 ORDER BY id`, modelID)
	if err != nil {
		return nil, fmt.Errorf("list amendments: %w", err)
	}
	defer rows.Close()
	var out []*ThreatModelAmendment
	for rows.Next() {
		var a ThreatModelAmendment
		if err := rows.Scan(&a.ID, &a.ModelID, &a.AgentID, &a.Body, &a.AcceptedAt, &a.AcceptedReason, &a.CreatedAt); err != nil {
			return nil, fmt.Errorf("list amendments: %w", err)
		}
		out = append(out, &a)
	}
	return out, rows.Err()
}

// PendingAmendments returns the amendments nobody has folded or accepted yet.
// The finish gate refuses to close a scan while this is non-empty.
func (d *DB) PendingAmendments(ctx context.Context, modelID int64) ([]*ThreatModelAmendment, error) {
	rows, err := d.QueryContext(ctx, `
		SELECT id, model_id, agent_id, body, accepted_at, accepted_reason, created_at
		FROM threat_model_amendments WHERE model_id = $1 AND accepted_at IS NULL ORDER BY id`, modelID)
	if err != nil {
		return nil, fmt.Errorf("list pending amendments: %w", err)
	}
	defer rows.Close()
	var out []*ThreatModelAmendment
	for rows.Next() {
		var a ThreatModelAmendment
		if err := rows.Scan(&a.ID, &a.ModelID, &a.AgentID, &a.Body, &a.AcceptedAt, &a.AcceptedReason, &a.CreatedAt); err != nil {
			return nil, fmt.Errorf("list pending amendments: %w", err)
		}
		out = append(out, &a)
	}
	return out, rows.Err()
}

// AcceptAmendment marks an amendment as handled. A reason is required when the
// amendment is accepted rather than folded, so the report can explain why the
// model body does not contain it. Marking an already-accepted amendment is a
// no-op that still reports success, so a retried finish call is safe.
func (d *DB) AcceptAmendment(ctx context.Context, amendmentID int64, reason string) error {
	res, err := d.ExecContext(ctx, `
		UPDATE threat_model_amendments
		SET accepted_at = COALESCE(accepted_at, now()), accepted_reason = $2
		WHERE id = $1`, amendmentID, reason)
	if err != nil {
		return fmt.Errorf("accept amendment: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("accept amendment: %w", err)
	}
	if n == 0 {
		return fmt.Errorf("accept amendment: no amendment with id %d", amendmentID)
	}
	return nil
}

// AddNote appends an attributed note to a run.
func (d *DB) AddNote(ctx context.Context, taskID int64, agentID, body string) (*RunNote, error) {
	if body == "" {
		return nil, fmt.Errorf("add note: body is required")
	}
	row := d.QueryRowContext(ctx, `
		INSERT INTO run_notes (task_id, agent_id, body) VALUES ($1, $2, $3)
		RETURNING id, task_id, agent_id, body, created_at`, taskID, agentID, body)
	var n RunNote
	if err := row.Scan(&n.ID, &n.TaskID, &n.AgentID, &n.Body, &n.CreatedAt); err != nil {
		return nil, fmt.Errorf("add note: %w", err)
	}
	return &n, nil
}

// ListNotes returns a run's notes oldest first.
func (d *DB) ListNotes(ctx context.Context, taskID int64) ([]*RunNote, error) {
	rows, err := d.QueryContext(ctx, `
		SELECT id, task_id, agent_id, body, created_at FROM run_notes WHERE task_id = $1 ORDER BY id`, taskID)
	if err != nil {
		return nil, fmt.Errorf("list notes: %w", err)
	}
	defer rows.Close()
	var out []*RunNote
	for rows.Next() {
		var n RunNote
		if err := rows.Scan(&n.ID, &n.TaskID, &n.AgentID, &n.Body, &n.CreatedAt); err != nil {
			return nil, fmt.Errorf("list notes: %w", err)
		}
		out = append(out, &n)
	}
	return out, rows.Err()
}

// AddTodo creates a run todo in state open.
func (d *DB) AddTodo(ctx context.Context, taskID int64, owner, surface, body string) (*RunTodo, error) {
	if body == "" {
		return nil, fmt.Errorf("add todo: body is required")
	}
	row := d.QueryRowContext(ctx, `
		INSERT INTO run_todos (task_id, owner, surface, body) VALUES ($1, $2, $3, $4)
		RETURNING id, task_id, owner, surface, state, body, created_at, updated_at`,
		taskID, owner, surface, body)
	var t RunTodo
	if err := row.Scan(&t.ID, &t.TaskID, &t.Owner, &t.Surface, &t.State, &t.Body, &t.CreatedAt, &t.UpdatedAt); err != nil {
		return nil, fmt.Errorf("add todo: %w", err)
	}
	return &t, nil
}

// SetTodoState moves a todo to one of the four valid states.
func (d *DB) SetTodoState(ctx context.Context, todoID int64, state string) (*RunTodo, error) {
	if !runTodoStates[state] {
		return nil, fmt.Errorf("set todo state: %q is not one of open, in_progress, done, dropped", state)
	}
	row := d.QueryRowContext(ctx, `
		UPDATE run_todos SET state = $2, updated_at = now() WHERE id = $1
		RETURNING id, task_id, owner, surface, state, body, created_at, updated_at`, todoID, state)
	var t RunTodo
	if err := row.Scan(&t.ID, &t.TaskID, &t.Owner, &t.Surface, &t.State, &t.Body, &t.CreatedAt, &t.UpdatedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("set todo state: no todo with id %d", todoID)
		}
		return nil, fmt.Errorf("set todo state: %w", err)
	}
	return &t, nil
}

// ListTodos returns a run's todos oldest first.
func (d *DB) ListTodos(ctx context.Context, taskID int64) ([]*RunTodo, error) {
	rows, err := d.QueryContext(ctx, `
		SELECT id, task_id, owner, surface, state, body, created_at, updated_at
		FROM run_todos WHERE task_id = $1 ORDER BY id`, taskID)
	if err != nil {
		return nil, fmt.Errorf("list todos: %w", err)
	}
	defer rows.Close()
	var out []*RunTodo
	for rows.Next() {
		var t RunTodo
		if err := rows.Scan(&t.ID, &t.TaskID, &t.Owner, &t.Surface, &t.State, &t.Body, &t.CreatedAt, &t.UpdatedAt); err != nil {
			return nil, fmt.Errorf("list todos: %w", err)
		}
		out = append(out, &t)
	}
	return out, rows.Err()
}

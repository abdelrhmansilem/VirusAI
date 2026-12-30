package db

// Phase 024 T051b: staged execution for mutating probes.
//
// A staged probe is a request the engine built and did not send. It waits, with
// its target and its reason, until an operator releases it or it expires. Nothing
// in this file releases anything automatically: a release is a decision, and a
// decision that happens by itself is not one.
//
// The lifecycle is one way: staged -> released -> used, or staged -> discarded,
// or staged -> expired. A used, discarded or expired request is never revived; a
// new request is a new row.

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// StagedProbeTTL is how long a staged request waits before it expires. A request
// that sat unreleased for a day was not urgent when it was built, and releasing it
// later would send a probe nobody is watching for.
const StagedProbeTTL = 24 * time.Hour

// Staged probe states.
const (
	StagedProbeStaged    = "staged"
	StagedProbeReleased  = "released"
	StagedProbeUsed      = "used"
	StagedProbeDiscarded = "discarded"
	StagedProbeExpired   = "expired"
)

// StagedProbe is one recorded request.
type StagedProbe struct {
	ID         int64           `json:"id"`
	TaskID     int64           `json:"task_id"`
	Method     string          `json:"method"`
	URL        string          `json:"url"`
	Host       string          `json:"host"`
	Port       int             `json:"port"`
	Tool       string          `json:"tool"`
	Request    json.RawMessage `json:"request"`
	Reason     string          `json:"reason"`
	Status     string          `json:"status"`
	CreatedAt  time.Time       `json:"created_at"`
	ExpiresAt  time.Time       `json:"expires_at"`
	ReleasedAt *time.Time      `json:"released_at,omitempty"`
	ReleasedBy string          `json:"released_by,omitempty"`
	UsedAt     *time.Time      `json:"used_at,omitempty"`
}

// ErrProbeNotStaged is returned when a release names a request that is no longer
// waiting: released already, used, discarded, or expired.
var ErrProbeNotStaged = errors.New("probe is not staged")

// StageProbe records a mutating request instead of sending it. Staging the same
// (task, method, url) twice keeps one waiting row and returns its id, so a run
// that asks again does not pile up duplicates.
func (d *DB) StageProbe(ctx context.Context, p StagedProbe) (int64, error) {
	if p.TaskID <= 0 {
		return 0, fmt.Errorf("stage probe: a task id is required")
	}
	if strings.TrimSpace(p.Method) == "" || strings.TrimSpace(p.URL) == "" {
		return 0, fmt.Errorf("stage probe: a method and a url are required")
	}
	if strings.TrimSpace(p.Reason) == "" {
		return 0, fmt.Errorf("stage probe: a reason is required; a request that waits with no reason is a mystery for the operator")
	}
	req := p.Request
	if len(req) == 0 {
		req = json.RawMessage(`{}`)
	}
	var id int64
	err := d.QueryRowContext(ctx, `INSERT INTO staged_probes
		(task_id, method, url, host, port, tool, request, reason, expires_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8, now() + make_interval(secs => $9))
		ON CONFLICT (task_id, method, url) WHERE status = 'staged'
		DO UPDATE SET reason = EXCLUDED.reason
		RETURNING id`,
		p.TaskID, strings.ToUpper(strings.TrimSpace(p.Method)), p.URL, p.Host, p.Port, p.Tool, req, p.Reason,
		StagedProbeTTL.Seconds()).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("stage probe for task %d: %w", p.TaskID, err)
	}
	return id, nil
}

// ListStagedProbes returns a task's staged requests, newest first, with anything
// past its expiry marked expired first: a row that says "staged" after its expiry
// would be a request the operator thinks is still waiting.
func (d *DB) ListStagedProbes(ctx context.Context, taskID int64) ([]StagedProbe, error) {
	if _, err := d.ExecContext(ctx, `UPDATE staged_probes
		SET status = 'expired'
		WHERE task_id = $1 AND status = 'staged' AND expires_at <= now()`, taskID); err != nil {
		return nil, fmt.Errorf("staged probes of task %d: %w", taskID, err)
	}
	rows, err := d.QueryContext(ctx, `SELECT id, task_id, method, url, host, port, tool, request, reason,
		status, created_at, expires_at, released_at, released_by, used_at
		FROM staged_probes WHERE task_id = $1 ORDER BY created_at DESC, id DESC`, taskID)
	if err != nil {
		return nil, fmt.Errorf("staged probes of task %d: %w", taskID, err)
	}
	defer rows.Close()
	var out []StagedProbe
	for rows.Next() {
		var p StagedProbe
		var released, used sql.NullTime
		if err := rows.Scan(&p.ID, &p.TaskID, &p.Method, &p.URL, &p.Host, &p.Port, &p.Tool, &p.Request, &p.Reason,
			&p.Status, &p.CreatedAt, &p.ExpiresAt, &released, &p.ReleasedBy, &used); err != nil {
			return nil, fmt.Errorf("staged probes of task %d: %w", taskID, err)
		}
		if released.Valid {
			p.ReleasedAt = &released.Time
		}
		if used.Valid {
			p.UsedAt = &used.Time
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// ReleaseStagedProbe marks one request released. Only an operator runs this: it
// is a CLI command, not an agent tool, because a run that could release its own
// staged request would be staging nothing.
func (d *DB) ReleaseStagedProbe(ctx context.Context, id int64, by string) error {
	by = strings.TrimSpace(by)
	if by == "" {
		return fmt.Errorf("release probe %d: an operator name is required", id)
	}
	res, err := d.ExecContext(ctx, `UPDATE staged_probes
		SET status = 'released', released_at = now(), released_by = $2
		WHERE id = $1 AND status = 'staged' AND expires_at > now()`, id, by)
	if err != nil {
		return fmt.Errorf("release probe %d: %w", id, err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("release probe %d: %w", id, err)
	}
	if n == 0 {
		return fmt.Errorf("release probe %d: %w", id, ErrProbeNotStaged)
	}
	return nil
}

// DiscardStagedProbe drops a waiting request without releasing it.
func (d *DB) DiscardStagedProbe(ctx context.Context, id int64, by string) error {
	res, err := d.ExecContext(ctx, `UPDATE staged_probes
		SET status = 'discarded', released_at = now(), released_by = $2
		WHERE id = $1 AND status = 'staged'`, id, strings.TrimSpace(by))
	if err != nil {
		return fmt.Errorf("discard probe %d: %w", id, err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("discard probe %d: %w", id, ErrProbeNotStaged)
	}
	return nil
}

// TakeReleasedProbe consumes a released request that matches this one, and reports
// whether there was one. It is what lets a released probe be sent exactly once:
// the row moves to used in the same statement that finds it, so two workers cannot
// both spend it.
func (d *DB) TakeReleasedProbe(ctx context.Context, taskID int64, method, url string) (bool, error) {
	if taskID <= 0 {
		return false, nil
	}
	var id int64
	err := d.QueryRowContext(ctx, `UPDATE staged_probes
		SET status = 'used', used_at = now()
		WHERE id = (
			SELECT id FROM staged_probes
			WHERE task_id = $1 AND method = $2 AND url = $3 AND status = 'released' AND expires_at > now()
			ORDER BY released_at, id LIMIT 1)
		RETURNING id`, taskID, strings.ToUpper(strings.TrimSpace(method)), url).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("take released probe for task %d: %w", taskID, err)
	}
	return true, nil
}

package db

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// Phase 018: the persisted agent graph. Node ids are the 8-character strings
// the create_agent tool returns; every query keys on them (FR-001). All
// writes are plain statements — callers own their transactions, and the
// snapshot writer runs after every status change and message (FR-015).

// AgentNode is one vertex of the run's agent graph.
type AgentNode struct {
	ID           string          `json:"id"`
	TaskID       int64           `json:"task_id"`
	ParentID     *string         `json:"parent_id,omitempty"`
	Name         string          `json:"name"`
	RoleKey      string          `json:"role_key"`
	RoleSnapshot json.RawMessage `json:"role_snapshot"`
	Status       string          `json:"status"`
	Task         string          `json:"task"`
	Skills       json.RawMessage `json:"skills"`
	Scope        json.RawMessage `json:"scope"`
	TurnCount    int             `json:"turn_count"`
	CostCents    int64           `json:"cost_cents"`
	WaitKind     string          `json:"wait_kind,omitempty"`
	ChildTaskID  *int64          `json:"child_task_id,omitempty"`
	CreatedAt    time.Time       `json:"created_at"`
	FinishedAt   *time.Time      `json:"finished_at,omitempty"`
}

// AgentMessage is one mailbox entry.
type AgentMessage struct {
	ID        int64      `json:"id"`
	TaskID    int64      `json:"task_id"`
	Sender    string     `json:"sender"`
	Recipient string     `json:"recipient"`
	Type      string     `json:"type"`
	Priority  string     `json:"priority"`
	Body      string     `json:"body"`
	CreatedAt time.Time  `json:"created_at"`
	ReadAt    *time.Time `json:"read_at,omitempty"`
}

const agentNodeCols = `id, task_id, parent_id, name, role_key, role_snapshot, status, task, skills, scope,
	turn_count, cost_cents, wait_kind, child_task_id, created_at, finished_at`

func scanAgentNode(rows interface{ Scan(...any) error }) (*AgentNode, error) {
	n := &AgentNode{}
	var roleSnapshot, skills, scope []byte
	var parent sql.NullString
	var childTask sql.NullInt64
	var finished sql.NullTime
	if err := rows.Scan(&n.ID, &n.TaskID, &parent, &n.Name, &n.RoleKey, &roleSnapshot, &n.Status,
		&n.Task, &skills, &scope, &n.TurnCount, &n.CostCents, &n.WaitKind, &childTask,
		&n.CreatedAt, &finished); err != nil {
		return nil, err
	}
	if parent.Valid {
		p := parent.String
		n.ParentID = &p
	}
	if childTask.Valid {
		c := childTask.Int64
		n.ChildTaskID = &c
	}
	if finished.Valid {
		f := finished.Time
		n.FinishedAt = &f
	}
	n.RoleSnapshot = json.RawMessage(roleSnapshot)
	n.Skills = json.RawMessage(skills)
	n.Scope = json.RawMessage(scope)
	return n, nil
}

// InsertNode writes a new agent vertex. The caller has validated role, depth,
// duplicate task and scope subset (018 FR-003/FR-004) — this is the single
// insert site.
func (d *DB) InsertNode(n *AgentNode) error {
	if n.RoleSnapshot == nil {
		n.RoleSnapshot = json.RawMessage(`{}`)
	}
	if n.Skills == nil {
		n.Skills = json.RawMessage(`[]`)
	}
	if n.Scope == nil {
		n.Scope = json.RawMessage(`{}`)
	}
	var parent any
	if n.ParentID != nil {
		parent = *n.ParentID
	}
	var child any
	if n.ChildTaskID != nil {
		child = *n.ChildTaskID
	}
	row := d.QueryRow(`INSERT INTO agent_nodes
		(id, task_id, parent_id, name, role_key, role_snapshot, status, task, skills, scope, wait_kind, child_task_id)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)
		RETURNING `+agentNodeCols,
		n.ID, n.TaskID, parent, n.Name, n.RoleKey, string(n.RoleSnapshot), n.Status,
		n.Task, string(n.Skills), string(n.Scope), n.WaitKind, child)
	scanned, err := scanAgentNode(row)
	if err != nil {
		return err
	}
	*n = *scanned
	return nil
}

// UpdateStatus moves one node to a new status, stamps finished_at on terminal
// states and optionally records the wait kind. Returns the updated row.
func (d *DB) UpdateStatus(nodeID, status, waitKind string) (*AgentNode, error) {
	terminal := status == "completed" || status == "stopped" || status == "crashed" || status == "failed"
	q := `UPDATE agent_nodes SET status=$2, wait_kind=$3,
		turn_count = turn_count + CASE WHEN $2 = 'running' THEN 1 ELSE 0 END,
		finished_at = CASE WHEN $4 THEN now() ELSE finished_at END
	WHERE id=$1 RETURNING ` + agentNodeCols
	n, err := scanAgentNode(d.QueryRow(q, nodeID, status, waitKind, terminal))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrAgentNodeNotFound
	}
	return n, err
}

// WaitClaimTTL is how long a wait claim is honoured before it is treated as
// abandoned by a process that died mid-wait. It is longer than the wait ceiling
// so a legitimate long wait is never stolen from its owner.
const WaitClaimTTL = 2 * time.Hour

// WaitClaim is the state of a node's blocking-wait claim as ClaimWait found it.
type WaitClaim struct {
	Claimed bool
	// Age is how long the claim that refused this attempt has been held. Zero
	// when the claim was taken.
	Age time.Duration
	// OwnerTaskID is the task the node actually belongs to. It differs from the
	// caller's task when the caller asked for a node it does not own, which is
	// why the claim was refused.
	OwnerTaskID int64
	// NodeMissing reports that no node carries the id at all.
	NodeMissing bool
}

// ClaimWait takes the node's single blocking-wait claim for this turn (018
// FR-008). It is a conditional UPDATE, so concurrent callers - including
// callers in different processes - agree on exactly one winner.
//
// The claim is bound to the caller's task as well as the node: a coordinator
// running task A must not take the claim on a node that belongs to task B. The
// node id alone allowed that - ids are not secret and any future caller passing
// an id from outside its own run would have taken a stranger's claim.
func (d *DB) ClaimWait(taskID int64, nodeID string) (WaitClaim, error) {
	res, err := d.Exec(`UPDATE agent_nodes SET wait_claimed_at = now()
		WHERE id = $1 AND task_id = $2
		  AND (wait_claimed_at IS NULL OR wait_claimed_at < now() - $3::interval)`,
		nodeID, taskID, fmt.Sprintf("%d seconds", int(WaitClaimTTL.Seconds())))
	if err != nil {
		return WaitClaim{}, err
	}
	if n, err := res.RowsAffected(); err != nil {
		return WaitClaim{}, err
	} else if n == 1 {
		return WaitClaim{Claimed: true}, nil
	}
	// Refused: say why, so the caller can report a reason instead of a bare
	// "duplicate" the agent has to guess at.
	var owner int64
	var held sql.NullTime
	err = d.QueryRow(`SELECT task_id, wait_claimed_at FROM agent_nodes WHERE id = $1`, nodeID).
		Scan(&owner, &held)
	if errors.Is(err, sql.ErrNoRows) {
		return WaitClaim{NodeMissing: true}, nil
	}
	if err != nil {
		return WaitClaim{}, err
	}
	claim := WaitClaim{OwnerTaskID: owner}
	if held.Valid {
		claim.Age = time.Since(held.Time)
	}
	return claim, nil
}

// ReleaseWaitClaim drops the claim at the turn boundary, so the node's next
// turn may block once more. Bound to the task for the same reason ClaimWait is:
// releasing another task's node is not this run's to do.
func (d *DB) ReleaseWaitClaim(taskID int64, nodeID string) error {
	_, err := d.Exec(`UPDATE agent_nodes SET wait_claimed_at = NULL WHERE id = $1 AND task_id = $2`, nodeID, taskID)
	return err
}

// ErrAgentNodeNotFound is returned by node lookups for an unknown id.
var ErrAgentNodeNotFound = errors.New("agent node not found")

// GetAgentNode loads one node by its 8-char id.
func (d *DB) GetAgentNode(nodeID string) (*AgentNode, error) {
	n, err := scanAgentNode(d.QueryRow(`SELECT `+agentNodeCols+` FROM agent_nodes WHERE id=$1`, nodeID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrAgentNodeNotFound
	}
	return n, err
}

// ListByTask returns the task's whole graph, oldest first (stable tree order).
func (d *DB) ListByTask(taskID int64) ([]*AgentNode, error) {
	rows, err := d.Query(`SELECT `+agentNodeCols+` FROM agent_nodes WHERE task_id=$1 ORDER BY created_at, id`, taskID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*AgentNode{}
	for rows.Next() {
		n, err := scanAgentNode(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

// CountActiveByTask returns how many nodes of the task are still active
// (running / waiting / budget_paused) — the run-completion condition (FR-018).
func (d *DB) CountActiveByTask(taskID int64) (int, error) {
	var n int
	err := d.QueryRow(`SELECT count(*) FROM agent_nodes
		WHERE task_id=$1 AND status IN ('running','waiting','budget_paused')`, taskID).Scan(&n)
	return n, err
}

// InsertMessage appends one mailbox entry and returns it with its id.
func (d *DB) InsertMessage(m *AgentMessage) (*AgentMessage, error) {
	out := &AgentMessage{}
	err := d.QueryRow(`INSERT INTO agent_messages (task_id, sender, recipient, type, priority, body)
		VALUES ($1,$2,$3,$4,$5,$6)
		RETURNING id, task_id, sender, recipient, type, priority, body, created_at, read_at`,
		m.TaskID, m.Sender, m.Recipient, m.Type, m.Priority, m.Body).
		Scan(&out.ID, &out.TaskID, &out.Sender, &out.Recipient, &out.Type, &out.Priority,
			&out.Body, &out.CreatedAt, &out.ReadAt)
	if err != nil {
		return nil, err
	}
	return out, nil
}

// PendingFor returns a recipient's unread messages, urgent/normal/low priority
// first, oldest first inside a priority class (018 FR-006 ordering).
func (d *DB) PendingFor(recipient string) ([]*AgentMessage, error) {
	rows, err := d.Query(`SELECT id, task_id, sender, recipient, type, priority, body, created_at, read_at
		FROM agent_messages WHERE recipient=$1 AND read_at IS NULL
		ORDER BY CASE priority WHEN 'urgent' THEN 0 WHEN 'high' THEN 1 WHEN 'normal' THEN 2 ELSE 3 END, id`, recipient)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*AgentMessage{}
	for rows.Next() {
		m := &AgentMessage{}
		if err := rows.Scan(&m.ID, &m.TaskID, &m.Sender, &m.Recipient, &m.Type, &m.Priority,
			&m.Body, &m.CreatedAt, &m.ReadAt); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// MarkRead stamps read_at once on a batch of message ids.
func (d *DB) MarkRead(ids []int64) error {
	if len(ids) == 0 {
		return nil
	}
	_, err := d.Exec(`UPDATE agent_messages SET read_at = COALESCE(read_at, now()) WHERE id = ANY($1::bigint[])`, ids)
	return err
}

// SaveSnapshot upserts the task's crash-safety snapshot (FR-015).
func (d *DB) SaveSnapshot(taskID int64, snapshot json.RawMessage) error {
	_, err := d.Exec(`INSERT INTO agent_graph_snapshots (task_id, snapshot, updated_at)
		VALUES ($1,$2,now())
		ON CONFLICT (task_id) DO UPDATE SET snapshot=$2, updated_at=now()`, taskID, string(snapshot))
	return err
}

// LoadSnapshot reads the task's snapshot; nil when none exists (fresh run).
func (d *DB) LoadSnapshot(taskID int64) (json.RawMessage, error) {
	var raw []byte
	err := d.QueryRow(`SELECT snapshot FROM agent_graph_snapshots WHERE task_id=$1`, taskID).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return json.RawMessage(raw), nil
}

package server

// 021 T031: the production path into the fence.
//
// Until this existed, nothing in the product started a scan: the bridge could
// start one, and the gate could refuse one, but no route connected the two, so
// `strixScanGate` had no caller and the fence was a rule waiting for one. This
// is that caller, and it is the only one: the order is the security property -
// the gate decides first, a row is written second, and the bridge is asked last.

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"syscall"

	"github.com/Autumn-27/norma/mcp"
	"github.com/abdelrhmansilem/virusai/db"
)

// strixStartRequest is what an operator asks for. Nothing here decides scope:
// targets and the assertion are checked by the gate, which is the point.
type strixStartRequest struct {
	TaskID         int64    `json:"task_id"`
	Targets        []string `json:"targets"`
	ScopeAssertion string   `json:"scope_assertion"`
	Mode           string   `json:"mode"`
	Budget         int      `json:"budget"`
	TimeoutSeconds int      `json:"timeout_seconds"`
}

// strixStartResponse is what the caller gets back: the row it can poll, and the
// engine's own report of what it started.
type strixStartResponse struct {
	ID      int64  `json:"id"`
	ScanID  string `json:"scan_id"`
	Status  string `json:"status"`
	Policy  string `json:"policy"`
	PID     int    `json:"pid"`
	PGID    int    `json:"pgid"`
	RunDir  string `json:"run_dir"`
	State   string `json:"state"`
	Refusal string `json:"refusal,omitempty"`
}

// strixStartScanHandler answers POST /api/strix/scans.
func (s *Server) strixStartScanHandler(w http.ResponseWriter, r *http.Request) {
	if s.m == nil || s.m.pg == nil {
		writeErr(w, http.StatusServiceUnavailable, "no database")
		return
	}
	var req strixStartRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return
	}
	if len(req.Targets) == 0 {
		writeErr(w, http.StatusBadRequest, "a scan needs at least one target")
		return
	}

	ctx := r.Context()
	// The gate first, and nothing before it: config, capability, policy, targets,
	// scope assertion, allowlist, preflight. Every refusal writes its own
	// violation row, so a refused attempt leaves a record instead of a silence.
	if err := s.strixScanGate(ctx, StrixScanRequest{
		TaskID:         req.TaskID,
		Targets:        req.Targets,
		ScopeAssertion: req.ScopeAssertion,
		Mode:           req.Mode,
	}); err != nil {
		writeErr(w, http.StatusForbidden, err.Error())
		return
	}
	// A task that does not exist is the caller's mistake, not a server fault: the
	// scan row has a foreign key to it, so without this the insert fails with a
	// constraint message and a 500 - an operator reading that cannot tell a typo
	// from a broken database. Checked after the gate, so a refused scan still
	// leaves nothing but its violation row.
	if req.TaskID > 0 {
		var exists bool
		if err := s.m.pg.QueryRowContext(ctx,
			`SELECT EXISTS(SELECT 1 FROM tasks WHERE id=$1)`, req.TaskID).Scan(&exists); err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		if !exists {
			writeErr(w, http.StatusBadRequest, fmt.Sprintf("no task %d: a scan is started for a task that exists", req.TaskID))
			return
		}
	}

	cfg, err := loadStrixConfig(s.m.pg)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	// A row left live by an engine that is gone would block this task for ever:
	// the one-live-scan index would refuse every later start with "a scan is
	// already live". So the ledger is reconciled first, by the same rule the
	// bridge uses - a dead pid is not a live scan - before the index gets a say.
	if err := s.reconcileStrixLiveScan(ctx, req.TaskID); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}

	targets, _ := json.Marshal(req.Targets)
	var id int64
	// queued is written before the bridge is asked, because the concurrency rule
	// counts live rows: a row that appeared only after the spawn would let a
	// second request through the window.
	err = s.m.pg.QueryRowContext(ctx, `
INSERT INTO external_scans (task_id, status, policy, mode, targets, budget, timeout_secs, started_by)
VALUES (NULLIF($1,0), 'queued', $2, $3, $4, $5, $6, $7) RETURNING id`,
		req.TaskID, cfg.Policy, req.Mode, string(targets), fmt.Sprintf("%d", req.Budget),
		req.TimeoutSeconds, "api").Scan(&id)
	if err != nil {
		if isUniqueViolation(err) {
			writeErr(w, http.StatusConflict, "a scan is already live for this task")
			return
		}
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}

	// The stored allowlist is projected again before every start: an operator who
	// removed an entry between two scans must not be served the old file.
	if runRoot := strings.TrimSpace(os.Getenv(strixBridgeRunRootEnv)); runRoot != "" {
		if _, err := s.writeStrixAllowlistFile(runRoot); err != nil {
			_, _ = s.m.pg.ExecContext(ctx,
				`UPDATE external_scans SET status='failed', error=$2, finished_at=now() WHERE id=$1`, id, err.Error())
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
	}

	scanID := fmt.Sprintf("scan-%d", id)
	// 021 T032: the connection that spawns the engine is the one kept, because
	// the bridge's ownership of a scan is in memory in the process that started
	// it. A start on a dial-per-call connection would leave the scan unstoppable.
	s.strixSweepSessions(ctx)
	session, err := s.strixOpenSession(ctx, id)
	if err != nil {
		_, _ = s.m.pg.ExecContext(ctx,
			`UPDATE external_scans SET status='failed', error=$2, finished_at=now() WHERE id=$1`,
			id, err.Error())
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	payload, err := session.call(ctx, "scan_start", map[string]any{
		"scan_id":         scanID,
		"targets":         req.Targets,
		"scope_assertion": req.ScopeAssertion,
		"mode":            req.Mode,
		"budget":          req.Budget,
		"timeout_seconds": req.TimeoutSeconds,
	})
	if err != nil {
		// The row stays, as failed with the reason: an operator who tried and was
		// refused by the bridge needs to see that, not an empty answer. Nothing
		// was started, so nothing is owned: the connection goes.
		s.strixCloseSession(id)
		_, _ = s.m.pg.ExecContext(ctx,
			`UPDATE external_scans SET status='failed', error=$2, finished_at=now() WHERE id=$1`,
			id, err.Error())
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}

	pid := intField(payload, "pid")
	pgid := intField(payload, "pgid")
	runDir := stringField(payload, "run_dir")
	state := stringField(payload, "state")
	if state == "" {
		state = "running"
	}
	// running is written from what the bridge reported, not from the fact that the
	// call returned: an engine that exited at once is reported as such.
	status := "running"
	if state != "running" {
		status = "failed"
	}
	if _, err := s.m.pg.ExecContext(ctx, `
UPDATE external_scans
SET status=$2, pid=$3, run_dir=$4, started_at=now(),
    finished_at = CASE WHEN $2 = 'running' THEN NULL ELSE now() END,
    error = CASE WHEN $2 = 'running' THEN '' ELSE $5 END
WHERE id=$1 AND status='queued'`,
		id, status, pid, runDir, stringField(payload, "outcome")); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if status != "running" {
		// The engine is not running, so there is nothing to own: keeping the
		// connection would only be a bridge process waiting to be swept.
		s.strixCloseSession(id)
	}

	writeJSON(w, http.StatusAccepted, strixStartResponse{
		ID: id, ScanID: scanID, Status: status, Policy: cfg.Policy,
		PID: pid, PGID: pgid, RunDir: runDir, State: state,
	})
}

// callStrixTool calls one tool on the registered bridge and returns its JSON
// payload. It connects per call rather than holding a client: the bridge is a
// short-lived process and a held connection would go stale across a restart.
func (s *Server) callStrixTool(ctx context.Context, name string, args map[string]any) (map[string]any, error) {
	row, err := s.strixBridgeRowFromRegistry(ctx)
	if err != nil {
		return nil, err
	}
	client, err := connectMCP(ctx, row)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", errStrixUnreachable, err)
	}
	defer client.Close()
	return callMCPTool(ctx, client, name, args)
}

// callMCPTool calls one tool on an already connected bridge. It is split out of
// callStrixTool so the start can call on the connection it is going to keep
// (021 T032): a scan's owner is the process that spawned it, so the call that
// spawns it must be the call on the held connection.
func callMCPTool(ctx context.Context, client mcpClient, name string, args map[string]any) (map[string]any, error) {
	tools, err := client.Tools(ctx)
	if err != nil {
		return nil, fmt.Errorf("%w: it listed no tools: %v", errStrixUnreachable, err)
	}
	full := mcp.ToolName(strixBridgeServerName, name)
	for _, candidate := range tools {
		if candidate.Name() != full {
			continue
		}
		raw, err := json.Marshal(args)
		if err != nil {
			return nil, err
		}
		result, err := candidate.Call(ctx, raw, nil)
		if err != nil {
			return nil, err
		}
		text := ""
		if len(result.Content) > 0 {
			text = result.Content[0].Text
		}
		if result.IsError {
			if strings.TrimSpace(text) == "" {
				text = "the bridge refused the call without a reason"
			}
			return nil, errors.New(strings.TrimSpace(text))
		}
		payload := map[string]any{}
		if strings.TrimSpace(text) != "" {
			if err := json.Unmarshal([]byte(text), &payload); err != nil {
				return nil, fmt.Errorf("the bridge answered with something that is not JSON: %w", err)
			}
		}
		return payload, nil
	}
	return nil, fmt.Errorf("the bridge does not expose %s", full)
}

// strixBridgeRowFromRegistry reads the enabled registry row the sync wrote.
func (s *Server) strixBridgeRowFromRegistry(ctx context.Context) (*db.MCPServer, error) {
	all, err := s.m.pg.ListMCP()
	if err != nil {
		return nil, err
	}
	for _, row := range all {
		if row.Name == strixBridgeServerName && row.Enabled {
			return row, nil
		}
	}
	return nil, errors.New("the strix capability is not registered; enable it first")
}

func intField(payload map[string]any, key string) int {
	if value, ok := payload[key].(float64); ok {
		return int(value)
	}
	return 0
}

func stringField(payload map[string]any, key string) string {
	if value, ok := payload[key].(string); ok {
		return value
	}
	return ""
}

// isUniqueViolation is the "one live scan per task" index answering, not a
// database failure: the caller asked for a second scan on a task that has one.
func isUniqueViolation(err error) bool {
	return err != nil && strings.Contains(strings.ToLower(err.Error()), "duplicate key")
}

// reconcileStrixLiveScan closes the task's live row when its engine is gone, and
// returns nil when the row is genuinely live. The lifecycle after an exit - what
// the exit code means, what the run directory holds - is the runner's work, not
// this route's: this only refuses to call a dead process live.
func (s *Server) reconcileStrixLiveScan(ctx context.Context, taskID int64) error {
	if taskID <= 0 {
		return nil
	}
	var id int64
	var pid int
	var status string
	err := s.m.pg.QueryRowContext(ctx, `
SELECT id, COALESCE(pid,0), status FROM external_scans
WHERE task_id=$1 AND status IN ('queued','running') ORDER BY id DESC LIMIT 1`, taskID).
		Scan(&id, &pid, &status)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	reason := ""
	switch {
	case pid > 0 && strixProcessAlive(pid):
		return nil // genuinely live: the index will refuse the second start
	case pid > 0:
		reason = fmt.Sprintf("the engine (pid %d) is gone; the row was closed by the next start request", pid)
	default:
		reason = "the scan never reported a process; the row was closed by the next start request"
	}
	_, err = s.m.pg.ExecContext(ctx, `
UPDATE external_scans SET status='failed', error=$2, finished_at=now()
WHERE id=$1 AND status IN ('queued','running')`, id, reason)
	return err
}

// strixProcessAlive asks the OS whether a pid is a running process.
//
// A signal-0 check is not enough: a zombie answers it, and a container whose PID
// 1 does not reap leaves every finished engine as a zombie - so a dead scan would
// read as alive for ever and keep its task closed. The kernel's own state letter
// is the answer, with signal 0 as the fallback on a system without /proc.
func strixProcessAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	if state, ok := strixProcState(pid); ok {
		switch state {
		case "Z", "X", "x":
			return false
		}
		return true
	}
	proc, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	err = proc.Signal(syscall.Signal(0))
	if err == nil {
		return true
	}
	return errors.Is(err, os.ErrPermission)
}

// strixProcState is the state letter from /proc/<pid>/stat, or ok=false when the
// file cannot be read (a system without /proc, or a pid that is gone).
func strixProcState(pid int) (string, bool) {
	raw, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return "", false
	}
	// The command name is in parentheses and may contain spaces, so the state is
	// the first field after the last closing paren.
	idx := strings.LastIndex(string(raw), ")")
	if idx < 0 || idx+2 >= len(raw) {
		return "", false
	}
	fields := strings.Fields(string(raw[idx+1:]))
	if len(fields) == 0 {
		return "", false
	}
	return fields[0], true
}

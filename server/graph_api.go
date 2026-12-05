package server

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/abdelrhmansilem/virusai/agent"
	"github.com/abdelrhmansilem/virusai/server/toolaudit"
)

// Phase 018 T-027: read-only agent-graph API.
//
// GET /api/tasks/{id}/agent-graph returns the persisted squad graph of one task:
// the depth-preordered tree, per-status counts and the active total. It is a
// pure read — no mutation, no spawn, no stop. Auth is the global JWT middleware;
// task visibility is the same rule every /api/tasks/{id} handler uses (unknown
// or deleted task is a 404). The graph itself is task-scoped by construction:
// Coordinator.Graph only lists rows whose task_id equals this task.
func (s *Server) taskAgentGraph(w http.ResponseWriter, r *http.Request) {
	t, ok := s.m.Task(r.PathValue("id"))
	if !ok || t == nil {
		writeErr(w, 404, "task not found")
		return
	}
	taskID, err := strconv.ParseInt(t.ID, 10, 64)
	if err != nil || taskID <= 0 {
		writeErr(w, 400, "invalid task id")
		return
	}
	c := s.squadCoordinatorFor(taskID)
	if c == nil {
		writeErr(w, 503, "agent graph unavailable")
		return
	}
	// Empty caller id: nobody is marked Self in an operator view.
	view, err := c.Graph("")
	if err != nil {
		writeErr(w, 500, "agent graph query failed")
		return
	}
	if view.Tree == nil {
		view.Tree = []*agent.GraphNodeRow{}
	}
	if view.Counts == nil {
		view.Counts = map[string]int{}
	}
	writeJSON(w, 200, view)
}

// Phase 018 T-028: operator stop. The web graph view may stop a node, but only
// through this route, never by claiming to be an agent. Three properties make
// it safe to expose:
//   - the node must belong to the task in the path (no cross-task stop);
//   - the caller is the operator (`""`), not a graph node, so the agent-side
//     ownership checks cannot be forged from the browser;
//   - every accepted call writes one audited `tool_use` activity row with
//     actor="operator", the node and the exact outcome. An audit write failure
//     fails the request instead of a silent stop.
func (s *Server) taskAgentGraphStop(w http.ResponseWriter, r *http.Request) {
	t, ok := s.m.Task(r.PathValue("id"))
	if !ok || t == nil {
		writeErr(w, 404, "task not found")
		return
	}
	taskID, err := strconv.ParseInt(t.ID, 10, 64)
	if err != nil || taskID <= 0 {
		writeErr(w, 400, "invalid task id")
		return
	}
	if t.Store == nil {
		writeErr(w, 503, "task has no activity store")
		return
	}
	var req struct {
		NodeID  string `json:"node_id"`
		Cascade bool   `json:"cascade"`
		Reason  string `json:"reason"`
	}
	if err := decode(r, &req); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	req.NodeID = strings.TrimSpace(req.NodeID)
	if req.NodeID == "" {
		writeErr(w, 400, "node_id is required")
		return
	}
	node, err := s.m.PG().GetAgentNode(req.NodeID)
	if err != nil || node == nil || node.TaskID != taskID {
		writeErr(w, 404, "agent node not found in this task")
		return
	}
	c := s.squadCoordinatorFor(taskID)
	if c == nil {
		writeErr(w, 503, "agent graph unavailable")
		return
	}
	started := time.Now()
	stopped, stopErr := c.Stop("", req.NodeID, req.Cascade, req.Reason)
	rec := toolaudit.Record{
		StartedAt: started,
		Tool:      "operator_stop_agent",
		TaskID:    t.ID,
		Actor:     "operator",
		Target:    req.NodeID,
		Outcome:   "success",
		Detail:    fmt.Sprintf("cascade=%v stopped=%v reason=%s", req.Cascade, stopped, req.Reason),
		Duration:  time.Since(started),
	}
	if stopErr != nil {
		var refusal *agent.ErrRefusal
		rec.Outcome = "error"
		rec.ErrorCode = "refused"
		if errors.As(stopErr, &refusal) {
			rec.ErrorCode = refusal.Reason
		}
		rec.Detail = stopErr.Error()
	}
	if auditErr := toolaudit.NewDBWriter(t.Store).WriteAudit(r.Context(), rec); auditErr != nil {
		writeErr(w, 500, "agent stop audit failed")
		return
	}
	if stopErr != nil {
		writeErr(w, 409, stopErr.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"stopped": stopped, "count": len(stopped)})
}

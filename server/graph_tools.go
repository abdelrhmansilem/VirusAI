package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strconv"
	"strings"
	"sync"

	actool "github.com/Autumn-27/norma/tool"

	"github.com/abdelrhmansilem/virusai/agent"
	"github.com/abdelrhmansilem/virusai/db"
	"github.com/abdelrhmansilem/virusai/intercept"
	"github.com/abdelrhmansilem/virusai/server/toolaudit"
)

// Phase 018: the six agent-squad runtime tools. Every tool resolves the
// CALLING agent from the run context (task id -> node by child_task_id, root
// lazily ensured) — never from model arguments — and every mutation goes
// through the coordinator so mailboxes, waits and snapshots stay consistent.
// Family "squad" gates visibility through the 016 role manifest.

var (
	squadCoordinators sync.Map // int64 task id -> *agent.Coordinator
)

// squadRefusal turns a coordinator refusal into an audited refusal result
// (018 FR-004/FR-005): the tool audit row then carries outcome=refused and the
// reason code, so a refused escalation is a query, not a sentence in a log.
// Anything that is not a typed refusal stays an ordinary tool error.
func squadRefusal(err error) actool.Result {
	var ref *agent.ErrRefusal
	if errors.As(err, &ref) {
		return toolaudit.Refused(ref.Reason, ref.Details)
	}
	return actool.Errorf(err.Error())
}

// squadCoordinatorFor returns the per-task coordinator, creating it on first
// use. One instance per task keeps wait guards and interrupt channels alive
// across tool calls.
func (s *Server) squadCoordinatorFor(taskID int64) *agent.Coordinator {
	if taskID <= 0 {
		return nil
	}
	if c, ok := squadCoordinators.Load(taskID); ok {
		return c.(*agent.Coordinator)
	}
	c := agent.NewCoordinator(s.m.PG(), taskID)
	c.SetCancelContext(s.ctx)
	c.SetSpawnHook(func(parent db.AgentNode, child *db.AgentNode) (int64, error) {
		return s.spawnSquadChildTask(parent, child)
	})
	c.SetStopHook(func(nodeID string, graceful bool) error {
		return s.stopSquadChildTask(nodeID)
	})
	// 018 T024: budget park/resume. Park pauses the node's child task so no
	// further LLM call runs; resume clears the pause and returns the node to
	// waiting (the explicit resume the policy requires).
	c.SetParkResumeHooks(
		func(nodeID string) error { return s.stopSquadChildTask(nodeID) },
		func(nodeID string) error { return s.resumeSquadChildTask(nodeID) },
	)
	actual, _ := squadCoordinators.LoadOrStore(taskID, c)
	return actual.(*agent.Coordinator)
}

// squadNodeForTask resolves a task's own agent-graph node. A squad child is a
// node in its PARENT's graph (tasks.parent_ref); the root is the root vertex of
// its own graph. nil when the task has no graph yet.
// parentRefOf reports the task's parent task id. A child task spawned by the
// squad hook gets its parent edge written to the row after the task exists, so
// the live DTO can still be empty when the child's own run resolves its graph
// node — read the row in that case rather than mistaking the child for a root.
func (s *Server) parentRefOf(taskID int64) string {
	if taskID <= 0 {
		return ""
	}
	id := strconv.FormatInt(taskID, 10)
	if t, ok := s.m.Task(id); ok && t != nil && t.ParentRef != "" {
		return t.ParentRef
	}
	var ref string
	if err := s.m.PG().QueryRow(`SELECT parent_ref FROM tasks WHERE id=$1`, taskID).Scan(&ref); err != nil {
		return ""
	}
	return ref
}

func (s *Server) squadNodeForTask(taskID int64) (*db.AgentNode, *agent.Coordinator) {
	if taskID <= 0 || s.m == nil {
		return nil, nil
	}
	if ref := s.parentRefOf(taskID); ref != "" {
		if parentID, err := strconv.ParseInt(ref, 10, 64); err == nil && parentID > 0 {
			if c := s.squadCoordinatorFor(parentID); c != nil {
				if nodes, err := c.DB.ListByTask(parentID); err == nil {
					for _, n := range nodes {
						if n.ChildTaskID != nil && *n.ChildTaskID == taskID {
							return n, c
						}
					}
				}
			}
		}
		return nil, nil
	}
	c := s.squadCoordinatorFor(taskID)
	if c == nil {
		return nil, nil
	}
	nodes, err := c.DB.ListByTask(taskID)
	if err != nil {
		return nil, nil
	}
	for _, n := range nodes {
		if n.ParentID == nil && n.ChildTaskID == nil {
			return n, c
		}
	}
	return nil, nil
}

// squadTurn arms the running task's graph-node interrupt channel for one turn
// (018 T022) and returns the tool-boundary drain plus its release func.
func (s *Server) squadTurn(taskID int64) (func() (string, bool), func()) {
	node, c := s.squadNodeForTask(taskID)
	if node == nil || c == nil {
		return nil, nil
	}
	release := c.BeginTurn(node.ID)
	return func() (string, bool) { return c.TurnInterrupt(node.ID) }, release
}

// callerSquadNode resolves the calling agent's node for the current run. Child
// runs are found by child_task_id in their parent's graph; the root run lazily
// ensures its root vertex with the run's role header (016).
func (s *Server) callerSquadNode(ctx context.Context) (*db.AgentNode, *agent.Coordinator, error) {
	ri := agent.RunInfoFrom(ctx)
	if ri.TaskID <= 0 {
		return nil, nil, fmt.Errorf("agent graph tools require a task run")
	}
	if node, c := s.squadNodeForTask(ri.TaskID); node != nil {
		return node, c, nil
	}
	// A child task's node lives in its parent's graph; never lazily create a root
	// in the child's own graph (that would split the run in two).
	if t, ok := s.m.Task(strconv.FormatInt(ri.TaskID, 10)); ok && t.ParentRef != "" {
		return nil, nil, fmt.Errorf("agent node for task %d not found in its parent graph", ri.TaskID)
	}
	c := s.squadCoordinatorFor(ri.TaskID)
	if c == nil {
		return nil, nil, fmt.Errorf("no coordinator for task %d", ri.TaskID)
	}
	nodes, err := c.DB.ListByTask(ri.TaskID)
	if err != nil {
		return nil, nil, err
	}
	// Root run: ensure the root vertex once.
	for _, n := range nodes {
		if n.ParentID == nil {
			return n, c, nil
		}
	}
	role := ri.Role
	if role == "" {
		role = "manager"
	}
	roleRow, err := s.m.PG().GetRole(ctx, role)
	if err != nil || roleRow == nil {
		roleRow, _ = s.m.PG().GetRole(ctx, "manager")
	}
	if roleRow == nil {
		return nil, nil, fmt.Errorf("no role available for the root agent node")
	}
	snapshot, _ := json.Marshal(map[string]any{"role": roleRow.Name})
	root := &db.AgentNode{
		ID: agent.NewNodeID(), TaskID: ri.TaskID, Name: "root-" + strconv.FormatInt(ri.TaskID, 10),
		RoleKey: roleRow.Name, RoleSnapshot: snapshot, Status: agent.AgentStatusRunning,
	}
	if err := c.DB.InsertNode(root); err != nil {
		return nil, nil, err
	}
	return root, c, nil
}

// spawnSquadChildTask starts the child's real worker loop (018 T-021): a
// normal VirusAI subtask with the role pinned, the parent's scope subset bound,
// and the graph node's task string as its goal. The caller's gate state is
// inherited like spawn_task does; the child runs queued→launched like any task.
func (s *Server) spawnSquadChildTask(parent db.AgentNode, child *db.AgentNode) (int64, error) {
	var skills []string
	_ = json.Unmarshal(child.Skills, &skills)
	skillNote := ""
	if len(skills) > 0 {
		skillNote = "\nskills: " + strings.Join(skills, ", ")
	}
	goal := child.Task + skillNote
	role := child.RoleKey

	// Inherit the caller's target gate state (same policy as spawn_task).
	var gate *bool
	if parentTask := parent.ChildTaskID; parentTask != nil {
		if pt, ok := s.m.Task(strconv.FormatInt(*parentTask, 10)); ok && pt != nil && pt.targetGate.Load() {
			on := true
			gate = &on
		}
	}

	t, err := s.m.CreateTaskWithOptions(
		child.Name+" — "+child.Task, goal,
		db.TaskCreateOptions{Role: role, TimeoutSeconds: 0, TargetGate: gate})
	if err != nil {
		return 0, err
	}
	childID, _ := strconv.ParseInt(t.ID, 10, 64)
	// Bind the child TASK to the scope the spawn declared. agent_nodes.scope is
	// only an annotation: the gate that actually refuses a request is task_scope
	// (AssetStore.ScopeAllowsHost), so copying the parent's rows here — as this
	// used to do — handed the child its parent's whole scope and made the
	// declared subset decorative.
	parentTaskID := parent.TaskID
	if parent.ChildTaskID != nil {
		parentTaskID = *parent.ChildTaskID
	}
	if err := s.applySquadChildScope(parentTaskID, childID, child.Scope); err != nil {
		return 0, fmt.Errorf("apply squad child scope: %w", err)
	}
	_ = s.m.PG().SetParentRef(childID, strconv.FormatInt(parent.TaskID, 10))
	s.launchTask(t, child.Name+" "+child.Task, false)
	return childID, nil
}

// applySquadChildScope writes a squad child's declared scope onto its task. An
// omitted or empty scope inherits the parent's rows (the documented "omit to
// inherit"); a declared scope is validated against the parent task's rows with
// the same gate the delegate path uses (validateDelegateScope), then written as
// the child's own rows. Nothing is copied from the parent when a scope is
// declared, so a child cannot act outside what it asked for.
func (s *Server) applySquadChildScope(parentTaskID, childTaskID int64, scope json.RawMessage) error {
	// "No scope declared" arrives in several shapes: the node's scope is stored
	// as {} when the spawn omitted one, and an empty array is the other spelling.
	// All of them mean inherit, never "declare nothing and admit everything".
	switch strings.TrimSpace(string(scope)) {
	case "", "null", "{}", "[]":
		return copyParentScope(s.m.Assets(), parentTaskID, childTaskID)
	}
	entries, err := parseDelegateScope(scope)
	if err != nil {
		return err
	}
	as := s.m.Assets()
	if len(entries) == 0 {
		return copyParentScope(as, parentTaskID, childTaskID)
	}
	parentRows, err := as.ListTaskScope(parentTaskID)
	if err != nil {
		return fmt.Errorf("read parent scope: %w", err)
	}
	if err := validateDelegateScope(as, parentTaskID, parentRows, entries); err != nil {
		return err
	}
	for _, e := range entries {
		if _, err := as.AddAgentScope(childTaskID, e.Kind, e.Value,
			"squad spawn from task "+strconv.FormatInt(parentTaskID, 10), db.ScopeSourceDelegated); err != nil {
			return fmt.Errorf("write child scope %s/%s: %w", e.Kind, e.Value, err)
		}
	}
	return nil
}

// stopSquadChildTask pauses the child's running task (graceful stop, FR-012):
// the pause cause lets the current turn finish and save before the loops idle.
func (s *Server) stopSquadChildTask(nodeID string) error {
	node, err := s.m.PG().GetAgentNode(nodeID)
	if err != nil || node.ChildTaskID == nil {
		return nil // graph-only node or unknown: nothing to pause
	}
	if t, ok := s.m.Task(strconv.FormatInt(*node.ChildTaskID, 10)); ok {
		_, _ = s.applyTaskControlWithCause(t, "pause", agent.AbortPausedByOrchestrator)
	}
	return nil
}

// resumeSquadChildTask is the park hook's inverse (T024): resume the child task
// if the park paused it and clear the budget wrap-up latch so dispatch can go on.
func (s *Server) resumeSquadChildTask(nodeID string) error {
	node, err := s.m.PG().GetAgentNode(nodeID)
	if err != nil || node.ChildTaskID == nil {
		return nil
	}
	id := strconv.FormatInt(*node.ChildTaskID, 10)
	if t, ok := s.m.Task(id); ok && t != nil && t.lifecycleSnapshot().Paused {
		if _, err := s.applyTaskControlWithCause(t, "resume", nil); err != nil {
			return err
		}
	}
	s.engine.budgetResume(id)
	return nil
}

// pauseTaskForBudget is the policy=pause enforcement (T024): pause the task and
// park every active node of its graph as budget_paused before the next LLM call.
func (s *Server) pauseTaskForBudget(taskID, reason string) {
	t, ok := s.m.Task(taskID)
	if !ok || t == nil {
		return
	}
	if !t.lifecycleSnapshot().Paused {
		if _, err := s.applyTaskControlWithCause(t, "pause",
			agent.Causef("budget_paused", "Budget exhausted (policy=pause)", "%s", reason)); err != nil {
			log.Printf("[budget] task %s pause failed: %v", taskID, err)
		}
	}
	s.parkSquadNodes(taskID, reason)
}

// parkSquadNodes parks the task's active graph nodes and pauses their child
// tasks, so a parked run stops issuing work (FR-013).
func (s *Server) parkSquadNodes(taskID, reason string) {
	id, err := strconv.ParseInt(taskID, 10, 64)
	if err != nil || id <= 0 {
		return
	}
	c := s.squadCoordinatorFor(id)
	if c == nil {
		return
	}
	nodes, err := c.DB.ListByTask(id)
	if err != nil {
		return
	}
	for _, n := range nodes {
		if !agent.IsAgentStatusActive(n.Status) {
			continue
		}
		if _, err := c.SetStatus(n.ID, agent.AgentStatusBudgetPaused, reason); err != nil {
			continue
		}
		if n.ChildTaskID != nil && *n.ChildTaskID != id {
			if ct, ok := s.m.Task(strconv.FormatInt(*n.ChildTaskID, 10)); ok && ct != nil {
				_, _ = s.applyTaskControlWithCause(ct, "pause", agent.AbortPausedByOrchestrator)
			}
		}
	}
}

// resumeSquadNodeForTask is the operator resume path (T024): a budget_paused
// node returns to waiting and the budget wrap-up latch is cleared.
func (s *Server) resumeSquadNodeForTask(taskID string) {
	id, err := strconv.ParseInt(taskID, 10, 64)
	if err != nil || id <= 0 {
		return
	}
	node, c := s.squadNodeForTask(id)
	if node != nil && c != nil && node.Status == agent.AgentStatusBudgetPaused {
		_ = c.Resume(node.ID)
		return
	}
	s.engine.budgetResume(taskID)
}

// onSquadTerminal turns a squad child's terminal task end into a graph terminal
// state and a notice to its parent (018 T023/FR-011). A child that already
// posted its completion (node terminal) or was stopped by the coordinator is
// left alone, so the notice is sent at most once.
func (s *Server) onSquadTerminal(taskID int64, status, endReason string) {
	t, ok := s.m.Task(strconv.FormatInt(taskID, 10))
	if !ok || t == nil {
		return
	}
	ref := s.parentRefOf(taskID)
	if ref == "" {
		return
	}
	parentID, err := strconv.ParseInt(ref, 10, 64)
	if err != nil || parentID <= 0 {
		return
	}
	c := s.squadCoordinatorFor(parentID)
	if c == nil {
		return
	}
	nodes, err := c.DB.ListByTask(parentID)
	if err != nil {
		return
	}
	var node *db.AgentNode
	for _, n := range nodes {
		if n.ChildTaskID != nil && *n.ChildTaskID == taskID {
			node = n
			break
		}
	}
	if node == nil || agent.IsAgentStatusTerminal(node.Status) {
		return
	}
	next := agent.AgentStatusCompleted
	switch status {
	case "timeout", "failed":
		next = agent.AgentStatusFailed
	}
	reason := "task ended without a completion report: " + status
	if endReason != "" {
		reason += " (" + endReason + ")"
	}
	updated, err := c.SetStatus(node.ID, next, "")
	if err != nil {
		return // another writer already made it terminal: no duplicate notice
	}
	_ = c.TerminalNotice(updated, reason)
}

// squadTools builds the six runtime tools, each wrapped by the one auditor
// (018 FR-005: every tool call in this phase is audited like every family).
// All state lives behind the coordinator; the tools only parse arguments and
// format results.
func (s *Server) squadTools() []actool.CoreTool {
	audit := toolaudit.Deps{
		Actor:  "model",
		TaskID: taskIDFromContext,
		Writer: serverToolAuditWriter{server: s},
	}
	out := make([]actool.CoreTool, 0, 6)
	for _, t := range []actool.CoreTool{
		s.toolCreateAgent(),
		s.toolSendMessageToAgent(),
		s.toolWaitForAgents(),
		s.toolViewAgentGraph(),
		s.toolAgentFinish(),
		s.toolStopAgent(),
	} {
		out = append(out, toolaudit.Wrap(t, audit))
	}
	return out
}

func (s *Server) toolCreateAgent() actool.CoreTool {
	return wrTool("create_agent",
		"Spawn one focused subagent that runs in parallel: it gets exactly one job, a role, 1-3 skills and a scope that is a SUBSET of this agent's scope. Returns the structured child descriptor (id/name/skills/parent).",
		objSchema(map[string]any{
			"name":            strParam("short child name (e.g. 'recon-app')"),
			"task":            strParam("the child's single job, one sentence"),
			"role":            strParam("role key from the role registry (manager/recon/webapp/api/mobile/cloud/reporter/critic/validator/qa)"),
			"skills":          map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "1-3 preferred, at most 5 skill names"},
			"inherit_context": map[string]any{"type": "boolean", "description": "default true: the child gets this agent's input history as background (never tool permissions)"},
			"scope":           map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "optional SUBSET of this agent's scope (hosts or {kind,value} rows). Omit to inherit the full parent scope. Widening is refused."},
			"target":          strParam("optional: the target key this child hunts, as saved with save_threat_model. A hunter role needs a threat model for it before it can start (FR-005)."),
		}, "name", "task", "role"),
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			var a struct {
				Name           string   `json:"name"`
				Task           string   `json:"task"`
				Role           string   `json:"role"`
				Skills         []string `json:"skills"`
				InheritContext *bool    `json:"inherit_context"`
				Scope          json.RawMessage
				Target         string `json:"target"`
			}
			_ = json.Unmarshal(in, &a)
			caller, c, err := s.callerSquadNode(ctx)
			if err != nil {
				return actool.Errorf(err.Error()), nil
			}
			// FR-005: a hunter does not start before the run has a threat model
			// for its target. The refusal comes back as the tool result, so the
			// recorded tool call is the record of it.
			if err := agent.RequireThreatModelBeforeHunterSpawn(ctx, s.m.pg, c.TaskID, a.Role, a.Target); err != nil {
				return squadRefusal(err), nil
			}
			// 005B T014: a child's skills must fit its role. The 5-skill cap is
			// enforced inside Spawn; this is the half that did not exist.
			if err := CheckSkillRoles(s.skillDir, a.Role, a.Skills); err != nil {
				return squadRefusal(err), nil
			}
			child, err := c.Spawn(ctx, agent.SpawnInput{
				ParentID: caller.ID, Name: a.Name, Task: a.Task, Role: a.Role,
				Skills: a.Skills, InheritContext: a.InheritContext == nil || *a.InheritContext,
				Scope: a.Scope,
			})
			if err != nil {
				return squadRefusal(err), nil
			}
			out, _ := json.Marshal(child)
			return actool.Text(string(out)), nil
		})
}

func (s *Server) toolSendMessageToAgent() actool.CoreTool {
	return wrTool("send_message_to_agent",
		"Send one message to another agent in this run's graph: query (await reply), instruction (do X), information (FYI) or completion. Priority low/normal/high/urgent. A message to a running agent interrupts its turn; to a parked agent wakes it; to a finished agent in headless mode is refused.",
		objSchema(map[string]any{
			"target_agent_id": strParam("the 8-char agent id from create_agent or view_agent_graph"),
			"message":         strParam("message body"),
			"message_type":    strParam("query | instruction | information | completion"),
			"priority":        strParam("low | normal | high | urgent (default normal)"),
		}, "target_agent_id", "message", "message_type"),
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			var a struct {
				Target      string `json:"target_agent_id"`
				Message     string `json:"message"`
				MessageType string `json:"message_type"`
				Priority    string `json:"priority"`
			}
			_ = json.Unmarshal(in, &a)
			caller, c, err := s.callerSquadNode(ctx)
			if err != nil {
				return actool.Errorf(err.Error()), nil
			}
			if a.Priority == "" {
				a.Priority = "normal"
			}
			if a.MessageType == "" {
				a.MessageType = "information"
			}
			msg, code, err := c.Send(caller.ID, a.Target, a.MessageType, a.Priority, a.Message, s.headlessRun())
			if err != nil {
				var ref *agent.ErrRefusal
				if errors.As(err, &ref) {
					return toolaudit.Refused(ref.Reason, "delivery_status="+code+"; "+ref.Details), nil
				}
				return actool.Errorf(fmt.Sprintf("delivery_status=%s: %v", code, err)), nil
			}
			out, _ := json.Marshal(map[string]any{"delivery_status": code, "message_id": msg.ID})
			return actool.Text(string(out)), nil
		})
}

func (s *Server) toolWaitForAgents() actool.CoreTool {
	return wrTool("wait_for_agents",
		"Block ONCE until any agent messages you (or the timeout). Default 300 s, hard ceiling applies. Returns the delivered messages or a distinct timed_out / duplicate_wait result. Never poll: send your queries, then wait once.",
		objSchema(map[string]any{
			"reason":          strParam("why you are waiting (logged for the operator)"),
			"timeout_seconds": map[string]any{"type": "integer", "description": "default 300; hard-capped by the engine"},
		}),
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			var a struct {
				Reason         string `json:"reason"`
				TimeoutSeconds int    `json:"timeout_seconds"`
			}
			_ = json.Unmarshal(in, &a)
			caller, c, err := s.callerSquadNode(ctx)
			if err != nil {
				return actool.Errorf(err.Error()), nil
			}
			res, err := c.WaitForMessage(caller.ID, a.TimeoutSeconds)
			if err != nil {
				return actool.Errorf(err.Error()), nil
			}
			out, _ := json.Marshal(res)
			return actool.Text(string(out)), nil
		})
}

func (s *Server) toolViewAgentGraph() actool.CoreTool {
	return roTool("view_agent_graph",
		"See this run's agent tree: every agent with parent, role, status and its task, plus per-status counts and the open-items total. Use it before spawning to avoid duplicate coverage.",
		objSchema(map[string]any{}),
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			caller, c, err := s.callerSquadNode(ctx)
			if err != nil {
				return actool.Errorf(err.Error()), nil
			}
			view, err := c.Graph(caller.ID)
			if err != nil {
				return actool.Errorf(err.Error()), nil
			}
			var b strings.Builder
			for _, row := range view.Tree {
				indent := strings.Repeat("  ", row.Depth)
				marker := ""
				if row.Self {
					marker = " (you)"
				}
				// The id is part of the contract, not decoration: the other squad
				// tools take an 8-char agent id, and this description is where a
				// model is told to get it from (018 FR-009).
				fmt.Fprintf(&b, "%s- %s %s [%s/%s]%s — %s\n", indent, row.ID, row.Name, row.Role, row.Status, marker, row.Task)
			}
			fmt.Fprintf(&b, "\ntotal=%d active=%d", view.Total, view.Active)
			for _, st := range []string{"running", "waiting", "budget_paused", "completed", "stopped", "crashed", "failed"} {
				if n := view.Counts[st]; n > 0 {
					fmt.Fprintf(&b, " %s=%d", st, n)
				}
			}
			b.WriteByte('\n')
			return actool.Text(b.String()), nil
		})
}

func (s *Server) toolAgentFinish() actool.CoreTool {
	return wrTool("agent_finish",
		"Finish YOUR agent: posts the structured completion report to your parent and closes your node. Refused for the root agent (use finish_scan instead). findings is narrative only — file real findings with report_finding first.",
		objSchema(map[string]any{
			"result_summary":        strParam("what was actually done"),
			"findings":              map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "narrative findings list; file real ones with report_finding"},
			"open_items":            map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "what you could not resolve (becomes a coverage gap)"},
			"success":               map[string]any{"type": "boolean", "description": "did the task complete"},
			"final_recommendations": map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
		}, "result_summary", "success"),
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			var a struct {
				ResultSummary        string   `json:"result_summary"`
				Findings             []string `json:"findings"`
				OpenItems            []string `json:"open_items"`
				Success              bool     `json:"success"`
				ReportToParent       *bool    `json:"report_to_parent"`
				FinalRecommendations []string `json:"final_recommendations"`
			}
			_ = json.Unmarshal(in, &a)
			caller, c, err := s.callerSquadNode(ctx)
			if err != nil {
				return actool.Errorf(err.Error()), nil
			}
			if caller.ParentID == nil {
				return toolaudit.Refused("root_agent_finish", "the root agent finishes the run; use finish_scan"), nil
			}
			// Structured completion payload (FR-010) with the ids of findings this
			// node actually filed (found_by = this node's actor label).
			filed := s.filedFindingIDs(ctx, caller)
			payload := map[string]any{
				"type": "completion", "result_summary": a.ResultSummary,
				"findings": a.Findings, "findings_count": len(a.Findings),
				"open_items": a.OpenItems, "success": a.Success,
				"recommendations": a.FinalRecommendations, "filed_report_ids": filed,
				"node_id": caller.ID, "node_name": caller.Name,
			}
			raw, _ := json.Marshal(payload)
			if a.ReportToParent == nil || *a.ReportToParent {
				if _, _, err := c.Send(caller.ID, *caller.ParentID, "completion", "urgent",
					string(raw), s.headlessRun()); err != nil {
					return actool.Errorf(fmt.Sprintf("completion delivery refused: %v", err)), nil
				}
			}
			if _, err := c.SetStatus(caller.ID, agent.AgentStatusCompleted, ""); err != nil {
				return actool.Errorf(err.Error()), nil
			}
			out, _ := json.Marshal(map[string]any{"status": "completed", "filed_report_ids": filed})
			return actool.Text(string(out)), nil
		})
}

func (s *Server) toolStopAgent() actool.CoreTool {
	return wrTool("stop_agent",
		"Stop another agent (never yourself): graceful — its current turn finishes and saves. cascade=true stops all descendants leaves-first. Stopped agents get a terminal notice so nobody waits forever.",
		objSchema(map[string]any{
			"target_agent_id": strParam("agent id to stop"),
			"cascade":         map[string]any{"type": "boolean", "description": "stop descendants too (default false)"},
			"reason":          strParam("why (surfaced to the operator)"),
		}, "target_agent_id"),
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			var a struct {
				Target  string `json:"target_agent_id"`
				Cascade bool   `json:"cascade"`
				Reason  string `json:"reason"`
			}
			_ = json.Unmarshal(in, &a)
			caller, c, err := s.callerSquadNode(ctx)
			if err != nil {
				return actool.Errorf(err.Error()), nil
			}
			stopped, err := c.Stop(caller.ID, a.Target, a.Cascade, a.Reason)
			if err != nil {
				return squadRefusal(err), nil
			}
			out, _ := json.Marshal(map[string]any{"stopped": stopped, "count": len(stopped)})
			return actool.Text(string(out)), nil
		})
}

// filedFindingIDs lists the findings the CALLING node's run filed (018 FR-010),
// matched by the run-context actor label the review chain records as found_by.
func (s *Server) filedFindingIDs(ctx context.Context, caller *db.AgentNode) []int64 {
	_, actor := intercept.TaskActorFromContext(ctx)
	if actor == "" {
		actor = caller.Name
	}
	rows, err := s.m.PG().FindingIDsByWorker(actor, caller.TaskID)
	if err != nil {
		return []int64{}
	}
	return rows
}

// headlessRun reports whether the current run is headless (no interactive
// operator attached): true when the server was constructed in headless mode
// (cmd/virusai --headless). Interactive desktop/API runs default to false, so
// completion messages to terminal agents stay readable in the mailbox.
func (s *Server) headlessRun() bool {
	return s.headless
}

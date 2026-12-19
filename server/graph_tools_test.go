package server

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	actool "github.com/Autumn-27/norma/tool"

	"github.com/abdelrhmansilem/virusai/agent"
	"github.com/abdelrhmansilem/virusai/db"
)

// 018 T-020: tool-level proofs. The root cannot call agent_finish (US3.2),
// squad tool calls carry an audit row via the shared meter (FR-005), and the
// spawn hook creates a real child task with the role pinned and parent_ref set.

func squadTestHarness(t *testing.T) (*Server, *agent.Coordinator, *db.AgentNode, int64) {
	t.Helper()
	skipWithoutDSN(t)
	s, m, _ := p4aHarness(t)
	task, err := m.CreateTask("018 tools test", "goal", nil, 0, 300)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = m.DeleteTask(task.ID, DeleteTaskOptions{}) })
	taskID64, _ := strconv.ParseInt(task.ID, 10, 64)
	c := s.squadCoordinatorFor(taskID64)
	// (spawn hook + cancel ctx wired by squadCoordinatorFor)
	root := &db.AgentNode{
		ID: agent.NewNodeID(), TaskID: taskID64, Name: "root",
		RoleKey: "manager", Status: agent.AgentStatusRunning, Task: "root job",
	}
	root.RoleSnapshot, _ = json.Marshal(map[string]any{"role": "manager"})
	if err := m.PG().InsertNode(root); err != nil {
		t.Fatal(err)
	}
	return s, c, root, taskID64
}

// TestRootCannotAgentFinish pins US3 acceptance 2.
func TestRootCannotAgentFinish(t *testing.T) {
	s, _, _, taskID := squadTestHarness(t)
	tool := s.toolAgentFinish()
	ctx := agent.WithRunInfo(context.Background(), agent.RunInfo{TaskID: taskID})
	res, err := tool.Call(ctx, json.RawMessage(`{"result_summary":"done","success":true}`), nil)
	out := res.Flatten()
	if err != nil {
		out = err.Error()
	}
	if !res.IsError && err == nil {
		t.Fatalf("root agent_finish accepted: %s", out)
	}
	if !strings.Contains(out, "finish_scan") {
		t.Fatalf("refusal text missing finish_scan hint: %s", out)
	}
}

// TestToolCallsAreAudited pins FR-005 for the squad family: one audited
// activity row per call, through the production squadTools() wrapper.
func TestToolCallsAreAudited(t *testing.T) {
	s, _, _, taskID := squadTestHarness(t)
	var graph actool.CoreTool
	for _, t2 := range s.squadTools() {
		if t2.Name() == "view_agent_graph" {
			graph = t2
		}
	}
	if graph == nil {
		t.Fatal("view_agent_graph not in squadTools")
	}
	ctx := agent.WithRunInfo(context.Background(), agent.RunInfo{TaskID: taskID})
	res, err := graph.Call(ctx, json.RawMessage(`{}`), nil)
	if err != nil || res.IsError {
		t.Fatalf("view_agent_graph: %s %v", res.Flatten(), err)
	}
	var expID int64
	if err := s.m.PG().QueryRow(`SELECT exploration_id FROM tasks WHERE id=$1`, taskID).Scan(&expID); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := s.m.PG().QueryRow(`SELECT COUNT(*) FROM activity WHERE exploration_id=$1 AND tool='view_agent_graph'`, expID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("audit rows for view_agent_graph=%d want 1", n)
	}
}

// TestSquadSpawnChildTask pins the spawn hook contract: a real child task with
// the role pinned and parent_ref back to the parent task.
func TestSquadSpawnChildTask(t *testing.T) {
	s, c, root, _ := squadTestHarness(t)
	child, err := c.Spawn(context.Background(), agent.SpawnInput{
		ParentID: root.ID, Name: "spawned-child", Task: "do the scoped job",
		Role: "recon", Skills: []string{"s"},
	})
	if err != nil {
		t.Fatal(err)
	}
	node, err := s.m.PG().GetAgentNode(child.ID)
	if err != nil {
		t.Fatal(err)
	}
	if node.ChildTaskID == nil || *node.ChildTaskID == 0 {
		t.Fatalf("no child task linked: %+v", node)
	}
	t.Cleanup(func() { _, _ = s.m.DeleteTask(strconv.FormatInt(*node.ChildTaskID, 10), DeleteTaskOptions{}) })
	var parentRef string
	if err := s.m.PG().QueryRow(`SELECT parent_ref FROM tasks WHERE id=$1`, *node.ChildTaskID).Scan(&parentRef); err != nil {
		t.Fatal(err)
	}
	if parentRef == "" {
		t.Fatalf("child task %d has no parent_ref", *node.ChildTaskID)
	}
	var role string
	if err := s.m.PG().QueryRow(`SELECT role FROM tasks WHERE id=$1`, *node.ChildTaskID).Scan(&role); err != nil {
		t.Fatal(err)
	}
	if role != "recon" {
		t.Fatalf("child task role=%q want recon", role)
	}
}

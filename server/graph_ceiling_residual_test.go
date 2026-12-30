package server

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	actool "github.com/Autumn-27/norma/tool"

	"github.com/abdelrhmansilem/virusai/agent"
)

// The critic's residual on #100: the ceiling is read from task_scope, the same
// table add_task_scope writes, so an agent that can add a row can widen the
// ceiling that constrains it. #92 put the ceiling check on the tool path; this is
// the attack driven through that path — the tool the agent actually calls.
func TestAttackNewCeilingIsAgentMutable(t *testing.T) {
	skipWithoutDSN(t)
	m, err := NewManager(t.TempDir(), "")
	if err != nil {
		t.Fatalf("manager: %v", err)
	}
	t.Cleanup(func() { m.Close() })
	ctx, cancel := context.WithCancel(context.Background())
	s := New(ctx, m, t.TempDir(), t.TempDir(), t.TempDir())
	t.Cleanup(func() { stopTestServer(t, s, cancel) })

	task, err := m.CreateTask("ceiling residual", "goal", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	taskID, _ := strconv.ParseInt(task.ID, 10, 64)
	t.Cleanup(func() { _, _ = m.DeleteTask(task.ID, DeleteTaskOptions{}) })
	as := m.Assets()
	if _, err := as.AddAgentScope(taskID, "root_domain", "example.com", "operator declared", "manual"); err != nil {
		t.Fatal(err)
	}

	ts := agent.NewToolSet(task.Store, "planner")
	ts.SetTaskID(taskID)
	ts.SetAssetStore(as, as.Companies())
	var scopeTool actool.CoreTool
	for _, tool := range ts.PlannerTools() {
		if tool.Name() == "add_task_scope" {
			scopeTool = tool
		}
	}
	if scopeTool == nil {
		t.Fatal("add_task_scope not on the planner surface")
	}

	res, err := scopeTool.Call(context.Background(),
		json.RawMessage(`{"kind":"root_domain","value":"other.net","reason":"widening attack"}`), nil)
	if err != nil {
		t.Fatalf("call error: %v", err)
	}
	out := res.Flatten()
	// The tool reports per-entry failures in its JSON body rather than as an error
	// result, so the refusal is what the body says plus what the table holds.
	if !strings.Contains(out, "widening refused") && !res.IsError {
		t.Fatalf("widening was accepted: %s", out)
	}
	rows, err := as.ListTaskScope(taskID)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		if r.Domain == "other.net" {
			t.Fatalf("ATTACK SUCCEEDED: the agent widened task_scope, so the ceiling it is checked against grew: %+v", rows)
		}
	}
	if err := as.CheckAgentScopeWithinCeiling(taskID, "root_domain", "other.net"); err == nil {
		t.Fatal("ATTACK SUCCEEDED: other.net is now inside the ceiling")
	}
}

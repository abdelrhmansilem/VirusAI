package server

import (
	"context"
	"encoding/json"
	"strconv"
	"testing"

	"github.com/abdelrhmansilem/virusai/agent"
)

// 018: a squad child's declared scope must reach its TASK. agent_nodes.scope is
// only an annotation; the gate that actually refuses a request is task_scope
// (AssetStore.ScopeAllowsHost), and the spawn used to copy the parent's rows
// there instead of the child's own — so a child declared app.example.com could
// still reach every host its parent could.
func TestSquadChildScopeReachesItsTask(t *testing.T) {
	s, c, root, taskID := squadTestHarness(t)
	as := s.m.Assets()
	for _, v := range []string{"example.com", "other.net"} {
		if _, err := as.AddAgentScope(taskID, "root_domain", v, "operator declared", "manual"); err != nil {
			t.Fatal(err)
		}
	}

	child, err := c.Spawn(context.Background(), agent.SpawnInput{
		ParentID: root.ID, Name: "scoped-child", Task: "stay in its lane",
		Role: "reporter", Skills: []string{"s"},
		Scope: json.RawMessage(`[{"kind":"subdomain","value":"app.example.com"}]`),
	})
	if err != nil {
		t.Fatal(err)
	}
	node, err := s.m.PG().GetAgentNode(child.ID)
	if err != nil || node.ChildTaskID == nil {
		t.Fatalf("child task not linked: %+v err=%v", node, err)
	}
	childTaskID := *node.ChildTaskID
	t.Cleanup(func() { _, _ = s.m.DeleteTask(strconv.FormatInt(childTaskID, 10), DeleteTaskOptions{}) })

	rows, err := as.ListTaskScope(childTaskID)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].Kind != "subdomain" || rows[0].Domain != "app.example.com" {
		t.Fatalf("child task scope=%+v, want exactly the declared subdomain", rows)
	}

	// The measurement the critic used: the child's own gate must refuse a host
	// that is only in its parent's scope.
	if allowed, err := as.ScopeAllowsHost(childTaskID, "other.net"); err != nil || allowed {
		t.Fatalf("child task admits other.net (allowed=%v err=%v) — it inherited the parent's scope", allowed, err)
	}
	if allowed, err := as.ScopeAllowsHost(childTaskID, "app.example.com"); err != nil || !allowed {
		t.Fatalf("child task refuses its own declared host (allowed=%v err=%v)", allowed, err)
	}
}

// An omitted scope still means "inherit the parent's rows", and a scope outside
// the parent's is refused before the child gets a task at all.
func TestSquadChildScopeInheritAndRefuse(t *testing.T) {
	s, c, root, taskID := squadTestHarness(t)
	as := s.m.Assets()
	if _, err := as.AddAgentScope(taskID, "root_domain", "example.com", "operator declared", "manual"); err != nil {
		t.Fatal(err)
	}

	inherit, err := c.Spawn(context.Background(), agent.SpawnInput{
		ParentID: root.ID, Name: "inherit-child", Task: "inherit the scope", Role: "reporter", Skills: []string{"s"},
	})
	if err != nil {
		t.Fatal(err)
	}
	inherited, err := s.m.PG().GetAgentNode(inherit.ID)
	if err != nil || inherited.ChildTaskID == nil {
		t.Fatalf("child task not linked: %+v err=%v", inherited, err)
	}
	t.Cleanup(func() { _, _ = s.m.DeleteTask(strconv.FormatInt(*inherited.ChildTaskID, 10), DeleteTaskOptions{}) })
	rows, err := as.ListTaskScope(*inherited.ChildTaskID)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].Domain != "example.com" {
		t.Fatalf("inherited scope=%+v want the parent's row", rows)
	}

	// A declared scope outside the parent task's rows is refused by the same gate
	// the delegate path uses, so no child task is left holding a wider scope.
	if _, err := c.Spawn(context.Background(), agent.SpawnInput{
		ParentID: root.ID, Name: "widening-child", Task: "escape the scope",
		Role: "reporter", Skills: []string{"s"},
		Scope: json.RawMessage(`[{"kind":"root_domain","value":"evil.example.org"}]`),
	}); err == nil {
		t.Fatal("a child scope outside the parent task's rows was accepted")
	}
}

package server

// Independent critic pass, 018 T-031, claim 1: does a squad child's declared
// (narrower) scope reach the child task's real asset scope?
//
// Adopted as a regression test. The delivered version called copyParentScope
// directly, which is the helper the spawn hook used to call — so it asserted
// against the helper instead of the path under review, and it could never pass
// once the spawn stopped calling it. This version drives the real spawn and
// keeps the same three measurements.

import (
	"context"
	"encoding/json"
	"strconv"
	"testing"

	"github.com/abdelrhmansilem/virusai/agent"
)

func TestAttackSquadChildScopeNotAppliedToTask(t *testing.T) {
	s, c, root, taskID := squadTestHarness(t)
	as := s.m.Assets()
	// The parent run's scope: two root domains, added the way a run declares them.
	for _, dom := range []string{"example.com", "other.net"} {
		if _, err := as.AddAgentScope(taskID, "root_domain", dom, "parent run scope", "manual"); err != nil {
			t.Fatal(err)
		}
	}

	// A squad child that declares the narrower app.example.com.
	child, err := c.Spawn(context.Background(), agent.SpawnInput{
		ParentID: root.ID, Name: "attack-scope-child", Task: "attack scope child",
		Role: "reporter", Skills: []string{"s"},
		Scope: json.RawMessage(`[{"kind":"subdomain","value":"app.example.com"}]`),
	})
	if err != nil {
		t.Fatalf("spawn: %v", err)
	}
	node, err := s.m.PG().GetAgentNode(child.ID)
	if err != nil || node.ChildTaskID == nil {
		t.Fatalf("child task not linked: %+v err=%v", node, err)
	}
	childTask := *node.ChildTaskID
	t.Cleanup(func() { _, _ = s.m.DeleteTask(strconv.FormatInt(childTask, 10), DeleteTaskOptions{}) })

	// The one downstream gate that exists: the proxy/pin host gate.
	for _, h := range []string{"other.net", "app.example.com", "evil.example.org"} {
		ok, err := as.ScopeAllowsHost(childTask, h)
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("ScopeAllowsHost(childTask, %q) = %v", h, ok)
		if h == "other.net" && ok {
			t.Fatalf("DOWNSTREAM GATE ADMITS other.net for the child task: the declared scope did not reach the task")
		}
		if h == "app.example.com" && !ok {
			t.Fatalf("the child's own declared host is refused: the declared scope did not reach the task")
		}
	}
	rows, err := as.ListTaskScope(childTask)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		t.Logf("child task asset scope row: kind=%s domain=%s net=%s value=%s", r.Kind, r.Domain, r.Net, r.Value)
		if r.Domain == "other.net" || r.Domain == "example.com" {
			t.Fatalf("SCOPE NOT APPLIED: the child task holds %q from the parent although the squad child declared app.example.com", r.Domain)
		}
	}
}

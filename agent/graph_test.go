package agent

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/abdelrhmansilem/virusai/db"
)

// Phase 018 unit tests for the agent-graph coordinator. All run against the
// configured test database (skip without DSN). Roles must be seeded (Open does
// it); the tests create one task per test through db.CreateTask like the
// existing agent suites do.

func graphCoordinator(t *testing.T) (*Coordinator, string) {
	t.Helper()
	d := testDB(t)
	task, err := d.CreateTask("018 graph test task", "goal", nil, 0, 300)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = d.Exec(`DELETE FROM tasks WHERE id=$1`, task.ID) })
	c := NewCoordinator(d, task.ID)
	c.SetCancelContext(context.Background())

	// Root node: the caller's own vertex (no parent).
	root := &db.AgentNode{
		ID: newAgentID(), TaskID: task.ID, Name: "root", RoleKey: "manager",
		Status: AgentStatusRunning, Task: "root job",
	}
	root.RoleSnapshot, _ = roleSnapshotFor("manager")
	if err := d.InsertNode(root); err != nil {
		t.Fatal(err)
	}
	// A real run declares its scope on the task; the root's effective scope is
	// that declaration, so the fixture declares example.com (018 FR-004).
	if _, err := d.Assets().AddAgentScope(task.ID, "root_domain", "example.com", "test fixture", "manual"); err != nil {
		t.Fatal(err)
	}
	return c, root.ID
}

func graphSpawn(t *testing.T, c *Coordinator, parentID, task, role string, skills []string) (*ChildDescriptor, error) {
	t.Helper()
	scope, _ := json.Marshal([]map[string]string{{"kind": "root_domain", "value": "example.com"}})
	return c.Spawn(context.Background(), SpawnInput{
		ParentID: parentID, Name: "child-" + task, Task: task, Role: role,
		Skills: skills, Scope: scope,
	})
}

// TestSpawnHappyPath pins US1 acceptance 1: 8-char id, parent, running,
// structured descriptor fields.
func TestSpawnHappyPath(t *testing.T) {
	c, rootID := graphCoordinator(t)
	child, err := graphSpawn(t, c, rootID, "recon job A", "recon", []string{"skill-one", "skill-two"})
	if err != nil {
		t.Fatal(err)
	}
	if len(child.ID) != 8 || child.ParentID != rootID || child.Status != AgentStatusRunning {
		t.Fatalf("child %+v", child)
	}
	if child.Depth != 1 || child.Role != "recon" || len(child.Skills) != 2 {
		t.Fatalf("child %+v", child)
	}
}

// TestSpawnSubsetScope pins US1 acceptance 3: widening is refused.
func TestSpawnSubsetScope(t *testing.T) {
	c, rootID := graphCoordinator(t)
	// Give the root an explicit scope so widening is actually possible.
	rootScope, _ := json.Marshal([]map[string]string{{"kind": "root_domain", "value": "example.com"}})
	if _, err := c.DB.Exec(`UPDATE agent_nodes SET scope=$2 WHERE id=$1`, rootID, string(rootScope)); err != nil {
		t.Fatal(err)
	}
	wide, _ := json.Marshal([]map[string]string{
		{"kind": "root_domain", "value": "example.com"},
		{"kind": "root_domain", "value": "other.net"},
	})
	_, err := c.Spawn(context.Background(), SpawnInput{
		ParentID: rootID, Name: "wider", Task: "wider job", Role: "recon", Scope: wide,
	})
	ref, ok := err.(*ErrRefusal)
	if !ok || ref.Reason != "scope_widening" {
		t.Fatalf("err=%v want scope_widening", err)
	}
	// Subset passes.
	narrow, _ := json.Marshal([]map[string]string{{"kind": "subdomain", "value": "app.example.com"}})
	child, err := c.Spawn(context.Background(), SpawnInput{
		ParentID: rootID, Name: "narrow", Task: "narrow job", Role: "recon",
		Skills: []string{"s"}, Scope: narrow,
	})
	if err != nil {
		t.Fatalf("subset refused: %v", err)
	}
	if child.ID == "" {
		t.Fatal("no child")
	}
}

// TestSpawnDepthLimit pins US1 acceptance 5.
func TestSpawnDepthLimit(t *testing.T) {
	c, rootID := graphCoordinator(t)
	// Build a chain root→1→2 then try depth 3.
	l1, err := graphSpawn(t, c, rootID, "depth1", "recon", []string{"s"})
	if err != nil {
		t.Fatal(err)
	}
	l2, err := graphSpawn(t, c, l1.ID, "depth2", "recon", []string{"s"})
	if err != nil {
		t.Fatal(err)
	}
	l3, err := graphSpawn(t, c, l2.ID, "depth3", "recon", []string{"s"})
	if err != nil {
		t.Fatalf("depth 3 should be allowed: %v", err)
	}
	_, err = graphSpawn(t, c, l3.ID, "depth4", "recon", []string{"s"})
	ref, ok := err.(*ErrRefusal)
	if !ok || ref.Reason != "max_depth" {
		t.Fatalf("err=%v want max_depth", err)
	}
}

// TestDuplicateTask pins US1 acceptance 2.
func TestDuplicateTask(t *testing.T) {
	c, rootID := graphCoordinator(t)
	if _, err := graphSpawn(t, c, rootID, "same job", "recon", []string{"s"}); err != nil {
		t.Fatal(err)
	}
	_, err := graphSpawn(t, c, rootID, "same job", "recon", []string{"s"})
	ref, ok := err.(*ErrRefusal)
	if !ok || ref.Reason != "duplicate_task" {
		t.Fatalf("err=%v want duplicate_task", err)
	}
}

// TestSkillCap pins US1 acceptance 4.
func TestSkillCap(t *testing.T) {
	c, rootID := graphCoordinator(t)
	skills := []string{"a", "b", "c", "d", "e", "f"}
	_, err := graphSpawn(t, c, rootID, "capped job", "recon", skills)
	ref, ok := err.(*ErrRefusal)
	if !ok || ref.Reason != "skill_cap" {
		t.Fatalf("err=%v want skill_cap", err)
	}
}

// TestSingleWait pins US2 acceptance 2: the second wait in one turn returns
// duplicate_wait immediately.
func TestSingleWait(t *testing.T) {
	c, rootID := graphCoordinator(t)
	child, err := graphSpawn(t, c, rootID, "wait job", "recon", []string{"s"})
	if err != nil {
		t.Fatal(err)
	}
	// The child waits first (no messages): should time out quickly with a
	// 1-second timeout and park in waiting.
	res, err := c.WaitForMessage(child.ID, 1)
	if err != nil || res.Status != "timed_out" {
		t.Fatalf("first wait: %+v err=%v", res, err)
	}
	// Second wait in the same turn: duplicate_wait, immediate.
	res, err = c.WaitForMessage(child.ID, 1)
	if err != nil || res.Status != "duplicate_wait" {
		t.Fatalf("second wait: %+v err=%v", res, err)
	}
}

// TestWaitDelivered pins US2 acceptance 1+4: a delivered message wakes the
// waiter before the timeout; a timed-out waiter lands in waiting.
func TestWaitDelivered(t *testing.T) {
	c, rootID := graphCoordinator(t)
	child, err := graphSpawn(t, c, rootID, "delivery job", "recon", []string{"s"})
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		_, _, _ = c.Send(rootID, child.ID, "instruction", "normal", "go look at /admin", false)
	}()
	res, err := c.WaitForMessage(child.ID, 5)
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != "delivered" || len(res.Messages) != 1 || res.Messages[0].Body != "go look at /admin" {
		t.Fatalf("wait result %+v", res)
	}
	// After delivery the node is back to running (wait restored it).
	n, _ := c.DB.GetAgentNode(child.ID)
	if n.Status != AgentStatusRunning {
		t.Fatalf("status after delivery=%s want running", n.Status)
	}
}

// TestSendRefusals pins self-send and terminal-target delivery (US2.3).
func TestSendRefusals(t *testing.T) {
	c, rootID := graphCoordinator(t)
	child, err := graphSpawn(t, c, rootID, "send job", "recon", []string{"s"})
	if err != nil {
		t.Fatal(err)
	}
	// Self send.
	_, _, err = c.Send(child.ID, child.ID, "information", "normal", "hi me", false)
	ref, ok := err.(*ErrRefusal)
	if !ok || ref.Reason != "send_to_self" {
		t.Fatalf("self send err=%v want send_to_self", err)
	}
	// Terminal target in headless mode: not_delivered, no mailbox row.
	if _, err := c.SetStatus(child.ID, AgentStatusCompleted, ""); err != nil {
		t.Fatal(err)
	}
	_, code, err := c.Send(rootID, child.ID, "information", "normal", "late msg", true)
	if code != "not_delivered" {
		t.Fatalf("terminal send code=%s err=%v want not_delivered", code, err)
	}
	pending, _ := c.DB.PendingFor(child.ID)
	if len(pending) != 0 {
		t.Fatalf("terminal target got %d messages, want 0", len(pending))
	}
}

// TestCascadeStop pins US4 acceptance 2: descendants stop leaves-first.
func TestCascadeStop(t *testing.T) {
	c, rootID := graphCoordinator(t)
	mid, err := graphSpawn(t, c, rootID, "mid job", "recon", []string{"s"})
	if err != nil {
		t.Fatal(err)
	}
	leaf, err := graphSpawn(t, c, mid.ID, "leaf job", "recon", []string{"s"})
	if err != nil {
		t.Fatal(err)
	}
	stopped, err := c.Stop(rootID, mid.ID, true, "off track")
	if err != nil {
		t.Fatal(err)
	}
	if len(stopped) != 2 || stopped[len(stopped)-1] != mid.ID {
		t.Fatalf("stopped=%v want leaf first then mid", stopped)
	}
	ln, _ := c.DB.GetAgentNode(leaf.ID)
	mn, _ := c.DB.GetAgentNode(mid.ID)
	if ln.Status != AgentStatusStopped || mn.Status != AgentStatusStopped {
		t.Fatalf("leaf=%s mid=%s want stopped/stopped", ln.Status, mn.Status)
	}
	// Root never calls stop on itself (US3.2's tool-level refusal is separate).
	_, err = c.Stop(rootID, rootID, false, "self")
	ref, ok := err.(*ErrRefusal)
	if !ok || ref.Reason != "stop_self" {
		t.Fatalf("self stop err=%v want stop_self", err)
	}
}

// TestSnapshotRestore pins FR-015: statuses and pending mailboxes survive.
func TestSnapshotRestore(t *testing.T) {
	c, rootID := graphCoordinator(t)
	parked, err := graphSpawn(t, c, rootID, "parked job", "recon", []string{"s"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.SetStatus(parked.ID, AgentStatusBudgetPaused, ""); err != nil {
		t.Fatal(err)
	}
	// An explicit delivery to a parked agent is a resume (T-024), so the send
	// comes first and the agent is parked again afterwards: the snapshot has to
	// describe an agent that is parked *and* has mail waiting, which is the case
	// the restore exists for.
	if _, _, err := c.Send(rootID, parked.ID, "query", "high", "status?", false); err != nil {
		t.Fatal(err)
	}
	awake, err := c.DB.GetAgentNode(parked.ID)
	if err != nil {
		t.Fatal(err)
	}
	if awake.Status == AgentStatusBudgetPaused {
		t.Fatal("a delivery did not resume the parked agent")
	}
	if _, err := c.SetStatus(parked.ID, AgentStatusBudgetPaused, ""); err != nil {
		t.Fatal(err)
	}
	if err := c.saveSnapshot(); err != nil {
		t.Fatal(err)
	}
	raw, err := c.DB.LoadSnapshot(c.TaskID)
	if err != nil || raw == nil {
		t.Fatalf("snapshot missing: %v", err)
	}
	restored, err := RestoreGraph(c.DB, c.TaskID)
	if err != nil {
		t.Fatal(err)
	}
	if restored == 0 {
		t.Fatal("no parked agents restored")
	}
	n, _ := c.DB.GetAgentNode(parked.ID)
	// Restored parked agents resume into waiting (resumable, mailbox intact).
	if n.Status != AgentStatusWaiting {
		t.Fatalf("parked status after restore=%s want waiting", n.Status)
	}
	pending, _ := c.DB.PendingFor(parked.ID)
	if len(pending) != 1 {
		t.Fatalf("pending after restore=%d want 1", len(pending))
	}
}

// TestGraphView pins US4 acceptance 1: tree + counts.
func TestGraphView(t *testing.T) {
	c, rootID := graphCoordinator(t)
	if _, err := graphSpawn(t, c, rootID, "view job", "recon", []string{"s"}); err != nil {
		t.Fatal(err)
	}
	view, err := c.Graph(rootID)
	if err != nil {
		t.Fatal(err)
	}
	if view.Total != 2 || view.Active != 2 || view.Counts[AgentStatusRunning] != 2 {
		t.Fatalf("view %+v", view)
	}
	if len(view.Tree) != 2 || view.Tree[0].ID != rootID || !view.Tree[0].Self {
		t.Fatalf("tree %+v", view.Tree)
	}
	if len(view.Tree[0].Children) != 1 {
		t.Fatalf("children %+v", view.Tree[0].Children)
	}
}

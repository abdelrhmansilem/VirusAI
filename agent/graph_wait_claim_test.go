package agent

// 018 T-031 follow-up: the blocking-wait claim is bound to the task, a claim a
// dead turn left behind does not refuse the next turn's wait, and a refused
// wait says why it was refused.

import (
	"testing"

	"github.com/abdelrhmansilem/virusai/db"
)

// TestWaitRefusedForAnotherTasksNode: a coordinator for task A asked for a node
// that belongs to task B. It must be refused by name, and task B's node must be
// left untouched.
func TestWaitRefusedForAnotherTasksNode(t *testing.T) {
	c, _ := graphCoordinator(t)
	d := c.DB

	other, err := d.CreateTask("wait claim: another task", "goal", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = d.Exec(`DELETE FROM tasks WHERE id=$1`, other.ID) })

	node := &db.AgentNode{ID: newAgentID(), TaskID: other.ID, Name: "other-root", RoleKey: "manager", Status: AgentStatusRunning, Task: "other work"}
	node.RoleSnapshot, _ = roleSnapshotFor("manager")
	if err := d.InsertNode(node); err != nil {
		t.Fatal(err)
	}

	res, err := c.WaitForMessage(node.ID, 1)
	if err == nil {
		t.Fatalf("wait on another task's node succeeded: %+v", res)
	}
	if res == nil || res.Status != "refused" {
		t.Fatalf("status = %+v, want refused", res)
	}
	if res.Reason == "" {
		t.Fatal("refusal carries no reason")
	}
	t.Logf("refused: %s", res.Reason)

	var claimed bool
	if err := d.QueryRow(`SELECT wait_claimed_at IS NOT NULL FROM agent_nodes WHERE id=$1`, node.ID).Scan(&claimed); err != nil {
		t.Fatal(err)
	}
	if claimed {
		t.Fatal("a refused wait took the claim on the other task's node")
	}
}

// TestStaleWaitClaimDoesNotBlockTheNextTurn: a turn that died holding the claim
// used to refuse the node's next wait for the whole TTL (two hours) with a bare
// duplicate_wait. The turn boundary clears it.
func TestStaleWaitClaimDoesNotBlockTheNextTurn(t *testing.T) {
	c, rootID := graphCoordinator(t)

	if _, err := c.DB.Exec(`UPDATE agent_nodes SET wait_claimed_at = now() - interval '90 minutes' WHERE id=$1`, rootID); err != nil {
		t.Fatal(err)
	}

	release := c.BeginTurn(rootID)
	defer release()

	res, err := c.WaitForMessage(rootID, 1)
	if err != nil {
		t.Fatal(err)
	}
	if res.Status == "duplicate_wait" {
		t.Fatalf("a claim left by a dead turn refused the next turn's wait: %+v", res)
	}
	if res.Status != "timed_out" && res.Status != "delivered" {
		t.Fatalf("status = %q, want a real wait outcome", res.Status)
	}
}

// TestDuplicateWaitSaysWhy: the second wait in one turn is still refused, but it
// now reports how old the claim is, so the agent can tell its own turn's guard
// from a claim left behind.
func TestDuplicateWaitSaysWhy(t *testing.T) {
	c, rootID := graphCoordinator(t)

	release := c.BeginTurn(rootID)
	defer release()

	if _, err := c.WaitForMessage(rootID, 1); err != nil {
		t.Fatal(err)
	}
	res, err := c.WaitForMessage(rootID, 1)
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != "duplicate_wait" {
		t.Fatalf("second wait in one turn = %q, want duplicate_wait", res.Status)
	}
	if res.Reason == "" {
		t.Fatal("duplicate_wait carries no reason")
	}
	if res.ClaimAgeSeconds <= 0 {
		t.Fatalf("duplicate_wait reports claim age %d, want the claim's age", res.ClaimAgeSeconds)
	}
	t.Logf("duplicate_wait reason: %s (age %ds)", res.Reason, res.ClaimAgeSeconds)
}

package agent

import (
	"strings"
	"testing"
)

// 018 T-025 / FR-014: a wait that times out parks the node honestly in
// `waiting` and surfaces ONE stall notice to the parent — the bounded recheck
// must not turn into a spin or a notice per recheck.
func TestWaitTimesOutIntoWaitingWithOneStallNotice(t *testing.T) {
	c, rootID := graphCoordinator(t)
	child, err := graphSpawn(t, c, rootID, "stall job", "recon", []string{"s"})
	if err != nil {
		t.Fatal(err)
	}

	res, err := c.WaitForMessage(child.ID, 1)
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != "timed_out" || res.WaitedSecs != 1 {
		t.Fatalf("wait result=%+v want timed_out after 1s", res)
	}

	node, err := c.DB.GetAgentNode(child.ID)
	if err != nil {
		t.Fatal(err)
	}
	if node.Status != AgentStatusWaiting || node.WaitKind != "agents" {
		t.Fatalf("node status=%s wait_kind=%q want waiting/agents", node.Status, node.WaitKind)
	}

	// Exactly one notice, and it names the agent and the reason. The idle loop
	// rechecks MaxIdleRechecks times, so more than one row would mean the notice
	// fires per recheck instead of per stall.
	pending, err := c.DB.PendingFor(rootID)
	if err != nil {
		t.Fatal(err)
	}
	if len(pending) != 1 {
		t.Fatalf("parent inbox=%d want exactly one stall notice", len(pending))
	}
	body := pending[0].Body
	if !strings.Contains(body, "stall notice") || !strings.Contains(body, child.ID) {
		t.Fatalf("notice body=%q", body)
	}
	if !strings.Contains(body, "3 idle rechecks") {
		t.Fatalf("notice does not say how long it waited: %q", body)
	}
}

// The stall latch is per idle period: a delivery clears it, so the next stall
// still reaches the parent instead of being swallowed for the rest of the run.
func TestStallLatchResetsAfterDelivery(t *testing.T) {
	c, rootID := graphCoordinator(t)
	child, err := graphSpawn(t, c, rootID, "stall twice job", "recon", []string{"s"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.WaitForMessage(child.ID, 1); err != nil {
		t.Fatal(err)
	}
	if pending, _ := c.DB.PendingFor(rootID); len(pending) != 1 {
		t.Fatalf("first stall notice missing: %d", len(pending))
	}

	// A delivery ends the idle period: the next turn drains it at its tool
	// boundary, which clears both the wait guard and the stall latch.
	release := c.BeginTurn(child.ID)
	if _, code, err := c.Send(rootID, child.ID, "instruction", "normal", "keep going", false); err != nil || code != "delivered" {
		t.Fatalf("send code=%s err=%v", code, err)
	}
	if msg, ok := c.TurnInterrupt(child.ID); !ok || !strings.Contains(msg, "keep going") {
		t.Fatalf("turn did not drain the delivery: ok=%v msg=%q", ok, msg)
	}
	release()
	if _, err := c.WaitForMessage(child.ID, 1); err != nil {
		t.Fatal(err)
	}
	pending, err := c.DB.PendingFor(rootID)
	if err != nil {
		t.Fatal(err)
	}
	if len(pending) != 2 {
		t.Fatalf("parent inbox=%d want 2 (one notice per idle period)", len(pending))
	}
}

package agent

import (
	"strings"
	"testing"
)

// 018 T-022 / US2 acceptance 1: a message to a running agent lands in its
// mailbox and flags the turn, and the turn drains it at its next tool boundary.
func TestMessageInterruptsRunningTurn(t *testing.T) {
	c, rootID := graphCoordinator(t)
	child, err := graphSpawn(t, c, rootID, "interrupt job", "recon", []string{"s"})
	if err != nil {
		t.Fatal(err)
	}

	// Inside a turn, a delivery is visible at the boundary.
	release := c.BeginTurn(child.ID)
	if msg, ok := c.TurnInterrupt(child.ID); ok {
		t.Fatalf("interrupt fired before any delivery: %q", msg)
	}
	if _, code, err := c.Send(rootID, child.ID, "instruction", "high", "stop and report", false); err != nil || code != "delivered" {
		t.Fatalf("send code=%s err=%v", code, err)
	}
	msg, ok := c.TurnInterrupt(child.ID)
	if !ok || !strings.Contains(msg, "stop and report") {
		t.Fatalf("turn did not see the message: ok=%v msg=%q", ok, msg)
	}
	if pending, err := c.DB.PendingFor(child.ID); err != nil || len(pending) != 0 {
		t.Fatalf("mailbox after drain=%d err=%v, want 0", len(pending), err)
	}
	// One drain per boundary: the same flag is not replayed.
	if msg, ok := c.TurnInterrupt(child.ID); ok {
		t.Fatalf("interrupt replayed: %q", msg)
	}
	release()

	// A delivery with no turn armed is not an interrupt; the message waits.
	release = c.BeginTurn(child.ID)
	release()
	if _, _, err := c.Send(rootID, child.ID, "information", "normal", "later", false); err != nil {
		t.Fatal(err)
	}
	if msg, ok := c.TurnInterrupt(child.ID); ok {
		t.Fatalf("interrupt fired after the turn ended: %q", msg)
	}
	if pending, err := c.DB.PendingFor(child.ID); err != nil || len(pending) != 1 {
		t.Fatalf("mailbox after the turn ended=%d err=%v, want the message kept", len(pending), err)
	}
}

package agent

import "testing"

// 018 T-008: ConsumePending drains a mailbox in priority order and marks it read,
// so a parent that waits once sees an urgent instruction before an old query.
func TestConsumePendingDrainsInPriorityOrder(t *testing.T) {
	c, rootID := graphCoordinator(t)
	child, err := graphSpawn(t, c, rootID, "consume job", "recon", []string{"s"})
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range []struct{ typ, prio, body string }{
		{"query", "normal", "how is it going?"},
		{"instruction", "urgent", "stop and report now"},
		{"information", "low", "fyi"},
	} {
		if _, code, err := c.Send(rootID, child.ID, m.typ, m.prio, m.body, false); err != nil || code != "delivered" {
			t.Fatalf("send %s: code=%s err=%v", m.prio, code, err)
		}
	}

	msgs, err := c.ConsumePending(child.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(msgs) != 3 {
		t.Fatalf("drained %d messages, want 3", len(msgs))
	}
	order := []string{msgs[0].Priority, msgs[1].Priority, msgs[2].Priority}
	if order[0] != "urgent" || order[1] != "normal" || order[2] != "low" {
		t.Fatalf("drain order=%v, want urgent, normal, low", order)
	}
	// Drained means read: a second drain is empty, so a message is never
	// delivered to the model twice.
	again, err := c.ConsumePending(child.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(again) != 0 {
		t.Fatalf("second drain returned %d messages, want 0", len(again))
	}
}

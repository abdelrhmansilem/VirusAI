package server

import (
	"context"
	"strconv"
	"testing"
)

// 018: the operator's typed target must become an operator scope row at creation.
// Without it every normal run starts with no operator ceiling, and the only way an
// agent could get host scope would be to widen — which the ceiling refuses. This is
// the fourth scenario: it makes "no operator row" unreachable in a normal flow.
func TestSeedRecordsTypedTargetAsOperatorScope(t *testing.T) {
	skipWithoutDSN(t)
	m, err := NewManager(t.TempDir(), "")
	if err != nil {
		t.Fatalf("manager: %v", err)
	}
	t.Cleanup(func() { m.Close() })
	ctx, cancel := context.WithCancel(context.Background())
	s := New(ctx, m, t.TempDir(), t.TempDir(), t.TempDir())
	t.Cleanup(func() { stopTestServer(t, s, cancel) })

	task, err := m.CreateTask("scan https://app.example.com/login", "goal", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	taskID, _ := strconv.ParseInt(task.ID, 10, 64)
	t.Cleanup(func() { _, _ = m.DeleteTask(task.ID, DeleteTaskOptions{}) })

	s.seed(task, task.Description)

	as := m.Assets()
	rows, err := as.ListTaskScope(taskID)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 {
		t.Fatalf("task scope after seeding=%+v, want exactly the typed target", rows)
	}
	if rows[0].Source != "manual" || rows[0].Domain != "app.example.com" {
		t.Fatalf("seeded row=%+v, want a manual row for app.example.com", rows[0])
	}

	// The ceiling now works for the run: an agent can declare a host inside it and
	// cannot declare one outside it.
	if err := as.CheckAgentScopeWithinCeiling(taskID, "subdomain", "api.app.example.com"); err != nil {
		t.Fatalf("a host inside the typed target was refused: %v", err)
	}
	if err := as.CheckAgentScopeWithinCeiling(taskID, "root_domain", "other.net"); err == nil {
		t.Fatal("a host outside the typed target was accepted")
	}
}

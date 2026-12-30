package server

import (
	"context"
	"strconv"
	"testing"

	"github.com/abdelrhmansilem/virusai/agent"
)

// 018 T-024 / FR-013: with policy=pause, exhaustion parks the whole graph as
// budget_paused before the next LLM call, and only an explicit resume moves a
// parked agent back to a runnable state.
func TestPauseTaskForBudgetParksActiveNodes(t *testing.T) {
	s, c, root, taskID := squadTestHarness(t)
	child, err := c.Spawn(context.Background(), agent.SpawnInput{
		ParentID: root.ID, Name: "budget-child", Task: "budget job",
		Role: "reporter", Skills: []string{"s"},
	})
	if err != nil {
		t.Fatal(err)
	}
	node, err := s.m.PG().GetAgentNode(child.ID)
	if err != nil || node.ChildTaskID == nil {
		t.Fatalf("child task not linked: %+v err=%v", node, err)
	}
	t.Cleanup(func() { _, _ = s.m.DeleteTask(strconv.FormatInt(*node.ChildTaskID, 10), DeleteTaskOptions{}) })

	s.pauseTaskForBudget(strconv.FormatInt(taskID, 10), "budget exhausted")

	for _, id := range []string{root.ID, child.ID} {
		n, err := s.m.PG().GetAgentNode(id)
		if err != nil {
			t.Fatal(err)
		}
		if n.Status != agent.AgentStatusBudgetPaused {
			t.Fatalf("node %s status=%s want budget_paused", id, n.Status)
		}
	}

	// The operator resume brings the root back to a runnable state; the child
	// stays parked until its own resume, which is the point of the policy.
	s.resumeSquadNodeForTask(strconv.FormatInt(taskID, 10))
	back, err := s.m.PG().GetAgentNode(root.ID)
	if err != nil {
		t.Fatal(err)
	}
	if back.Status != agent.AgentStatusWaiting {
		t.Fatalf("root after resume=%s want waiting", back.Status)
	}
	stillParked, err := s.m.PG().GetAgentNode(child.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stillParked.Status != agent.AgentStatusBudgetPaused {
		t.Fatalf("child after the root's resume=%s want budget_paused", stillParked.Status)
	}

	// Resuming an agent that is not parked is a no-op, not a status change.
	if err := c.Resume(root.ID); err != nil {
		t.Fatal(err)
	}
	if n, _ := s.m.PG().GetAgentNode(root.ID); n.Status != agent.AgentStatusWaiting {
		t.Fatalf("resume of a non-parked agent changed status to %s", n.Status)
	}
}

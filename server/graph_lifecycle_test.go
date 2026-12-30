package server

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	"github.com/abdelrhmansilem/virusai/agent"
)

// 018 US3 acceptance 1: agent_finish closes the node and posts the structured
// completion report to the parent, with the ids of the reports it filed.
func TestAgentFinishPostsCompletionToParent(t *testing.T) {
	s, c, root, _ := squadTestHarness(t)
	child, err := c.Spawn(context.Background(), agent.SpawnInput{
		ParentID: root.ID, Name: "finishing-child", Task: "finish job",
		Role: "recon", Skills: []string{"s"},
	})
	if err != nil {
		t.Fatal(err)
	}
	node, err := s.m.PG().GetAgentNode(child.ID)
	if err != nil || node.ChildTaskID == nil {
		t.Fatalf("child task not linked: %+v err=%v", node, err)
	}
	t.Cleanup(func() { _, _ = s.m.DeleteTask(strconv.FormatInt(*node.ChildTaskID, 10), DeleteTaskOptions{}) })

	tool := s.toolAgentFinish()
	ctx := agent.WithRunInfo(context.Background(), agent.RunInfo{TaskID: *node.ChildTaskID})
	res, err := tool.Call(ctx, json.RawMessage(`{
		"result_summary":"mapped the login flow",
		"findings":["admin panel is reachable","no rate limit on /login"],
		"open_items":["password reset not tested"],
		"success":true,
		"final_recommendations":["test reset next"]
	}`), nil)
	if err != nil || res.IsError {
		t.Fatalf("agent_finish: %s %v", res.Flatten(), err)
	}

	done, err := s.m.PG().GetAgentNode(child.ID)
	if err != nil || done.Status != agent.AgentStatusCompleted {
		t.Fatalf("child status=%v err=%v, want completed", done, err)
	}

	pending, err := s.m.PG().PendingFor(root.ID)
	if err != nil || len(pending) != 1 {
		t.Fatalf("parent inbox=%d err=%v, want exactly one completion message", len(pending), err)
	}
	if pending[0].Type != "completion" || pending[0].Sender != child.ID {
		t.Fatalf("completion message=%+v", pending[0])
	}
	var payload map[string]any
	if err := json.Unmarshal([]byte(pending[0].Body), &payload); err != nil {
		t.Fatalf("completion body is not structured JSON: %v (%s)", err, pending[0].Body)
	}
	if payload["result_summary"] != "mapped the login flow" || payload["success"] != true {
		t.Fatalf("payload=%v", payload)
	}
	if payload["findings_count"] != float64(2) {
		t.Fatalf("findings_count=%v want 2", payload["findings_count"])
	}
	if open, ok := payload["open_items"].([]any); !ok || len(open) != 1 {
		t.Fatalf("open_items=%v want the unresolved item carried through", payload["open_items"])
	}
	if ids, ok := payload["filed_report_ids"].([]any); !ok || len(ids) != 0 {
		t.Fatalf("filed_report_ids=%v want an empty list for a child that filed nothing", payload["filed_report_ids"])
	}
}

// 018 US3 acceptance 3 / FR-011: a child task that ends without a completion
// report leaves a terminal notice in the parent's inbox and a terminal node.
func TestTerminalNoticeWhenTaskEndsWithoutCompletion(t *testing.T) {
	s, c, root, _ := squadTestHarness(t)
	child, err := c.Spawn(context.Background(), agent.SpawnInput{
		ParentID: root.ID, Name: "crashing-child", Task: "crash job",
		Role: "recon", Skills: []string{"s"},
	})
	if err != nil {
		t.Fatal(err)
	}
	node, err := s.m.PG().GetAgentNode(child.ID)
	if err != nil || node.ChildTaskID == nil {
		t.Fatalf("child task not linked: %+v err=%v", node, err)
	}
	t.Cleanup(func() { _, _ = s.m.DeleteTask(strconv.FormatInt(*node.ChildTaskID, 10), DeleteTaskOptions{}) })

	s.onSquadTerminal(*node.ChildTaskID, "failed", "provider error")

	after, err := s.m.PG().GetAgentNode(child.ID)
	if err != nil || after.Status != agent.AgentStatusFailed {
		t.Fatalf("child status=%v err=%v, want failed", after, err)
	}
	pending, err := s.m.PG().PendingFor(root.ID)
	if err != nil || len(pending) != 1 {
		t.Fatalf("parent inbox=%d err=%v, want one terminal notice", len(pending), err)
	}
	if !strings.Contains(pending[0].Body, "terminal notice") || !strings.Contains(pending[0].Body, child.ID) {
		t.Fatalf("notice body=%q", pending[0].Body)
	}
	if !strings.Contains(pending[0].Body, "provider error") {
		t.Fatalf("notice lost the end reason: %q", pending[0].Body)
	}

	// A second terminal event must not post a second notice.
	s.onSquadTerminal(*node.ChildTaskID, "failed", "provider error")
	if pending, err := s.m.PG().PendingFor(root.ID); err != nil || len(pending) != 1 {
		t.Fatalf("parent inbox after a repeat=%d err=%v, want 1", len(pending), err)
	}
}

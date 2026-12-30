package server

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	actool "github.com/Autumn-27/norma/tool"

	"github.com/abdelrhmansilem/virusai/agent"
)

// 018 T-013..T-018: the six squad tools' contracts at the tool layer, with the
// ROOT agent as the caller (the same door the model uses). The child-as-caller
// paths are covered by graph_lifecycle_test.go and graph_refusal_audit_test.go.

func squadTool(t *testing.T, s *Server, name string) actool.CoreTool {
	t.Helper()
	for _, tl := range s.squadTools() {
		if tl.Name() == name {
			return tl
		}
	}
	t.Fatalf("%s not in squadTools", name)
	return nil
}

func squadCtx(taskID int64) context.Context {
	return agent.WithRunInfo(context.Background(), agent.RunInfo{TaskID: taskID})
}

// T-013: create_agent returns the structured child descriptor.
func TestCreateAgentReturnsChildDescriptor(t *testing.T) {
	s, c, root, taskID := squadTestHarness(t)
	res, err := squadTool(t, s, "create_agent").Call(squadCtx(taskID),
		json.RawMessage(`{"name":"descriptor-child","task":"describe me","role":"reporter","skills":["a","b"]}`), nil)
	if err != nil || res.IsError {
		t.Fatalf("create_agent: %s %v", res.Flatten(), err)
	}
	var desc struct {
		ID       string   `json:"id"`
		Name     string   `json:"name"`
		Role     string   `json:"role"`
		Skills   []string `json:"skills"`
		ParentID string   `json:"parent_id"`
		Depth    int      `json:"depth"`
	}
	if err := json.Unmarshal([]byte(res.Flatten()), &desc); err != nil {
		t.Fatalf("descriptor is not JSON: %v (%s)", err, res.Flatten())
	}
	if len(desc.ID) != 8 || desc.ParentID != root.ID || desc.Role != "reporter" || desc.Depth != 1 {
		t.Fatalf("descriptor=%+v", desc)
	}
	if len(desc.Skills) != 2 || desc.Skills[0] != "a" {
		t.Fatalf("skills=%v", desc.Skills)
	}
	node, err := s.m.PG().GetAgentNode(desc.ID)
	if err != nil || node.ChildTaskID == nil {
		t.Fatalf("child task not linked: %+v err=%v", node, err)
	}
	t.Cleanup(func() { _, _ = s.m.DeleteTask(strconv.FormatInt(*node.ChildTaskID, 10), DeleteTaskOptions{}) })
	_ = c
}

// T-014: send_message_to_agent returns the delivery status and refuses a self
// send as a coded refusal rather than a generic failure.
func TestSendMessageToAgentDeliveryStatus(t *testing.T) {
	s, c, root, taskID := squadTestHarness(t)
	child, err := c.Spawn(context.Background(), agent.SpawnInput{
		ParentID: root.ID, Name: "msg-child", Task: "receive a message", Role: "reporter", Skills: []string{"s"},
	})
	if err != nil {
		t.Fatal(err)
	}
	node, err := s.m.PG().GetAgentNode(child.ID)
	if err != nil || node.ChildTaskID == nil {
		t.Fatalf("child task not linked: %+v err=%v", node, err)
	}
	t.Cleanup(func() { _, _ = s.m.DeleteTask(strconv.FormatInt(*node.ChildTaskID, 10), DeleteTaskOptions{}) })

	tool := squadTool(t, s, "send_message_to_agent")
	res, err := tool.Call(squadCtx(taskID), json.RawMessage(`{"target_agent_id":"`+child.ID+`","message":"what is your status?","message_type":"query"}`), nil)
	if err != nil || res.IsError {
		t.Fatalf("send: %s %v", res.Flatten(), err)
	}
	var out struct {
		DeliveryStatus string `json:"delivery_status"`
		MessageID      int64  `json:"message_id"`
	}
	if err := json.Unmarshal([]byte(res.Flatten()), &out); err != nil {
		t.Fatalf("send result is not JSON: %v (%s)", err, res.Flatten())
	}
	if out.DeliveryStatus != "delivered" || out.MessageID == 0 {
		t.Fatalf("delivery=%+v", out)
	}

	// Self send is refused with a reason code, not a bare error.
	self, err := tool.Call(squadCtx(taskID), json.RawMessage(`{"target_agent_id":"`+root.ID+`","message":"note to self","message_type":"information"}`), nil)
	if err != nil {
		t.Fatal(err)
	}
	if !self.IsError || !strings.Contains(self.Flatten(), "send_to_self") {
		t.Fatalf("self send=%q want a send_to_self refusal", self.Flatten())
	}
}

// T-015: wait_for_agents returns distinct timed_out and duplicate_wait results.
func TestWaitForAgentsResultCodes(t *testing.T) {
	s, c, _, taskID := squadTestHarness(t)
	// A live server keeps the coordinator's cancel context open; the harness
	// builds it from a canceled one, which would end the wait immediately.
	c.SetCancelContext(context.Background())
	tool := squadTool(t, s, "wait_for_agents")
	first, err := tool.Call(squadCtx(taskID), json.RawMessage(`{"reason":"waiting on children","timeout_seconds":1}`), nil)
	if err != nil || first.IsError {
		t.Fatalf("first wait: %s %v", first.Flatten(), err)
	}
	if !strings.Contains(first.Flatten(), `"timed_out"`) {
		t.Fatalf("first wait=%s want timed_out", first.Flatten())
	}
	second, err := tool.Call(squadCtx(taskID), json.RawMessage(`{"reason":"waiting again","timeout_seconds":1}`), nil)
	if err != nil || second.IsError {
		t.Fatalf("second wait: %s %v", second.Flatten(), err)
	}
	if !strings.Contains(second.Flatten(), `"duplicate_wait"`) {
		t.Fatalf("second wait=%s want duplicate_wait", second.Flatten())
	}
}

// T-016: view_agent_graph renders the indented tree with status counts.
func TestViewAgentGraphOutput(t *testing.T) {
	s, c, root, taskID := squadTestHarness(t)
	child, err := c.Spawn(context.Background(), agent.SpawnInput{
		ParentID: root.ID, Name: "graph-child", Task: "appear in the tree", Role: "reporter", Skills: []string{"s"},
	})
	if err != nil {
		t.Fatal(err)
	}
	node, err := s.m.PG().GetAgentNode(child.ID)
	if err != nil || node.ChildTaskID == nil {
		t.Fatalf("child task not linked: %+v err=%v", node, err)
	}
	t.Cleanup(func() { _, _ = s.m.DeleteTask(strconv.FormatInt(*node.ChildTaskID, 10), DeleteTaskOptions{}) })

	res, err := squadTool(t, s, "view_agent_graph").Call(squadCtx(taskID), json.RawMessage(`{}`), nil)
	if err != nil || res.IsError {
		t.Fatalf("view: %s %v", res.Flatten(), err)
	}
	out := res.Flatten()
	for _, want := range []string{root.ID, child.ID, "graph-child", "reporter/running", "(you)", "total=2", "active=2", "running=2"} {
		if !strings.Contains(out, want) {
			t.Fatalf("graph output missing %q:\n%s", want, out)
		}
	}
}

// T-018: stop_agent stops a descendant with cascade and refuses self-stop.
func TestStopAgentCascadeAndSelfRefusal(t *testing.T) {
	s, c, root, taskID := squadTestHarness(t)
	child, err := c.Spawn(context.Background(), agent.SpawnInput{
		ParentID: root.ID, Name: "stop-child", Task: "be stopped", Role: "reporter", Skills: []string{"s"},
	})
	if err != nil {
		t.Fatal(err)
	}
	node, err := s.m.PG().GetAgentNode(child.ID)
	if err != nil || node.ChildTaskID == nil {
		t.Fatalf("child task not linked: %+v err=%v", node, err)
	}
	t.Cleanup(func() { _, _ = s.m.DeleteTask(strconv.FormatInt(*node.ChildTaskID, 10), DeleteTaskOptions{}) })

	tool := squadTool(t, s, "stop_agent")
	res, err := tool.Call(squadCtx(taskID), json.RawMessage(`{"target_agent_id":"`+child.ID+`","cascade":true,"reason":"off track"}`), nil)
	if err != nil || res.IsError {
		t.Fatalf("stop: %s %v", res.Flatten(), err)
	}
	if !strings.Contains(res.Flatten(), child.ID) {
		t.Fatalf("stop result does not name the stopped agent: %s", res.Flatten())
	}
	stopped, err := s.m.PG().GetAgentNode(child.ID)
	if err != nil || stopped.Status != agent.AgentStatusStopped {
		t.Fatalf("child status=%v err=%v want stopped", stopped, err)
	}

	self, err := tool.Call(squadCtx(taskID), json.RawMessage(`{"target_agent_id":"`+root.ID+`","cascade":false,"reason":"me"}`), nil)
	if err != nil {
		t.Fatal(err)
	}
	if !self.IsError || !strings.Contains(self.Flatten(), "stop_self") {
		t.Fatalf("self stop=%q want a stop_self refusal", self.Flatten())
	}
}

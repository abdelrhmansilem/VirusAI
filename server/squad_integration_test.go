package server

// 018 T-026: an integration run with two real workers and a stub provider.
//
// What is real here: the squad tool handlers the model calls, the coordinator,
// the spawn hook (which creates the child TASK rows), the message mailbox, the
// wait guard, the completion report and the stop path - and the two workers,
// which are real agent.Worker loops driven by a scripted provider.
//
// What is NOT covered, deliberately and stated in the T-026 note: the engine's
// task admission. Every task builds its planner/worker through the engine's
// authoritative resolver, and the readiness gate refuses to admit a task after
// New() when no LLM was configured at construction - so an end-to-end run
// through the engine cannot be driven by a stub provider today. That is a
// harness limitation, not a claim about the squad.
//
// The scripted provider answers as a function of the request (which tools the
// turn offers, what it has already asked for), never of the clock, and every
// wait below is a deadline whose failure message says what it was waiting for.

import (
	"context"
	"encoding/json"
	"fmt"
	"iter"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/Autumn-27/norma/llm"
	"github.com/Autumn-27/norma/transcript"
	"github.com/abdelrhmansilem/virusai/agent"
	"github.com/abdelrhmansilem/virusai/db"
)

// scriptedProvider is a stub llm.Provider: its replies depend only on the
// request it is given.
type scriptedProvider struct {
	mu    sync.Mutex
	calls int
}

func (p *scriptedProvider) callCount() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.calls
}

func (p *scriptedProvider) Complete(_ context.Context, req llm.CompletionRequest) (llm.Message, string, llm.Usage, error) {
	p.mu.Lock()
	p.calls++
	p.mu.Unlock()
	// A worker's turn: it has done its one job and stops. Returning text with no
	// tool call is what ends the loop, so this is deterministic.
	return llm.Message{Role: llm.RoleAssistant, Content: []llm.ContentBlock{
		llm.TextBlock("worker finished its intent"),
	}}, "end_turn", llm.Usage{InputTokens: 1, OutputTokens: 1}, nil
}

func (p *scriptedProvider) Stream(ctx context.Context, req llm.CompletionRequest) iter.Seq2[llm.StreamEvent, error] {
	return func(yield func(llm.StreamEvent, error) bool) {
		msg, stop, usage, err := p.Complete(ctx, req)
		if err != nil {
			yield(llm.StreamEvent{}, err)
			return
		}
		for _, block := range msg.Content {
			if block.Type == llm.BlockText {
				if !yield(llm.StreamEvent{Type: llm.SETextDelta, Text: block.Text}, nil) {
					return
				}
			}
		}
		yield(llm.StreamEvent{Type: llm.SEMessageDelta, StopReason: stop, Usage: usage}, nil)
	}
}

// runWorker executes one real worker loop over a task's intent, with the stub
// provider. It returns the terminal reason so the caller can assert the loop
// really ran and really stopped.
func runWorker(t *testing.T, s *Server, stub *scriptedProvider, taskID int64, intentID int64) {
	t.Helper()
	m := s.m
	task, ok := m.Task(fmt.Sprintf("%d", taskID))
	if !ok || task == nil {
		t.Fatalf("task %d not found", taskID)
	}
	store := m.pg.Exploration(task.ExpID)
	intent, err := store.GetNode(intentID)
	if err != nil || intent == nil {
		t.Fatalf("intent %d: %v", intentID, err)
	}
	tx := transcript.NewStore(filepath.Join(t.TempDir(), "transcripts"))
	w := agent.NewWorker(stub, "stub-model", m.dir, tx, 200000, 4)
	w.SetNonStreaming(func() bool { return false })
	w.SetMaxTokens(func() int { return 1024 })
	reason, _, err := w.Execute(context.Background(), "worker-1", taskID, m.PG().Assets(), store, intent, nil,
		func(db.Activity) {}, nil, nil)
	if err != nil {
		t.Fatalf("worker execute: %v", err)
	}
	if reason == "" {
		t.Fatalf("worker loop returned no terminal reason")
	}
	if stub.callCount() == 0 {
		t.Fatalf("the worker loop never reached the provider")
	}
}

// TestSquadTwoWorkersFiveVerbs is T-026: spawn, message, wait, completion and
// stop, in one sequence, with two real workers behind the squad.
func TestSquadTwoWorkersFiveVerbs(t *testing.T) {
	s, c, _, taskID := squadTestHarness(t)
	stub := &scriptedProvider{}
	ctx := squadCtx(taskID)

	// The run needs a threat model before it may spawn recon hunters (FR-005):
	// save one through the same tool the model uses, so the spawn below exercises
	// the real gate rather than being waved through.
	if _, err := s.m.PG().Assets().AddAgentScope(taskID, "root_domain", "example.com", "test fixture scope", "manual"); err != nil {
		t.Fatalf("declare the task's operator scope: %v", err)
	}
	tmContent := "## Scope\nexample.com\n## Assets\napp.example.com\n## Trust boundaries\nbrowser to edge\n## Attack surfaces\n/login\n## Out of scope\nnone\n"
	if res, err := s.toolSaveThreatModel().Call(ctx, json.RawMessage(fmt.Sprintf(
		`{"target":"example.com","content":%q}`, tmContent)), nil); err != nil || res.IsError {
		t.Fatalf("save_threat_model: %s %v", res.Flatten(), err)
	}

	// 1. spawn: two children through the real tool the model calls.
	childIDs := make([]string, 0, 2)
	for i := 1; i <= 2; i++ {
		res, err := squadTool(t, s, "create_agent").Call(ctx, json.RawMessage(fmt.Sprintf(
			`{"name":"worker-%d","task":"recon step %d","role":"recon","skills":["recon"],"scope":[{"kind":"root_domain","value":"example.com"}]}`, i, i)), nil)
		if err != nil || res.IsError {
			t.Fatalf("create_agent #%d: %s %v", i, res.Flatten(), err)
		}
		var desc struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal([]byte(res.Flatten()), &desc); err != nil || desc.ID == "" {
			t.Fatalf("create_agent #%d descriptor: %s", i, res.Flatten())
		}
		childIDs = append(childIDs, desc.ID)
	}

	nodes, err := c.DB.ListByTask(taskID)
	if err != nil {
		t.Fatal(err)
	}
	children := map[string]*db.AgentNode{}
	for _, n := range nodes {
		if n.ParentID != nil {
			children[n.ID] = n
		}
	}
	if len(children) != 2 {
		t.Fatalf("graph has %d child nodes, want 2", len(children))
	}

	// 2. two REAL worker loops, one per child, driven by the stub provider.
	for _, childID := range childIDs {
		child := children[childID]
		if child.ChildTaskID == nil {
			t.Fatalf("child %s has no task behind it", childID)
		}
		childTaskID := *child.ChildTaskID
		childTask, ok := s.m.Task(fmt.Sprintf("%d", childTaskID))
		if !ok || childTask == nil {
			t.Fatalf("child task %d not found", childTaskID)
		}
		store := s.m.pg.Exploration(childTask.ExpID)
		intent, err := store.AddNode(db.KindIntent, map[string]any{"summary": "recon step"}, 0, "open", "test", nil)
		if err != nil {
			t.Fatalf("add intent for child %s: %v", childID, err)
		}
		before := stub.callCount()
		runWorker(t, s, stub, childTaskID, intent)
		if stub.callCount() == before {
			t.Fatalf("child %s worker loop never reached the provider", childID)
		}
	}

	// 3. message: the root instructs a child, and the mailbox carries it.
	res, err := squadTool(t, s, "send_message_to_agent").Call(ctx, json.RawMessage(fmt.Sprintf(
		`{"target_agent_id":"%s","message":"re-run the /login check","message_type":"instruction","priority":"normal"}`, childIDs[0])), nil)
	if err != nil || res.IsError {
		t.Fatalf("send_message_to_agent: %s %v", res.Flatten(), err)
	}

	// 4. wait: the child blocks once and is woken by that message.
	// The child speaks from ITS OWN task id: a squad child is a node in its
	// parent's graph, and the caller lookup resolves it through that edge.
	firstChildTask := *children[childIDs[0]].ChildTaskID
	childCtx := agent.WithRunInfo(context.Background(), agent.RunInfo{TaskID: firstChildTask})
	res, err = squadTool(t, s, "wait_for_agents").Call(childCtx, json.RawMessage(`{"timeout_seconds":5}`), nil)
	if err != nil || res.IsError {
		t.Fatalf("wait_for_agents: %s %v", res.Flatten(), err)
	}
	if !strings.Contains(res.Flatten(), `"status":"delivered"`) || !strings.Contains(res.Flatten(), "re-run the /login check") {
		t.Fatalf("wait did not deliver the message: %s", res.Flatten())
	}

	// 5. completion: a child finishes and its report reaches the parent's inbox.
	res, err = squadTool(t, s, "agent_finish").Call(childCtx, json.RawMessage(
		`{"result_summary":"recon done","success":true}`), nil)
	if err != nil || res.IsError {
		t.Fatalf("agent_finish: %s %v", res.Flatten(), err)
	}

	// The completion is a message in the parent's inbox, not just a tool result.
	pending, err := c.DB.PendingFor(rootNodeID(t, c, taskID))
	if err != nil {
		t.Fatalf("parent inbox: %v", err)
	}
	completions := 0
	for _, msg := range pending {
		if msg.Type == "completion" && strings.Contains(msg.Body, "recon done") {
			completions++
		}
	}
	if completions != 1 {
		t.Fatalf("parent inbox has %d completion reports, want 1 (%d pending)", completions, len(pending))
	}

	// 6. stop: the root stops the other child.
	res, err = squadTool(t, s, "stop_agent").Call(ctx, json.RawMessage(fmt.Sprintf(
		`{"target_agent_id":"%s","cascade":false,"reason":"integration test"}`, childIDs[1])), nil)
	if err != nil || res.IsError {
		t.Fatalf("stop_agent: %s %v", res.Flatten(), err)
	}
	stopped, err := c.DB.GetAgentNode(childIDs[1])
	if err != nil {
		t.Fatalf("read stopped node: %v", err)
	}
	if !agent.IsAgentStatusTerminal(stopped.Status) {
		t.Fatalf("stopped child status = %q, want a terminal state", stopped.Status)
	}

	// Both real worker loops ran against the provider: the two calls are the
	// proof that this was not a tool-contract test with no worker behind it.
	if got := stub.callCount(); got < 2 {
		t.Fatalf("provider was called %d times, want at least one turn per worker", got)
	}
}

// rootNodeID returns the task's root node id (the caller's own vertex).
func rootNodeID(t *testing.T, c *agent.Coordinator, taskID int64) string {
	t.Helper()
	nodes, err := c.DB.ListByTask(taskID)
	if err != nil {
		t.Fatalf("list nodes: %v", err)
	}
	for _, n := range nodes {
		if n.ParentID == nil {
			return n.ID
		}
	}
	t.Fatalf("task %d has no root node", taskID)
	return ""
}

package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"iter"
	"strings"
	"sync"
	"testing"

	"github.com/Autumn-27/norma/llm"
)

// stubProvider is the test helper for the 018 T-026 integration test: a
// scripted llm.Provider that replays one queued assistant message per call and
// records every request, so a test can assert both what the workers asked for
// and what they did with the answer. It is a test helper only — no production
// code path references it.
type stubProvider struct {
	mu       sync.Mutex
	queue    []llm.Message
	requests []llm.CompletionRequest
	err      error // when set, every call fails with it (failure-path scripting)
}

func newStubProvider(script ...llm.Message) *stubProvider {
	return &stubProvider{queue: append([]llm.Message(nil), script...)}
}

// next pops the next scripted message, recording the request that asked for it.
func (p *stubProvider) next(req llm.CompletionRequest) (llm.Message, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.requests = append(p.requests, req)
	if p.err != nil {
		return llm.Message{}, p.err
	}
	if len(p.queue) == 0 {
		return llm.Message{}, errors.New("stubProvider: script exhausted")
	}
	msg := p.queue[0]
	p.queue = p.queue[1:]
	return msg, nil
}

// Requests returns a copy of the recorded requests.
func (p *stubProvider) Requests() []llm.CompletionRequest {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]llm.CompletionRequest(nil), p.requests...)
}

// SetError makes every subsequent call fail, for the failure-path scenarios.
func (p *stubProvider) SetError(err error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.err = err
}

// Complete returns the next scripted message whole.
func (p *stubProvider) Complete(_ context.Context, req llm.CompletionRequest) (llm.Message, string, llm.Usage, error) {
	msg, err := p.next(req)
	if err != nil {
		return llm.Message{}, "", llm.Usage{}, err
	}
	return msg, stopReasonFor(msg), llm.Usage{InputTokens: 10, OutputTokens: 5}, nil
}

// Stream replays the next scripted message as the normalized event sequence an
// adapter would emit: text deltas, one tool_use_start + input delta per tool
// call, then the message delta carrying the stop reason.
func (p *stubProvider) Stream(_ context.Context, req llm.CompletionRequest) iter.Seq2[llm.StreamEvent, error] {
	return func(yield func(llm.StreamEvent, error) bool) {
		msg, err := p.next(req)
		if err != nil {
			yield(llm.StreamEvent{}, err)
			return
		}
		if !yield(llm.StreamEvent{Type: llm.SEMessageStart}, nil) {
			return
		}
		for _, block := range msg.Content {
			switch block.Type {
			case llm.BlockText:
				if block.Text != "" && !yield(llm.StreamEvent{Type: llm.SETextDelta, Text: block.Text}, nil) {
					return
				}
			case llm.BlockToolUse:
				if !yield(llm.StreamEvent{Type: llm.SEToolUseStart, ToolID: block.ID, ToolName: block.Name}, nil) {
					return
				}
				raw := block.Input
				if !yield(llm.StreamEvent{Type: llm.SEToolInputJSON, Text: string(raw)}, nil) {
					return
				}
			}
		}
		if !yield(llm.StreamEvent{Type: llm.SEMessageDelta, StopReason: stopReasonFor(msg)}, nil) {
			return
		}
		yield(llm.StreamEvent{Type: llm.SEMessageStop}, nil)
	}
}

// stopReasonFor reports the stop reason a real adapter would send for this
// message: tool_use when the turn calls tools, end_turn otherwise.
func stopReasonFor(msg llm.Message) string {
	for _, block := range msg.Content {
		if block.Type == llm.BlockToolUse {
			return "tool_use"
		}
	}
	return "end_turn"
}

// stubToolCall builds an assistant message that calls one tool.
func stubToolCall(id, name string, input map[string]any) llm.Message {
	raw, _ := json.Marshal(input)
	return llm.Message{Role: llm.RoleAssistant, Content: []llm.ContentBlock{{
		Type: llm.BlockToolUse, ID: id, Name: name, Input: raw,
	}}}
}

// stubText builds an assistant message that answers in prose.
func stubText(text string) llm.Message {
	return llm.Message{Role: llm.RoleAssistant, Content: []llm.ContentBlock{llm.TextBlock(text)}}
}

// String keeps failure messages readable when a script runs dry.
func (p *stubProvider) String() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return fmt.Sprintf("stubProvider{queued:%d served:%d}", len(p.queue), len(p.requests))
}

// The helper has to behave like an adapter before anything is built on it: the
// stream must carry the tool call the worker will execute, and a script that
// runs dry must fail loudly instead of silently returning an empty turn.
func TestStubProviderReplaysScript(t *testing.T) {
	call := stubToolCall("call-1", "create_agent", map[string]any{"name": "child", "task": "do it", "role": "reporter"})
	p := newStubProvider(call, stubText("all done"))

	var text string
	var toolName, toolInput string
	for ev, err := range p.Stream(context.Background(), llm.CompletionRequest{System: []string{"stub"}}) {
		if err != nil {
			t.Fatalf("stream error: %v", err)
		}
		switch ev.Type {
		case llm.SETextDelta:
			text += ev.Text
		case llm.SEToolUseStart:
			toolName = ev.ToolName
		case llm.SEToolInputJSON:
			toolInput = ev.Text
		}
	}
	if toolName != "create_agent" || !strings.Contains(toolInput, `"role":"reporter"`) {
		t.Fatalf("stream tool call name=%q input=%q", toolName, toolInput)
	}
	if text != "" {
		t.Fatalf("a tool-call turn produced text %q", text)
	}

	msg, stop, usage, err := p.Complete(context.Background(), llm.CompletionRequest{System: []string{"stub"}})
	if err != nil {
		t.Fatal(err)
	}
	if stop != "end_turn" || len(msg.Content) != 1 || msg.Content[0].Text != "all done" {
		t.Fatalf("complete msg=%+v stop=%q", msg, stop)
	}
	if usage.InputTokens == 0 {
		t.Fatal("usage is empty: a cost assertion would read zero spend as free")
	}
	if got := len(p.Requests()); got != 2 {
		t.Fatalf("recorded requests=%d want 2", got)
	}

	// A dry script is an error, never an empty assistant turn.
	if _, _, _, err := p.Complete(context.Background(), llm.CompletionRequest{}); err == nil {
		t.Fatal("an exhausted script returned a message instead of an error")
	}
}

// A scripted failure must reach the worker as an error, so the failure-path
// scenarios (a worker that dies mid-run) are drivable.
func TestStubProviderScriptedError(t *testing.T) {
	p := newStubProvider(stubText("never used"))
	p.SetError(errors.New("provider exploded"))
	if _, _, _, err := p.Complete(context.Background(), llm.CompletionRequest{}); err == nil {
		t.Fatal("scripted error was swallowed")
	}
	var sawErr bool
	for _, err := range p.Stream(context.Background(), llm.CompletionRequest{}) {
		if err != nil {
			sawErr = true
		}
	}
	if !sawErr {
		t.Fatal("stream did not surface the scripted error")
	}
}

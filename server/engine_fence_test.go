package server

import (
	"context"
	"strings"
	"testing"

	"github.com/Autumn-27/norma/llm"
)

// 024 T041b: a tool call from a worker whose claim died is refused before it
// runs. The state writes were already fenced on the claim token; the call itself
// was not, so a fenced-out worker could still reach a target.

// innerHooks records whether the wrapped hooks were reached.
type fenceInner struct {
	calls int
}

func (f *fenceInner) PreToolUse(context.Context, string, []byte) (bool, string, []byte) {
	f.calls++
	return false, "", nil
}
func (f *fenceInner) PostToolUse(context.Context, string, []byte, []byte, bool) {}
func (f *fenceInner) Stop(context.Context, []llm.Message) (bool, []string, string) {
	return false, nil, ""
}

func TestPreToolUseRefusesADeadClaim(t *testing.T) {
	inner := &fenceInner{}
	h := steerHooks{
		inner: inner,
		drain: func() (string, bool) { return "", false },
		fence: func(context.Context) (bool, string) {
			return false, "[Claim fence] claim is no longer live. The tool call was not executed."
		},
	}
	block, msg, _ := h.PreToolUse(context.Background(), "Bash", []byte(`{"command":"curl"}`))
	if !block {
		t.Fatal("a dead claim did not block the tool call")
	}
	if !strings.Contains(msg, "Claim fence") || !strings.Contains(msg, "not executed") {
		t.Fatalf("the refusal does not say what happened: %q", msg)
	}
	if inner.calls != 0 {
		t.Fatal("the tool call reached the inner hooks despite the dead claim")
	}
}

func TestPreToolUseLetsALiveClaimThrough(t *testing.T) {
	inner := &fenceInner{}
	h := steerHooks{
		inner: inner,
		drain: func() (string, bool) { return "", false },
		fence: func(context.Context) (bool, string) { return true, "" },
	}
	block, _, _ := h.PreToolUse(context.Background(), "Bash", []byte(`{"command":"ls"}`))
	if block {
		t.Fatal("a live claim was refused")
	}
	if inner.calls != 1 {
		t.Fatalf("the inner hooks were reached %d times, want 1", inner.calls)
	}
}

// No fence installed (a task-less or pre-claim path) changes nothing.
func TestPreToolUseWithoutAFenceIsUnchanged(t *testing.T) {
	inner := &fenceInner{}
	h := steerHooks{inner: inner, drain: func() (string, bool) { return "", false }}
	if block, _, _ := h.PreToolUse(context.Background(), "Bash", nil); block {
		t.Fatal("a hook set with no fence refused a call")
	}
	if inner.calls != 1 {
		t.Fatalf("the inner hooks were reached %d times, want 1", inner.calls)
	}
}

// A claim check that cannot answer refuses the call, and says so in its own
// words: "could not verify" is not "the claim is dead".
func TestPreToolUseRefusesWhenTheClaimCannotBeVerified(t *testing.T) {
	inner := &fenceInner{}
	h := steerHooks{
		inner: inner,
		drain: func() (string, bool) { return "", false },
		fence: func(context.Context) (bool, string) {
			return false, "[Claim fence] Could not verify the claim on this intent: the claim check itself failed, so the tool call was not executed."
		},
	}
	block, msg, _ := h.PreToolUse(context.Background(), "Bash", nil)
	if !block {
		t.Fatal("an unverifiable claim let a tool call through")
	}
	if !strings.Contains(msg, "Could not verify") || strings.Contains(msg, "no longer live") {
		t.Fatalf("the refusal does not distinguish an unverified claim from a dead one: %q", msg)
	}
	if inner.calls != 0 {
		t.Fatal("the tool call reached the inner hooks")
	}
}

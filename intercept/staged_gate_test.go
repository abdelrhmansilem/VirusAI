package intercept

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

// 024 T051b / FR-011: an opted-in mutating request is staged, not sent. The run
// does not wait for a person, the request exists afterwards with its target and
// reason, and nothing releases it by itself.

func optedIn(g *gateFixture) {
	g.store.mutate, g.store.methods = true, []string{"POST"}
}

func TestGateStagesAnOptedInMutatingRequest(t *testing.T) {
	g := newGate(t)
	optedIn(g)

	v := g.check("http", `{"url":"https://api.example.com/v1/orders","method":"POST","body":"x=1"}`)
	if v.res.Code != TargetMutatingStaged {
		t.Fatalf("code = %q (%s), want %s", v.res.Code, v.res.Reason, TargetMutatingStaged)
	}
	if len(g.store.staged) != 1 {
		t.Fatalf("staged %d requests, want 1", len(g.store.staged))
	}
	p := g.store.staged[0]
	if p.Method != "POST" || p.URL != "https://api.example.com/v1/orders" || p.Host != "api.example.com" {
		t.Fatalf("staged probe = %+v", p)
	}
	if p.Tool != "http" {
		t.Fatalf("staged probe tool = %q, want http", p.Tool)
	}
	if !strings.Contains(p.Reason, "opted into mutating probes") {
		t.Fatalf("the staged row has no reason: %q", p.Reason)
	}
	// The row holds the request as written, not a summary of it.
	var req map[string]any
	if err := json.Unmarshal(p.Request, &req); err != nil || req["body"] != "x=1" {
		t.Fatalf("staged request = %s (err %v)", p.Request, err)
	}
	if !strings.Contains(v.res.Reason, "staged") || !strings.Contains(v.res.Reason, "not sent") {
		t.Fatalf("the refusal does not say the request was staged and not sent: %q", v.res.Reason)
	}
	if !strings.Contains(v.res.Reason, "automatically") {
		t.Fatalf("the refusal does not say nothing releases it automatically: %q", v.res.Reason)
	}
}

// A released request runs once, and only the one that was released.
func TestGateRunsAReleasedRequestOnce(t *testing.T) {
	g := newGate(t)
	optedIn(g)
	const url = "https://api.example.com/v1/orders"
	g.store.released = map[string]bool{"POST " + url: true}

	v := g.check("http", `{"url":"`+url+`","method":"POST"}`)
	if v.res.Code == TargetMutatingStaged {
		t.Fatalf("a released request was staged again: %s", v.res.Reason)
	}
	if len(g.store.staged) != 0 {
		t.Fatalf("a released request was also staged: %+v", g.store.staged)
	}

	// Spent once: the same request a second time is staged again.
	v = g.check("http", `{"url":"`+url+`","method":"POST"}`)
	if v.res.Code != TargetMutatingStaged {
		t.Fatalf("the released request was spent twice: code=%q %s", v.res.Code, v.res.Reason)
	}
}

// A staging failure refuses the call: a mutating request that could not be
// recorded must not fall through to being sent.
func TestGateRefusesWhenTheRequestCannotBeStaged(t *testing.T) {
	g := newGate(t)
	optedIn(g)
	g.store.fail["StageProbe"] = errors.New("database is down")

	v := g.check("http", `{"url":"https://api.example.com/v1/orders","method":"POST"}`)
	if v.res.Code != TargetGateUnavailable {
		t.Fatalf("code = %q (%s), want %s", v.res.Code, v.res.Reason, TargetGateUnavailable)
	}
}

// Reads are never staged.
func TestGateDoesNotStageReads(t *testing.T) {
	g := newGate(t)
	optedIn(g)
	g.check("http", `{"url":"https://api.example.com/x","method":"GET"}`)
	if len(g.store.staged) != 0 {
		t.Fatalf("a GET was staged: %+v", g.store.staged)
	}
}

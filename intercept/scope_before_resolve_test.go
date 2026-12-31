package intercept

// 024 FR-010: the engagement's scope is asked before anything that touches the
// network. The critic found the opposite in merged code: ScopeAllowsHost was only
// consulted inside the pins step, which runs after resolution, so a call to a host
// the engagement never admitted still cost a DNS query for its name - traffic to a
// name nobody authorized, and a way for a run to learn whether that name resolves.
//
// These two tests are the proof: the refusal comes back as a scope refusal, and the
// fake resolver was never asked.

import (
	"strings"
	"testing"
)

func TestOutOfScopeHostIsRefusedBeforeResolution(t *testing.T) {
	g := newGate(t)
	g.store.scopeHosts = map[string]bool{"app.example.com": true}
	g.res.set("app.example.com", "203.0.113.7")
	// The name is deliberately absent from the resolver: if the gate resolved it,
	// the answer would be TARGET_RESOLVE_FAILED, which is a different fact about
	// the target than "you may not touch it".

	v := g.fetch("https://unlisted.example.com/")
	if v.res.Code != TargetOutOfScope {
		t.Fatalf("code = %q (%s), want %s", v.res.Code, v.res.Reason, TargetOutOfScope)
	}
	if !strings.Contains(v.res.Reason, "not in the task scope") {
		t.Fatalf("the refusal does not say the host is out of scope: %q", v.res.Reason)
	}
	if n := g.res.total(); n != 0 {
		t.Fatalf("%d DNS lookups, want none: the name was resolved before the scope refused it", n)
	}
	if len(g.store.logged) == 0 {
		t.Fatal("the refusal was not recorded")
	}
}

// The control: an admitted host is still resolved, so the test above is about the
// scope and not about resolution being switched off.
func TestAdmittedHostIsStillResolved(t *testing.T) {
	g := newGate(t)
	g.store.scopeHosts = map[string]bool{"app.example.com": true}
	g.res.set("app.example.com", "203.0.113.7")

	if v := g.fetch("https://app.example.com/"); v.res.Code == TargetOutOfScope {
		t.Fatalf("an admitted host was refused: %s", v.res.Reason)
	}
	if n := g.res.total(); n == 0 {
		t.Fatal("the admitted host was not resolved")
	}
}

// A scope that declares nothing admits nothing, and that is decided before any
// lookup too: the run does not resolve a name it could never reach.
func TestEmptyScopeRefusesBeforeResolution(t *testing.T) {
	g := newGate(t)
	g.store.empty = true

	v := g.fetch("https://app.example.com/")
	if v.res.Code != TargetOutOfScope {
		t.Fatalf("code = %q (%s), want %s", v.res.Code, v.res.Reason, TargetOutOfScope)
	}
	if !strings.Contains(v.res.Reason, "declares no scope") {
		t.Fatalf("the refusal does not say the task declares no scope: %q", v.res.Reason)
	}
	if n := g.res.total(); n != 0 {
		t.Fatalf("%d DNS lookups on a scope-less task, want none", n)
	}
}

package intercept

import (
	"errors"
	"strings"
	"testing"
)

// 024 T051 / FR-011: a mutating verb is refused before any lookup unless the
// engagement opted in and named that method. Both halves are needed, and the two
// refusals say which half is missing.

func TestGateRefusesMutatingWithoutOptIn(t *testing.T) {
	g := newGate(t)
	v := g.check("http", `{"url":"https://api.example.com/v1/orders","method":"POST"}`)
	if v.res.Code != TargetMutatingNotAllowed {
		t.Fatalf("code = %q (%s), want %s", v.res.Code, v.res.Reason, TargetMutatingNotAllowed)
	}
	if !strings.Contains(v.res.Reason, "POST") || !strings.Contains(v.res.Reason, "allow_mutating_probes") {
		t.Fatalf("the refusal does not name the method and the flag: %q", v.res.Reason)
	}
	if strings.Contains(v.res.Reason, "not in scope") {
		t.Fatalf("a mutating refusal reads like a scope refusal: %q", v.res.Reason)
	}
}

// The opt-in has to name the method: allowing POST does not allow DELETE.
func TestGateRefusesAMethodTheOptInDoesNotCover(t *testing.T) {
	g := newGate(t)
	g.store.mutate, g.store.methods = true, []string{"POST"}

	v := g.check("http", `{"url":"https://api.example.com/v1/orders/1","method":"DELETE"}`)
	if v.res.Code != TargetMutatingNotAllowed {
		t.Fatalf("DELETE: code = %q (%s), want %s", v.res.Code, v.res.Reason, TargetMutatingNotAllowed)
	}
	if !strings.Contains(v.res.Reason, "allowed only POST") {
		t.Fatalf("the refusal does not say what was allowed: %q", v.res.Reason)
	}

	// The method that was named goes through this layer.
	v = g.check("http", `{"url":"https://api.example.com/v1/orders","method":"POST"}`)
	if v.res.Code == TargetMutatingNotAllowed {
		t.Fatalf("POST was refused though the opt-in named it: %s", v.res.Reason)
	}
}

// A flag with no methods allows nothing: a half-configured scope probes nothing
// rather than everything.
func TestGateRefusesWhenTheOptInNamesNoMethods(t *testing.T) {
	g := newGate(t)
	g.store.mutate, g.store.methods = true, nil
	v := g.check("http", `{"url":"https://api.example.com/x","method":"POST"}`)
	if v.res.Code != TargetMutatingNotAllowed {
		t.Fatalf("code = %q (%s), want %s", v.res.Code, v.res.Reason, TargetMutatingNotAllowed)
	}
	if !strings.Contains(v.res.Reason, "without naming any method") {
		t.Fatalf("the refusal does not say the list was empty: %q", v.res.Reason)
	}
}

// Reads are untouched: the opt-in is about verbs that change state.
func TestGateLetsReadsThrough(t *testing.T) {
	g := newGate(t)
	v := g.check("http", `{"url":"https://api.example.com/x","method":"GET"}`)
	if v.res.Code == TargetMutatingNotAllowed {
		t.Fatalf("GET was refused as mutating: %s", v.res.Reason)
	}
	// A tool that names no method is a read too.
	if got := declaredMethod("WebFetch", []byte(`{"url":"https://api.example.com/x"}`)); got != "GET" {
		t.Fatalf("a call with no method reads as %q, want GET", got)
	}
}

// A policy that cannot be read refuses the call: fail-closed.
func TestGateRefusesWhenTheMutatingPolicyCannotBeRead(t *testing.T) {
	g := newGate(t)
	g.store.fail["MutatingPolicy"] = errors.New("database is down")
	v := g.check("http", `{"url":"https://api.example.com/x","method":"POST"}`)
	if v.res.Code != TargetGateUnavailable {
		t.Fatalf("code = %q (%s), want %s", v.res.Code, v.res.Reason, TargetGateUnavailable)
	}
}

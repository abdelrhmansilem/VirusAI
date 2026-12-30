package intercept

import (
	"errors"
	"strings"
	"testing"
)

// 024 T050b: the exact-endpoint layer inside the gate. A profile narrows what the
// host gate already allowed, and a profile that does not load refuses the call
// rather than being ignored.

func TestGateRefusesAnEndpointOffTheProfile(t *testing.T) {
	g := newGate(t)
	g.store.exact = []string{"https://api.example.com/v1/orders"}

	v := g.fetch("https://api.example.com/v1/orderz")
	if v.res.Code != TargetOutOfScope {
		t.Fatalf("code = %q (%s), want %s", v.res.Code, v.res.Reason, TargetOutOfScope)
	}
	if !strings.Contains(v.res.Reason, "exact endpoints") {
		t.Fatalf("the refusal does not say the engagement is scoped to endpoints: %q", v.res.Reason)
	}
	if !strings.Contains(v.res.Reason, "path") {
		t.Fatalf("the refusal does not name the part that differs: %q", v.res.Reason)
	}
}

func TestGateLetsTheScopedEndpointThrough(t *testing.T) {
	g := newGate(t)
	g.store.exact = []string{"https://api.example.com/v1/orders"}

	v := g.fetch("https://api.example.com/v1/orders")
	if v.res.Code == TargetOutOfScope {
		t.Fatalf("the scoped endpoint was refused by the endpoint layer: %s", v.res.Reason)
	}
}

// No profile means the engagement did not opt in: the same URL that is refused
// with a profile is not refused by this layer without one.
func TestGateWithoutAProfileIsUnchanged(t *testing.T) {
	g := newGate(t)
	v := g.fetch("https://api.example.com/v1/orderz")
	if v.res.Code == TargetOutOfScope {
		t.Fatalf("a gate with no exact-endpoint profile refused on the endpoint layer: %s", v.res.Reason)
	}
}

// A profile that does not load blocks the call: fail-closed, never ignored.
func TestGateRefusesWhenTheProfileDoesNotLoad(t *testing.T) {
	g := newGate(t)
	g.store.exact = []string{"https://api.example.com/v1/orders", "not-a-url"}

	v := g.fetch("https://api.example.com/v1/orders")
	if v.res.Code != TargetGateUnavailable {
		t.Fatalf("code = %q (%s), want %s", v.res.Code, v.res.Reason, TargetGateUnavailable)
	}
	if !strings.Contains(v.res.Reason, "did not load") {
		t.Fatalf("the refusal does not say the profile failed to load: %q", v.res.Reason)
	}
}

// A profile that cannot be read at all is also a refusal, not a pass.
func TestGateRefusesWhenTheProfileCannotBeRead(t *testing.T) {
	g := newGate(t)
	g.store.fail["ExactEndpoints"] = errors.New("database is down")

	v := g.fetch("https://api.example.com/v1/orders")
	if v.res.Code != TargetGateUnavailable {
		t.Fatalf("code = %q (%s), want %s", v.res.Code, v.res.Reason, TargetGateUnavailable)
	}
}

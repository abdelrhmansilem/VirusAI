package intercept

// 024 T072 / FR-010, FR-011: the scope matrix in one place.
//
// Each layer has its own test (T050b for the exact-endpoint profile, T051/T051b
// for the mutating opt-in), and they are all true at once only if they compose.
// This is the matrix an engagement actually sees: the four scope states, plus the
// mutating verb, asked of the same gate with the same call.
//
// The four states are the ones User Story 5 names:
//
//	1. no profile          - the host gate decides, and nothing else changes
//	2. profile, exact match - allowed
//	3. profile, one part differs - refused as out of scope
//	4. profile does not load - the whole scope is rejected, fail-closed

import (
	"strings"
	"testing"
)

func TestScopeMatrix(t *testing.T) {
	const allowed = "https://api.example.com/v1/orders?id=7"

	cases := []struct {
		name     string
		exact    []string
		url      string
		wantCode string
		wantIn   string // a phrase the refusal must carry
	}{
		{
			name: "no profile, the host gate decides",
			url:  "https://api.example.com/v1/orderz",
		},
		{
			name:  "profile, exact match",
			exact: []string{allowed},
			url:   allowed,
		},
		{
			// One character: /orders -> /orderz. The host gate is happy, the
			// endpoint layer is not, and that is the point of the layer.
			name:     "profile, path differs by one character",
			exact:    []string{allowed},
			url:      "https://api.example.com/v1/orderz?id=7",
			wantCode: TargetOutOfScope,
			wantIn:   "exact endpoints",
		},
		{
			name:     "profile, query differs",
			exact:    []string{allowed},
			url:      "https://api.example.com/v1/orders?id=8",
			wantCode: TargetOutOfScope,
			wantIn:   "query",
		},
		{
			name:     "profile, scheme differs",
			exact:    []string{allowed},
			url:      "http://api.example.com/v1/orders?id=7",
			wantCode: TargetOutOfScope,
			wantIn:   "scheme",
		},
		{
			name:     "profile, port differs",
			exact:    []string{allowed},
			url:      "https://api.example.com:8443/v1/orders?id=7",
			wantCode: TargetOutOfScope,
			wantIn:   "port",
		},
		{
			// Fail-closed: a rule that does not parse rejects the whole scope, so
			// even the endpoint that does parse is refused rather than allowed.
			name:     "profile does not load",
			exact:    []string{allowed, "ftp://nope"},
			url:      allowed,
			wantCode: TargetGateUnavailable,
			wantIn:   "did not load",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			g := newGate(t)
			g.store.exact = tc.exact
			// A public address, so the case is decided by scope and not by a
			// lookup that cannot answer, and a pin, so an allowed call is allowed
			// rather than waiting for an approval this matrix is not about.
			g.res.set("api.example.com", "203.0.113.7")
			if tc.wantCode == "" {
				if pin := g.store.approve(g.requests("pin", g.fetch(tc.url))); pin.Version != 1 {
					t.Fatalf("pin = %+v, want version 1", pin)
				}
			}
			v := g.fetch(tc.url)
			if tc.wantCode == "" {
				g.passes(tc.url, v)
				return
			}
			if v.res.Code != tc.wantCode {
				t.Fatalf("code = %q (%s), want %s", v.res.Code, v.res.Reason, tc.wantCode)
			}
			if !strings.Contains(v.res.Reason, tc.wantIn) {
				t.Fatalf("the refusal does not name %q: %q", tc.wantIn, v.res.Reason)
			}
		})
	}
}

// The mutating verb is its own axis: it is refused whatever the endpoint profile
// says, and it is refused before any lookup, so an engagement scoped to the exact
// endpoint still cannot POST to it without the opt-in.
func TestScopeMatrixMutating(t *testing.T) {
	const allowed = "https://api.example.com/v1/orders"
	post := `{"url":"` + allowed + `","method":"POST"}`

	t.Run("no opt-in, scoped to the endpoint", func(t *testing.T) {
		g := newGate(t)
		g.store.exact = []string{allowed}
		v := g.check("http", post)
		if v.res.Code != TargetMutatingNotAllowed {
			t.Fatalf("code = %q (%s), want %s", v.res.Code, v.res.Reason, TargetMutatingNotAllowed)
		}
		if !strings.Contains(v.res.Reason, "POST") || !strings.Contains(v.res.Reason, "allow_mutating_probes") {
			t.Fatalf("the refusal does not name the method and the flag: %q", v.res.Reason)
		}
		if strings.Contains(v.res.Reason, "exact endpoints") {
			t.Fatalf("the mutating refusal reads like an endpoint refusal: %q", v.res.Reason)
		}
	})

	t.Run("opt-in that does not cover the method", func(t *testing.T) {
		g := newGate(t)
		g.store.exact = []string{allowed}
		g.store.mutate, g.store.methods = true, []string{"PATCH"}
		v := g.check("http", post)
		if v.res.Code != TargetMutatingNotAllowed {
			t.Fatalf("code = %q (%s), want %s", v.res.Code, v.res.Reason, TargetMutatingNotAllowed)
		}
		if !strings.Contains(v.res.Reason, "allowed only PATCH") {
			t.Fatalf("the refusal does not say what the opt-in covers: %q", v.res.Reason)
		}
	})

	// The order of the layers, which is the point of putting them in one matrix:
	// the profile is asked before the opt-in, so an off-profile mutating request is
	// refused as a scope refusal and never staged. A staged probe that could never
	// be released would teach an operator to ignore the staged list.
	t.Run("opt-in, endpoint off the profile", func(t *testing.T) {
		g := newGate(t)
		g.store.exact = []string{allowed}
		g.store.mutate, g.store.methods = true, []string{"POST"}
		v := g.check("http", `{"url":"https://api.example.com/v1/orderz","method":"POST"}`)
		if v.res.Code != TargetOutOfScope {
			t.Fatalf("code = %q (%s), want %s (refused, not staged)", v.res.Code, v.res.Reason, TargetOutOfScope)
		}
		if !strings.Contains(v.res.Reason, "exact endpoints") {
			t.Fatalf("the refusal is not the endpoint layer's: %q", v.res.Reason)
		}
		if len(g.store.staged) != 0 {
			t.Fatalf("%d staged probes, want none: an off-profile request must not be staged", len(g.store.staged))
		}
	})

	// The other side of the same order: on the profile, with the opt-in, the same
	// verb is staged. Two different answers, each with its own reason.
	t.Run("opt-in, endpoint on the profile", func(t *testing.T) {
		g := newGate(t)
		g.store.exact = []string{allowed}
		g.store.mutate, g.store.methods = true, []string{"POST"}
		v := g.check("http", `{"url":"`+allowed+`","method":"POST"}`)
		if v.res.Code != TargetMutatingStaged {
			t.Fatalf("code = %q (%s), want %s", v.res.Code, v.res.Reason, TargetMutatingStaged)
		}
		if len(g.store.staged) != 1 {
			t.Fatalf("%d staged probes, want 1", len(g.store.staged))
		}
	})
}

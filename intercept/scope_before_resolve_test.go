package intercept

// 024 FR-010: a name nobody authorized is not resolved. The critic found the gate
// doing the opposite in merged code: resolution ran before any scope answer, so a
// call to a host the engagement could never reach still cost a DNS query for its
// name - traffic to a name nobody authorized, leaked to the resolver, and a way for
// a run to learn whether that name resolves.
//
// Where the line falls is decided by what a lookup could still achieve. On a task
// that declares no scope, nothing can ever authorize the target, so the refusal
// comes first and no lookup happens. On a task that does declare a scope, an
// unadmitted host is still resolved, because that is how a new target becomes
// approvable at all: the request a human reads carries the addresses it resolved
// (TestPinnedDialIPLiteralPin expects an approval request, not a refusal, for
// exactly that case). Both halves are pinned here so neither drifts.

import (
	"strings"
	"testing"

	"github.com/abdelrhmansilem/virusai/db"
)

// A scope-less task refuses before any lookup, and the resolver is never asked.
func TestScopeLessTaskRefusesBeforeResolution(t *testing.T) {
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
	if len(g.store.logged) == 0 {
		t.Fatal("the refusal was not recorded")
	}
}

// The same name on a task that declares a scope is resolved, because the approval
// request is what a human decides on and it carries the addresses. This is not the
// leak above: a scoped engagement can reach the target through an approval, so the
// lookup is the step that makes the decision possible.
func TestOffScopeNameOnAScopedTaskIsResolvedToAsk(t *testing.T) {
	g := newGate(t)
	g.res.set("unlisted.example.com", "203.0.113.9")

	req := g.requests("off-scope name", g.fetch("https://unlisted.example.com/"))
	if req.Reason != "no_pin" || len(req.ResolvedIPs) != 1 {
		t.Fatalf("request = %+v, want a no_pin request carrying the resolved address", req)
	}
	if n := g.res.total(); n == 0 {
		t.Fatal("the name was not resolved, so no approval request could name an address")
	}
}

// A scope-less task still reaches an exempted host: the exemption is the
// authorization, and it is keyed on the host, so it costs no lookup.
func TestScopeLessTaskStillReachesAnExemptedHost(t *testing.T) {
	g := newGate(t)
	g.store.empty = true
	g.store.exempt = []db.TargetExemption{{Host: "pkg.example", Port: 443}}
	g.res.set("pkg.example", "203.0.113.5")

	if v := g.fetch("https://pkg.example/"); v.res.Code != "" {
		t.Fatalf("an exempted host on a scope-less task was refused: %s", v.res.Reason)
	}
}

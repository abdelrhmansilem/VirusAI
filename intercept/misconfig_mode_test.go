package intercept

import (
	"errors"
	"strings"
	"testing"

	"github.com/abdelrhmansilem/virusai/db"
)

// 024 T052 / FR-012: in misconfig mode the gate refuses every declared target, so
// the run makes zero outbound requests, and the refusal says whether there is any
// cached evidence to work from.

func TestGateRefusesEveryTargetInMisconfigMode(t *testing.T) {
	g := newGate(t)
	g.store.mode = db.HuntingMisconfigCached

	for _, call := range []struct{ tool, input string }{
		{"WebFetch", `{"url":"https://api.example.com/x"}`},
		{"http", `{"url":"https://api.example.com/x","method":"GET"}`},
		{"Bash", `{"command":"curl https://api.example.com/x"}`},
	} {
		v := g.check(call.tool, call.input)
		if v.res.Code != TargetCachedOnly {
			t.Fatalf("%s: code = %q (%s), want %s", call.tool, v.res.Code, v.res.Reason, TargetCachedOnly)
		}
		if !strings.Contains(v.res.Reason, "no outbound request") {
			t.Fatalf("%s: the refusal does not say no request is made: %q", call.tool, v.res.Reason)
		}
		if len(v.reqs) != 0 {
			t.Fatalf("%s: an approval request was raised in misconfig mode", call.tool)
		}
	}
}

// An engagement with no cached evidence says so, in those words: "nothing to
// analyse" and "we looked and found nothing" are different results.
func TestGateReportsNoCachedEvidence(t *testing.T) {
	g := newGate(t)
	g.store.mode, g.store.cached = db.HuntingMisconfigCached, 0
	v := g.fetch("https://api.example.com/x")
	if v.res.Code != TargetCachedOnly {
		t.Fatalf("code = %q (%s)", v.res.Code, v.res.Reason)
	}
	if !strings.Contains(v.res.Reason, "no cached evidence") {
		t.Fatalf("the refusal does not report the empty cache: %q", v.res.Reason)
	}

	// With evidence, the refusal points at it instead of claiming an empty cache.
	g.store.cached = 12
	v = g.fetch("https://api.example.com/x")
	if !strings.Contains(v.res.Reason, "12 cached evidence") {
		t.Fatalf("the refusal does not name the cached evidence: %q", v.res.Reason)
	}
	if strings.Contains(v.res.Reason, "no cached evidence") {
		t.Fatalf("a non-empty cache was reported as empty: %q", v.res.Reason)
	}
}

// Live mode is untouched.
func TestGateLiveModeStillReachesTargets(t *testing.T) {
	g := newGate(t)
	g.store.mode = db.HuntingLive
	v := g.fetch("https://api.example.com/x")
	if v.res.Code == TargetCachedOnly {
		t.Fatalf("live mode refused a target as cached-only: %s", v.res.Reason)
	}
}

// A mode that cannot be read refuses the call.
func TestGateRefusesWhenTheHuntingModeCannotBeRead(t *testing.T) {
	g := newGate(t)
	g.store.fail["HuntingPolicy"] = errors.New("database is down")
	v := g.fetch("https://api.example.com/x")
	if v.res.Code != TargetGateUnavailable {
		t.Fatalf("code = %q (%s), want %s", v.res.Code, v.res.Reason, TargetGateUnavailable)
	}
}

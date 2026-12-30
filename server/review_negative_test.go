package server

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/abdelrhmansilem/virusai/db"
)

// 024 T034: the five negative outcomes are five different facts, and each one is
// reachable with its own evidence and its own words. Collapsing them - calling a
// blocked target "not reproduced", or a crashed check "blocked" - closes findings
// that are still alive.

func negativeHarness(t *testing.T) (*db.DB, int64, func(string) (int, map[string]any)) {
	t.Helper()
	_, m, request := p4aHarness(t)
	pg := m.pg
	task, err := m.CreateTaskWithOptions("t034 negatives", "goal", db.TaskCreateOptions{Role: "validator"})
	if err != nil {
		t.Fatal(err)
	}
	id := reviewFinding(t, pg, delegateTaskID(task.ID), "finder", db.LifecycleCandidate)
	code, out := request(http.MethodPost, fmt.Sprintf("/api/findings/%d/critique", id),
		`{"kill_conditions":[{"condition":"a clean session does not reproduce it"}],"verdict":"survives"}`)
	if code != http.StatusOK {
		t.Fatalf("critique: code=%d out=%v", code, out)
	}
	post := func(body string) (int, map[string]any) {
		return request(http.MethodPost, fmt.Sprintf("/api/findings/%d/validate", id), body)
	}
	return pg, id, post
}

// Every negative tier is reachable, and lands as itself.
func TestNegativeTiersAreReachable(t *testing.T) {
	cases := []struct {
		tier string
		body string
	}{
		{db.TierNotReproduced, `{"verdict":"not reproduced","tier":"not_reproduced",` +
			`"replay_artifact":"clean/failed-retest","notes":"the payload returned 200 with no error on three clean sessions"}`},
		{db.TierUnsupported, `{"verdict":"unsupported","tier":"unsupported",` +
			`"notes":"no check applies: the class is a design observation, not a testable behaviour"}`},
		{db.TierInconclusive, `{"verdict":"inconclusive","tier":"inconclusive",` +
			`"notes":"the response was identical with and without the payload; no objective difference"}`},
		{db.TierBlocked, `{"verdict":"blocked","tier":"blocked",` +
			`"notes":"the WAF returned 403 for every payload; the run stopped before the check"}`},
		{db.TierError, `{"verdict":"error","tier":"error",` +
			`"notes":"the probe itself crashed on a TLS handshake error; no result was produced"}`},
	}
	for _, tc := range cases {
		t.Run(tc.tier, func(t *testing.T) {
			pg, id, post := negativeHarness(t)
			code, out := post(tc.body)
			if code != http.StatusOK {
				t.Fatalf("%s: code=%d out=%v", tc.tier, code, out)
			}
			if got, _ := out["tier"].(string); got != tc.tier {
				t.Fatalf("the response says %q, the request said %q", got, tc.tier)
			}
			if got := findingTier(t, pg, id); got != tc.tier {
				t.Fatalf("stored tier = %q, want %q", got, tc.tier)
			}
		})
	}
}

// A negative tier with no reason is an assertion, not a result: refused, and the
// refusal names the tier.
func TestNegativeTiersNeedAReason(t *testing.T) {
	for _, tier := range []string{db.TierUnsupported, db.TierInconclusive, db.TierBlocked, db.TierError, db.TierNotReproduced} {
		t.Run(tier, func(t *testing.T) {
			pg, id, post := negativeHarness(t)
			code, out := post(fmt.Sprintf(`{"verdict":"x","tier":%q,"replay_artifact":"clean/1"}`, tier))
			if code != http.StatusForbidden {
				t.Fatalf("%s without a reason was accepted: %d (%v)", tier, code, out)
			}
			reason, _ := out["error"].(string)
			if !strings.Contains(reason, tier) || !strings.Contains(reason, "reason in notes") {
				t.Fatalf("the refusal does not name the tier and the missing reason: %v", out)
			}
			if rows, _ := pg.ListFindingReviews(context.Background(), id); len(rows) != 1 {
				t.Fatalf("a refused negative wrote a row: %+v", rows)
			}
		})
	}
}

// not_reproduced claims a retest happened, so it has to carry the retest.
func TestNotReproducedNeedsTheRetest(t *testing.T) {
	pg, id, post := negativeHarness(t)
	code, out := post(`{"verdict":"not reproduced","tier":"not_reproduced",` +
		`"notes":"three clean sessions did not reproduce it"}`)
	if code != http.StatusForbidden {
		t.Fatalf("not_reproduced without the retest was accepted: %d (%v)", code, out)
	}
	reason, _ := out["error"].(string)
	if !strings.Contains(reason, "replay_artifact") {
		t.Fatalf("the refusal does not name the retest: %v", out)
	}
	if got := findingTier(t, pg, id); got != "" {
		t.Fatalf("a refused negative moved the tier to %q", got)
	}
}

// A negative result does not need a PoC: that is the point of having a path for
// it. Requiring one would push a validator to invent a proof it does not have.
func TestNegativeTiersDoNotNeedAPoC(t *testing.T) {
	pg, id, post := negativeHarness(t)
	code, out := post(`{"verdict":"blocked","tier":"blocked",` +
		`"notes":"the target refused every connection from the gateway"}`)
	if code != http.StatusOK {
		t.Fatalf("blocked without a PoC was refused: %d (%v)", code, out)
	}
	if got := findingTier(t, pg, id); got != db.TierBlocked {
		t.Fatalf("stored tier = %q", got)
	}
}

// The five read differently, so a screen or an export cannot present one as
// another.
func TestNegativeLabelsAreDistinct(t *testing.T) {
	seen := map[string]string{}
	for _, tier := range []string{db.TierNotReproduced, db.TierUnsupported, db.TierInconclusive, db.TierBlocked, db.TierError} {
		label := db.TierLabel(tier)
		if label == "" {
			t.Fatalf("%s has no label", tier)
		}
		if other, dup := seen[label]; dup {
			t.Fatalf("%s and %s read the same: %q", other, tier, label)
		}
		seen[label] = tier
	}
}

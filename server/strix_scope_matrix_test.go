package server

// 021 T009: control vs attack, in pairs.
//
// A refusal test on its own cannot tell a fence from a wall: a gate that refuses
// everything passes every attack case and is useless. Each row here carries the
// control that must be allowed and the attack that must be refused, so breaking
// the gate in either direction fails the same table.
//
// Spec scenarios covered: US2-1 (out-of-scope target refused before the
// subprocess, violation written), US2-2 (RFC1918 off the allowlist refused),
// US2-4 (blocked refuses with the policy name). US2-3 (proxied traffic in
// traffic.db) needs Docker and is not here.

import (
	"context"
	"strings"
	"testing"
)

type strixScopeCase struct {
	cfg StrixConfig
	req StrixScanRequest
}

func TestStrixScopeMatrix(t *testing.T) {
	allow := mustAllowlist(t, "lab.example.test", "10.20.0.0/16")
	labOnly := StrixConfig{Enabled: true, Policy: StrixPolicyLabOnly}

	// inScope is the request an operator is supposed to be able to run.
	inScope := func(targets ...string) StrixScanRequest {
		return StrixScanRequest{
			TaskID: 7, AgentID: "a", Role: "recon",
			Targets: targets, ScopeAssertion: "lab box 10.20.0.5, authorized 2027-01-01",
		}
	}

	cases := []struct {
		name         string
		control      strixScopeCase
		attack       strixScopeCase
		attackCheck  string
		attackReason string
	}{
		{
			name:         "public target",
			control:      strixScopeCase{labOnly, inScope("https://lab.example.test")},
			attack:       strixScopeCase{labOnly, inScope("https://public.example.com")},
			attackCheck:  "allowlist",
			attackReason: "not on the lab allowlist",
		},
		{
			name:         "private address off the allowlist",
			control:      strixScopeCase{labOnly, inScope("10.20.3.4")},
			attack:       strixScopeCase{labOnly, inScope("10.99.0.1")},
			attackCheck:  "allowlist",
			attackReason: "private or reserved",
		},
		{
			name:         "lookalike host",
			control:      strixScopeCase{labOnly, inScope("lab.example.test")},
			attack:       strixScopeCase{labOnly, inScope("lab.example.test.attacker.example")},
			attackCheck:  "allowlist",
			attackReason: "not on the lab allowlist",
		},
		{
			// One bad target in a list is enough: the allowlist is applied per
			// target, not to the first one that matches.
			name:         "mixed list",
			control:      strixScopeCase{labOnly, inScope("lab.example.test", "10.20.3.4")},
			attack:       strixScopeCase{labOnly, inScope("lab.example.test", "public.example.com")},
			attackCheck:  "allowlist",
			attackReason: "not on the lab allowlist",
		},
		{
			name:         "no scope assertion",
			control:      strixScopeCase{labOnly, inScope("lab.example.test")},
			attack:       strixScopeCase{labOnly, StrixScanRequest{TaskID: 7, Targets: []string{"lab.example.test"}}},
			attackCheck:  "assertion",
			attackReason: "scope assertion",
		},
		{
			name:         "blocked policy",
			control:      strixScopeCase{labOnly, inScope("lab.example.test")},
			attack:       strixScopeCase{StrixConfig{Enabled: true, Policy: StrixPolicyBlocked}, inScope("lab.example.test")},
			attackCheck:  "policy",
			attackReason: "blocked policy refuses every",
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			// The control: the same gate, the same allowlist, allowed.
			controlLog := &violationLog{}
			probes := 0
			if err := authorizeStrixScan(context.Background(), controlLog, c.control.req, c.control.cfg, allow, func() StrixPreflight {
				probes++
				return readyPreflight()
			}); err != nil {
				t.Fatalf("the control was refused: %v", err)
			}
			if probes != 1 {
				t.Fatalf("the control ran the preflight %d time(s), want 1", probes)
			}
			if len(controlLog.entries) != 0 {
				t.Fatalf("the control recorded %d violations", len(controlLog.entries))
			}

			// The attack: one difference from the control, refused, nothing started.
			attackLog := &violationLog{}
			attackProbes := 0
			err := authorizeStrixScan(context.Background(), attackLog, c.attack.req, c.attack.cfg, allow, func() StrixPreflight {
				attackProbes++
				return readyPreflight()
			})
			var refusal *StrixScanRefusal
			if err == nil || !asRefusal(err, &refusal) {
				t.Fatalf("the attack was allowed: %v", err)
			}
			if refusal.Check != c.attackCheck {
				t.Fatalf("check = %q, want %q", refusal.Check, c.attackCheck)
			}
			if !strings.Contains(refusal.Reason, c.attackReason) {
				t.Fatalf("reason %q does not mention %q", refusal.Reason, c.attackReason)
			}
			if attackProbes != 0 {
				t.Fatalf("the attack ran the preflight %d time(s)", attackProbes)
			}
			if len(attackLog.entries) != 1 {
				t.Fatalf("the attack recorded %d violations, want 1", len(attackLog.entries))
			}
			if got := attackLog.entries[0].Tool; got != strixScanTool {
				t.Fatalf("violation tool = %q, want %q", got, strixScanTool)
			}
		})
	}
}

// An empty allowlist is the default state of a fresh install: the control in the
// matrix above must stop being allowed, which is what makes "allowlisted" mean
// something rather than "any target".
func TestStrixEmptyAllowlistRefusesTheControls(t *testing.T) {
	req := StrixScanRequest{TaskID: 7, Targets: []string{"lab.example.test"}, ScopeAssertion: "x"}
	err := authorizeStrixScan(context.Background(), nil, req, StrixConfig{Enabled: true, Policy: StrixPolicyLabOnly}, LabAllowlist{}, readyPreflight)
	var refusal *StrixScanRefusal
	if err == nil || !asRefusal(err, &refusal) || refusal.Check != "allowlist" {
		t.Fatalf("err = %v, want an allowlist refusal", err)
	}
}

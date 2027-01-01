package server

// 021 T008: `blocked` refuses every bridge tool, not only a scan start. The
// matrix runs all five tools through every policy, because the failure this
// guards against is one tool that forgot to ask.

import (
	"context"
	"strings"
	"testing"
)

func TestStrixPolicyRefusesEveryTool(t *testing.T) {
	policies := []struct {
		name      string
		cfg       StrixConfig
		wantCheck string
		wantInMsg string
	}{
		{"blocked", StrixConfig{Enabled: true, Policy: StrixPolicyBlocked}, "policy", "refuses every bridge call"},
		{"proxied", StrixConfig{Enabled: true, Policy: StrixPolicyProxied}, "policy", "not implemented yet"},
		{"disabled", StrixConfig{Policy: StrixPolicyLabOnly}, "enabled", "off"},
	}

	for _, p := range policies {
		for _, tool := range strixToolNames {
			t.Run(p.name+"/"+tool, func(t *testing.T) {
				log := &violationLog{}
				_, err := authorizeStrixTool(context.Background(), log, p.cfg, strixCall{Tool: tool, TaskID: 7, AgentID: "a", Role: "recon"})
				var refusal *StrixScanRefusal
				if err == nil || !asRefusal(err, &refusal) {
					t.Fatalf("%s under %s was allowed: %v", tool, p.name, err)
				}
				if refusal.Check != p.wantCheck {
					t.Fatalf("check = %q, want %q", refusal.Check, p.wantCheck)
				}
				if !strings.Contains(refusal.Reason, p.wantInMsg) {
					t.Fatalf("reason %q does not mention %q", refusal.Reason, p.wantInMsg)
				}
				// The row names the tool that was reached for, not a generic "strix".
				if len(log.entries) != 1 {
					t.Fatalf("%d violations recorded, want 1", len(log.entries))
				}
				if got, want := log.entries[0].Tool, "strix."+tool; got != want {
					t.Fatalf("violation tool = %q, want %q", got, want)
				}
			})
		}
	}
}

// lab-only is the policy that lets a call through: the gate must not be a wall,
// or the next person removes it.
func TestStrixPolicyLabOnlyAllowsEveryTool(t *testing.T) {
	for _, tool := range strixToolNames {
		t.Run(tool, func(t *testing.T) {
			log := &violationLog{}
			cfg, err := authorizeStrixTool(context.Background(), log, StrixConfig{Enabled: true, Policy: StrixPolicyLabOnly}, strixCall{Tool: tool, TaskID: 7})
			if err != nil {
				t.Fatalf("%s under lab-only was refused: %v", tool, err)
			}
			if cfg.Policy != StrixPolicyLabOnly || !cfg.Enabled {
				t.Fatalf("returned config = %+v, want the normalised lab-only one", cfg)
			}
			if len(log.entries) != 0 {
				t.Fatalf("an allowed call recorded %d violations", len(log.entries))
			}
		})
	}
}

// A name outside the five is refused even when everything else would allow it:
// FR-003 says exactly five tools, so a sixth is a defect, not a call to serve.
func TestStrixUnknownToolRefused(t *testing.T) {
	log := &violationLog{}
	_, err := authorizeStrixTool(context.Background(), log, StrixConfig{Enabled: true, Policy: StrixPolicyLabOnly}, strixCall{Tool: "scan_everything", TaskID: 7})
	var refusal *StrixScanRefusal
	if err == nil || !asRefusal(err, &refusal) || refusal.Check != "tool" {
		t.Fatalf("err = %v, want a tool refusal", err)
	}
	if len(log.entries) != 1 || log.entries[0].Tool != "strix.scan_everything" {
		t.Fatalf("violations = %+v", log.entries)
	}
}

// The empty policy is the default one, not a hole: an empty config with the
// capability on reads as lab-only.
func TestStrixEmptyPolicyIsLabOnly(t *testing.T) {
	cfg, err := authorizeStrixTool(context.Background(), nil, StrixConfig{Enabled: true}, strixCall{Tool: "scan_status", TaskID: 7})
	if err != nil {
		t.Fatalf("an empty policy was refused: %v", err)
	}
	if cfg.Policy != StrixPolicyLabOnly {
		t.Fatalf("policy = %q, want %q", cfg.Policy, StrixPolicyLabOnly)
	}
}

// An unknown policy string is a config error, not "blocked": a typo must not
// read as either allow or refuse for a reason nobody can see.
func TestStrixUnknownPolicyIsConfigError(t *testing.T) {
	log := &violationLog{}
	_, err := authorizeStrixTool(context.Background(), log, StrixConfig{Enabled: true, Policy: "block"}, strixCall{Tool: "findings", TaskID: 7})
	var refusal *StrixScanRefusal
	if err == nil || !asRefusal(err, &refusal) || refusal.Check != "config" {
		t.Fatalf("err = %v, want a config refusal", err)
	}
	if len(log.entries) != 1 {
		t.Fatalf("%d violations recorded, want 1", len(log.entries))
	}
}

// The scan gate keeps its own order after delegating: the shared checks come
// first, and a refused scan still never reaches the preflight.
func TestStrixScanUsesTheSharedPolicyGate(t *testing.T) {
	probes := 0
	err := authorizeStrixScan(context.Background(), nil, StrixScanRequest{TaskID: 7, Targets: []string{"lab.example.test"}, ScopeAssertion: "x"},
		StrixConfig{Enabled: true, Policy: StrixPolicyBlocked}, LabAllowlist{}, func() StrixPreflight {
			probes++
			return readyPreflight()
		})
	var refusal *StrixScanRefusal
	if err == nil || !asRefusal(err, &refusal) || refusal.Check != "policy" {
		t.Fatalf("err = %v, want a policy refusal", err)
	}
	if probes != 0 {
		t.Fatalf("a blocked scan ran the preflight %d time(s)", probes)
	}
}

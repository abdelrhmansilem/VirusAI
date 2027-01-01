package server

// 021 T007: what has to be true before a scan may start, and the proof that a
// refused scan starts nothing. The preflight is the only thing in the decision
// that spawns a process, so the tests count how often it is reached.

import (
	"context"
	"strings"
	"testing"

	"github.com/abdelrhmansilem/virusai/db"
)

type violationLog struct {
	entries []db.HuntViolation
}

func (v *violationLog) RecordHuntViolation(_ context.Context, e db.HuntViolation) error {
	v.entries = append(v.entries, e)
	return nil
}

func readyPreflight() StrixPreflight {
	return StrixPreflight{
		Config: StrixConfig{Enabled: true, Policy: StrixPolicyLabOnly},
		Docker: StrixCheck{Name: "docker", OK: true, Detail: "27.1.1"},
		Binary: StrixCheck{Name: "strix", OK: true, Detail: "strix 1.2.3"},
	}
}

func TestStrixScanRefusals(t *testing.T) {
	allow := mustAllowlist(t, "lab.example.test", "10.20.0.0/16")
	enabled := StrixConfig{Enabled: true, Policy: StrixPolicyLabOnly}
	req := StrixScanRequest{TaskID: 7, AgentID: "a", Role: "recon", Targets: []string{"https://lab.example.test"}, ScopeAssertion: "lab box, authorized"}

	cases := []struct {
		name      string
		cfg       StrixConfig
		req       StrixScanRequest
		check     string
		wantInMsg string
	}{
		{"off by default", StrixConfig{}, req, "enabled", "off"},
		{"blocked policy", StrixConfig{Enabled: true, Policy: StrixPolicyBlocked}, req, "policy", "blocked policy refuses every bridge call"},
		{"proxied is not built", StrixConfig{Enabled: true, Policy: StrixPolicyProxied}, req, "policy", "not implemented yet"},
		{"no targets", enabled, StrixScanRequest{TaskID: 7, ScopeAssertion: "x"}, "target", "at least one target"},
		{"no scope assertion", enabled, StrixScanRequest{TaskID: 7, Targets: []string{"lab.example.test"}}, "assertion", "scope assertion"},
		{"off the allowlist", enabled, StrixScanRequest{TaskID: 7, Targets: []string{"https://public.example.com"}, ScopeAssertion: "x"}, "allowlist", "not on the lab allowlist"},
		{"private off the allowlist", enabled, StrixScanRequest{TaskID: 7, Targets: []string{"10.99.0.1"}, ScopeAssertion: "x"}, "allowlist", "private or reserved"},
		{"unparseable target", enabled, StrixScanRequest{TaskID: 7, Targets: []string{"not a host"}, ScopeAssertion: "x"}, "target", "not valid in a host name"},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			log := &violationLog{}
			probes := 0
			err := authorizeStrixScan(context.Background(), log, c.req, c.cfg, allow, func() StrixPreflight {
				probes++
				return readyPreflight()
			})
			if err == nil {
				t.Fatal("the scan was authorized")
			}
			var refusal *StrixScanRefusal
			if !asRefusal(err, &refusal) {
				t.Fatalf("not a refusal: %v", err)
			}
			if refusal.Check != c.check {
				t.Fatalf("check = %q, want %q", refusal.Check, c.check)
			}
			if !strings.Contains(refusal.Reason, c.wantInMsg) {
				t.Fatalf("reason %q does not mention %q", refusal.Reason, c.wantInMsg)
			}
			// The refusal is recorded, once, under the capability that was reached for.
			if len(log.entries) != 1 {
				t.Fatalf("%d violations recorded, want 1", len(log.entries))
			}
			v := log.entries[0]
			if v.Tool != strixScanTool || v.TaskID != c.req.TaskID || !strings.HasPrefix(v.Stage, "strix:") {
				t.Fatalf("violation = %+v", v)
			}
			// And nothing was started: the preflight is the only process here.
			if probes != 0 {
				t.Fatalf("a refused scan ran the preflight %d time(s)", probes)
			}
		})
	}
}

func TestStrixScanAllowed(t *testing.T) {
	allow := mustAllowlist(t, "lab.example.test", "10.20.0.0/16")
	req := StrixScanRequest{TaskID: 7, AgentID: "a", Role: "recon",
		Targets: []string{"https://lab.example.test/app", "10.20.3.4:443"}, ScopeAssertion: "lab box, authorized"}
	log := &violationLog{}
	probes := 0
	err := authorizeStrixScan(context.Background(), log, req, StrixConfig{Enabled: true, Policy: StrixPolicyLabOnly}, allow, func() StrixPreflight {
		probes++
		return readyPreflight()
	})
	if err != nil {
		t.Fatalf("an allowlisted scan was refused: %v", err)
	}
	if probes != 1 {
		t.Fatalf("the preflight ran %d times, want 1", probes)
	}
	if len(log.entries) != 0 {
		t.Fatalf("an allowed scan recorded %d violations", len(log.entries))
	}
}

// The preflight's own refusal is recorded like any other: "docker is missing" is
// an answer the operator needs to see in the same place as the rest.
func TestStrixScanRefusedByPreflight(t *testing.T) {
	allow := mustAllowlist(t, "lab.example.test")
	req := StrixScanRequest{TaskID: 7, Targets: []string{"lab.example.test"}, ScopeAssertion: "x"}
	log := &violationLog{}
	err := authorizeStrixScan(context.Background(), log, req, StrixConfig{Enabled: true, Policy: StrixPolicyLabOnly}, allow, func() StrixPreflight {
		p := readyPreflight()
		p.Docker = StrixCheck{Name: "docker", Detail: "exec: \"docker\": executable file not found in $PATH"}
		p.DisabledReason = disabledReason(p)
		return p
	})
	var refusal *StrixScanRefusal
	if err == nil || !asRefusal(err, &refusal) || refusal.Check != "preflight" {
		t.Fatalf("err = %v", err)
	}
	if !strings.Contains(refusal.Reason, "docker") {
		t.Fatalf("the refusal does not name docker: %q", refusal.Reason)
	}
	if len(log.entries) != 1 || !strings.Contains(log.entries[0].Reason, "docker") {
		t.Fatalf("violations = %+v", log.entries)
	}
}

// A caller with no store still gets its refusal: a nil sink must not panic on
// the path that is supposed to be safe.
func TestStrixScanRefusalWithoutSink(t *testing.T) {
	if err := authorizeStrixScan(context.Background(), nil, StrixScanRequest{TaskID: 7}, StrixConfig{}, LabAllowlist{}, readyPreflight); err == nil {
		t.Fatal("the scan was authorized with the capability off")
	}
}

func asRefusal(err error, out **StrixScanRefusal) bool {
	for err != nil {
		if r, ok := err.(*StrixScanRefusal); ok {
			*out = r
			return true
		}
		u, ok := err.(interface{ Unwrap() error })
		if !ok {
			return false
		}
		err = u.Unwrap()
	}
	return false
}

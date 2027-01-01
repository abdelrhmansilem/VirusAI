package server

// 021 T004: the preflight is the thing that keeps an optional external scanner
// from becoming a hidden requirement. These tests drive every branch without
// Docker or the Strix binary installed, and they count the probes so "no
// subprocess started" is observed rather than asserted in prose.

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// fakeRunner answers each probe by name and records every call.
func fakeRunner(t *testing.T, answers map[string]struct {
	out string
	err error
}) (strixRunner, *[]string) {
	t.Helper()
	var calls []string
	return func(_ context.Context, name string, args ...string) (string, error) {
		calls = append(calls, name+" "+strings.Join(args, " "))
		a, ok := answers[name]
		if !ok {
			return "", errors.New("executable file not found in $PATH")
		}
		return a.out, a.err
	}, &calls
}

func TestDisabledReasonNamed(t *testing.T) {
	// Off by default: both probes pass, and the reason is still that the
	// operator has not enabled it (FR-001).
	run, _ := fakeRunner(t, map[string]struct {
		out string
		err error
	}{
		"docker": {"27.1.1", nil},
		"strix":  {"strix 1.2.3", nil},
	})
	p := preflightStrix(context.Background(), run, StrixConfig{})
	if p.Config.Enabled {
		t.Fatal("the external engine is enabled by default")
	}
	if p.Ready() {
		t.Fatal("ready while disabled")
	}
	if !strings.Contains(p.DisabledReason, "off") || !strings.Contains(p.DisabledReason, "FR-001") {
		t.Fatalf("the reason does not say the capability is off: %q", p.DisabledReason)
	}
	if err := p.Guard(); err == nil {
		t.Fatal("the guard allowed a scan while disabled")
	}

	// Enabled, Docker missing: the reason names Docker and carries its own words.
	run2, _ := fakeRunner(t, map[string]struct {
		out string
		err error
	}{"strix": {"strix 1.2.3", nil}})
	p2 := preflightStrix(context.Background(), run2, StrixConfig{Enabled: true})
	if p2.Docker.OK {
		t.Fatal("docker reported available when the probe failed")
	}
	if !p2.Binary.OK {
		t.Fatal("a missing docker hid a present strix binary")
	}
	if !strings.Contains(p2.DisabledReason, "docker:") || !strings.Contains(p2.DisabledReason, "executable file not found") {
		t.Fatalf("the reason does not name docker and its detail: %q", p2.DisabledReason)
	}

	// Enabled, Docker present, binary missing: now the reason names strix.
	run3, _ := fakeRunner(t, map[string]struct {
		out string
		err error
	}{"docker": {"27.1.1", nil}})
	p3 := preflightStrix(context.Background(), run3, StrixConfig{Enabled: true})
	if p3.Ready() {
		t.Fatal("ready without the strix binary")
	}
	if !strings.Contains(p3.DisabledReason, "strix:") {
		t.Fatalf("the reason does not name strix: %q", p3.DisabledReason)
	}
}

func TestNoDockerStartsEngine(t *testing.T) {
	// The guard is what a scan start must call first (FR-006); there is no scan
	// path yet, so this tests the rule rather than a wiring. With Docker missing
	// it must refuse, and the refusal must come before anything that could spawn
	// a process: the only exec path here is the runner, so its call count is the
	// proof that no subprocess was started for a scan.
	run, calls := fakeRunner(t, map[string]struct {
		out string
		err error
	}{"strix": {"strix 1.2.3", nil}})
	p := preflightStrix(context.Background(), run, StrixConfig{Enabled: true})
	probes := len(*calls)

	if err := p.Guard(); err == nil {
		t.Fatal("the guard allowed a scan without docker")
	}
	if len(*calls) != probes {
		t.Fatalf("the guard ran %d more commands; it must decide without starting anything", len(*calls)-probes)
	}
	// A probe is a version check, never a scan: nothing may be invoked with a
	// scan subcommand, whatever the state.
	for _, c := range *calls {
		if strings.Contains(c, "scan") || strings.Contains(c, "run") {
			t.Fatalf("the preflight invoked something scan-shaped: %q", c)
		}
	}
}

func TestStrixConfigDefaultsAndPolicy(t *testing.T) {
	// Defaults: off, lab-only, one concurrent scan, and no provider profile.
	cfg, err := StrixConfig{}.normalize()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Enabled || cfg.Policy != StrixPolicyLabOnly || cfg.MaxConcurrent != 1 || cfg.DockerPath != "docker" || cfg.BinaryPath != "strix" {
		t.Fatalf("defaults = %+v", cfg)
	}
	// An unknown policy is refused rather than silently becoming one of the three.
	if _, err := (StrixConfig{Policy: "allow-everything"}).normalize(); err == nil {
		t.Fatal("an unknown policy was accepted")
	}
	for _, policy := range []string{StrixPolicyLabOnly, StrixPolicyProxied, StrixPolicyBlocked} {
		if _, err := (StrixConfig{Policy: policy}).normalize(); err != nil {
			t.Fatalf("policy %q refused: %v", policy, err)
		}
	}
	// A zero concurrency becomes one: the bridge runs one scan at a time unless
	// the operator says otherwise (FR-007).
	if cfg, _ := (StrixConfig{MaxConcurrent: 0}).normalize(); cfg.MaxConcurrent != 1 {
		t.Fatalf("max_concurrent 0 -> %d", cfg.MaxConcurrent)
	}
	if cfg, _ := (StrixConfig{MaxConcurrent: 4}).normalize(); cfg.MaxConcurrent != 4 {
		t.Fatalf("max_concurrent 4 -> %d", cfg.MaxConcurrent)
	}
}

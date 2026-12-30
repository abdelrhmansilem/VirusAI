package headless

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/abdelrhmansilem/virusai/db"
)

func profile(format string) *db.LLMProfile {
	return &db.LLMProfile{ID: 7, Name: "lab model", Format: format, Model: "m", APIKey: "k"}
}

// TestKnownProfileFormatsPass covers the guard's first duty: every format the
// engine drives passes, including the empty column, which agent.ConfigFrom
// resolves to anthropic. A guard that refused the empty column would refuse a
// profile that works today.
func TestKnownProfileFormatsPass(t *testing.T) {
	for _, format := range []string{"anthropic", "openai", "openai-responses", "ollama", ""} {
		t.Run("format="+format, func(t *testing.T) {
			err := Preflight{Profile: profile(format), BudgetTokens: 1, BudgetTurns: 1, Timeout: time.Minute}.Check()
			if err != nil {
				t.Fatalf("format %q refused: %v", format, err)
			}
		})
	}
}

// TestUnsupportedProfileFormatRejected covers the guard's second duty: a format
// the engine does not drive is refused before the engine is built, with the
// profile and the format in the message so the operator knows what to replace.
// It stands in for the T005 name TestTextOnlyProfileRejected: the refusal is
// about a format that cannot run tools, not about a profile being text-only.
func TestUnsupportedProfileFormatRejected(t *testing.T) {
	p := profile("text-only")
	err := Preflight{Profile: p, BudgetTokens: 1, BudgetTurns: 1, Timeout: time.Minute}.Check()
	if err == nil {
		t.Fatal("a profile with an undrivable format passed preflight")
	}
	var setup *SetupError
	if !errors.As(err, &setup) {
		t.Fatalf("error is %T, want *SetupError: %v", err, err)
	}
	for _, want := range []string{"lab model", "text-only", "anthropic", "does not drive tool runs"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("message %q does not mention %q", err.Error(), want)
		}
	}
}

// TestPreflightRequiresBudgetAndTimeout covers FR-002's "no unlimited default":
// a zero token budget, a zero turn budget and a zero timeout are each refused,
// and each message names what is missing.
func TestPreflightRequiresBudgetAndTimeout(t *testing.T) {
	ok := Preflight{Profile: profile("anthropic"), BudgetTokens: 1000, BudgetTurns: 10, Timeout: time.Minute}
	if err := ok.Check(); err != nil {
		t.Fatalf("a complete preflight was refused: %v", err)
	}

	cases := []struct {
		name   string
		mutate func(*Preflight)
		want   string
	}{
		{"no profile", func(p *Preflight) { p.Profile = nil }, "no provider profile"},
		{"no token budget", func(p *Preflight) { p.BudgetTokens = 0 }, "token budget"},
		{"no turn budget", func(p *Preflight) { p.BudgetTurns = 0 }, "turn budget"},
		{"no timeout", func(p *Preflight) { p.Timeout = 0 }, "timeout"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := ok
			tc.mutate(&p)
			err := p.Check()
			if err == nil {
				t.Fatalf("%s passed preflight", tc.name)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("message %q does not mention %q", err.Error(), tc.want)
			}
			var setup *SetupError
			if !errors.As(err, &setup) {
				t.Fatalf("error is %T, want *SetupError: %v", err, err)
			}
		})
	}
}

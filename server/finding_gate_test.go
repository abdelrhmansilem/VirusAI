package server

import "testing"

// T011 + 023: the mode switch. Unset is shadow - a finding nobody judged cannot
// be told from one that held - and a typo falls back to shadow, never to enforce:
// a deployment variable must not start refusing findings.
func TestFindingGateMode(t *testing.T) {
	for _, tc := range []struct{ env, want string }{
		{"", "shadow"},
		{"off", "off"},
		{"shadow", "shadow"},
		{"enforce", "enforce"},
		{"ENFORCE", "enforce"},
		{" shadow ", "shadow"},
		{"yes-please", "shadow"},
	} {
		t.Setenv("VIRUSAI_FINDING_GATE", tc.env)
		if got := findingGateMode(); got != tc.want {
			t.Fatalf("VIRUSAI_FINDING_GATE=%q -> %q, want %q", tc.env, got, tc.want)
		}
	}
}

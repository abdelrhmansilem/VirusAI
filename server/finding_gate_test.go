package server

import "testing"

// T011: the mode switch, and a typo must not start refusing findings.
func TestFindingGateMode(t *testing.T) {
	for _, tc := range []struct{ env, want string }{
		{"", "off"},
		{"off", "off"},
		{"shadow", "shadow"},
		{"enforce", "enforce"},
		{"ENFORCE", "enforce"},
		{" shadow ", "shadow"},
		{"yes-please", "off"},
	} {
		t.Setenv("VIRUSAI_FINDING_GATE", tc.env)
		if got := findingGateMode(); got != tc.want {
			t.Fatalf("VIRUSAI_FINDING_GATE=%q -> %q, want %q", tc.env, got, tc.want)
		}
	}
}

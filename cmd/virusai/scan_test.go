package main

import (
	"io"
	"strings"
	"testing"
	"time"
)

// TestScanFlagsParse covers the accepted surface: every required value lands
// where the run expects it, and the defaults are the ones that do not weaken a
// check.
func TestScanFlagsParse(t *testing.T) {
	opts, err := parseScanFlags([]string{
		"--scope", "scope.yml",
		"--profile", "7",
		"--budget-tokens", "500000",
		"--budget-turns", "40",
		"--timeout", "30m",
		"--run-dir", "out",
		"--mode", "diff",
	}, io.Discard)
	if err != nil {
		t.Fatalf("parseScanFlags: %v", err)
	}
	if opts.ScopePath != "scope.yml" || opts.ProfileID != 7 || opts.BudgetTokens != 500000 ||
		opts.BudgetTurns != 40 || opts.Timeout != 30*time.Minute || opts.RunDir != "out" || opts.Mode != "diff" {
		t.Fatalf("parsed %+v", opts)
	}
	if opts.JSON {
		t.Fatal("JSON output is on by default; it should follow the terminal")
	}
}

// TestNoBypassFlag covers US3 scenario 2 and FR-007: a flag that would skip
// validation is not merely ignored, it is unknown. This is the test that has to
// fail first if someone ever adds one, which is why it names the flag it fears
// rather than looping over a list of known ones.
func TestNoBypassFlag(t *testing.T) {
	for _, flagName := range []string{
		"--skip-validation", "--no-validate", "--skip-scope", "--no-scope", "--skip-proof", "--trust-all",
	} {
		t.Run(flagName, func(t *testing.T) {
			_, err := parseScanFlags([]string{flagName}, io.Discard)
			if err == nil {
				t.Fatalf("%s was accepted", flagName)
			}
			if !strings.Contains(err.Error(), "not defined") {
				t.Fatalf("error %q does not say the flag is unknown", err)
			}
		})
	}
}

// TestScanFlagRefusals covers the values the command will not take: an unknown
// mode, a positional argument, and a flag it cannot parse.
func TestScanFlagRefusals(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want string
	}{
		{"unknown mode", []string{"--mode", "turbo"}, "unknown scan mode"},
		{"positional", []string{"target.example"}, "no positional arguments"},
		{"bad number", []string{"--budget-tokens", "lots"}, "invalid value"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := parseScanFlags(tc.args, io.Discard)
			if err == nil {
				t.Fatalf("parseScanFlags(%v) was accepted", tc.args)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error %q does not say %q", err, tc.want)
			}
		})
	}
}

package report

import (
	"strings"
	"testing"
)

// TestBaseScorePublishedVectors pins the implementation against base scores
// that are published for real CVEs, so a regression in the weight table, the
// scope formula or the rounding shows up as a wrong number rather than as a
// plausible one.
func TestBaseScorePublishedVectors(t *testing.T) {
	cases := []struct {
		name   string
		vector string
		score  float64
		rating string
	}{
		{"bluekeep", "CVSS:3.1/AV:N/AC:L/PR:N/UI:N/S:U/C:H/I:H/A:H", 9.8, "critical"},
		{"log4shell", "CVSS:3.1/AV:N/AC:L/PR:N/UI:N/S:C/C:H/I:H/A:H", 10.0, "critical"},
		{"heartbleed", "CVSS:3.1/AV:N/AC:L/PR:N/UI:N/S:U/C:H/I:N/A:N", 7.5, "high"},
		{"eternalblue", "CVSS:3.1/AV:N/AC:H/PR:N/UI:N/S:U/C:H/I:H/A:H", 8.1, "high"},
		{"local privesc", "CVSS:3.1/AV:L/AC:L/PR:L/UI:N/S:U/C:H/I:H/A:H", 7.8, "high"},
		{"idor read", "CVSS:3.1/AV:N/AC:L/PR:L/UI:N/S:U/C:H/I:N/A:N", 6.5, "medium"},
		{"reflected xss", "CVSS:3.1/AV:N/AC:L/PR:N/UI:R/S:C/C:L/I:L/A:N", 6.1, "medium"},
		{"availability only", "CVSS:3.1/AV:N/AC:L/PR:N/UI:N/S:U/C:N/I:N/A:H", 7.5, "high"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			score, rating, canonical, err := ScoreVector(tc.vector)
			if err != nil {
				t.Fatalf("ScoreVector(%s): %v", tc.vector, err)
			}
			if score != tc.score {
				t.Fatalf("score = %v, want %v (vector %s)", score, tc.score, tc.vector)
			}
			if rating != tc.rating {
				t.Fatalf("rating = %q, want %q", rating, tc.rating)
			}
			if canonical != tc.vector {
				t.Fatalf("canonical vector = %q, want %q", canonical, tc.vector)
			}
		})
	}
}

// TestZeroImpactIsZero covers the specification's rule that a finding which
// affects nothing has no score, whatever its exploitability.
func TestZeroImpactIsZero(t *testing.T) {
	score, rating, err := BaseScore(CVSSMetrics{AV: "N", AC: "L", PR: "N", UI: "N", S: "U", C: "N", I: "N", A: "N"})
	if err != nil {
		t.Fatalf("BaseScore: %v", err)
	}
	if score != 0 {
		t.Fatalf("score = %v, want 0", score)
	}
	if rating != "none" {
		t.Fatalf("rating = %q, want none", rating)
	}
	if got := FormatScore(score); got != "0.0" {
		t.Fatalf("FormatScore(0) = %q, want 0.0", got)
	}
}

// TestScopeChangeScoresHigher covers the changed-scope branch: with the same
// metrics, S:C must never score below S:U, and it uses the 1.08 multiplier.
func TestScopeChangeScoresHigher(t *testing.T) {
	unchanged := CVSSMetrics{AV: "N", AC: "L", PR: "L", UI: "N", S: "U", C: "L", I: "L", A: "N"}
	changed := unchanged
	changed.S = "C"
	uScore, _, err := BaseScore(unchanged)
	if err != nil {
		t.Fatalf("BaseScore S:U: %v", err)
	}
	cScore, _, err := BaseScore(changed)
	if err != nil {
		t.Fatalf("BaseScore S:C: %v", err)
	}
	if cScore <= uScore {
		t.Fatalf("S:C score %v is not above S:U score %v", cScore, uScore)
	}
}

// TestValidateNamesTheMetricAndItsValues is the error shape the report tool
// hands back to the model: the metric that failed and what it accepts.
func TestValidateNamesTheMetricAndItsValues(t *testing.T) {
	bad := CVSSMetrics{AV: "X", AC: "L", PR: "N", UI: "N", S: "U", C: "H", I: "H", A: "H"}
	err := bad.Validate()
	if err == nil {
		t.Fatal("Validate accepted AV:X")
	}
	msg := err.Error()
	if !strings.Contains(msg, "AV") || !strings.Contains(msg, "N, A, L, P") {
		t.Fatalf("error %q does not name the metric and its allowed values", msg)
	}
	if _, _, err := BaseScore(bad); err == nil {
		t.Fatal("BaseScore accepted an invalid metric set")
	}
	missing := CVSSMetrics{AV: "N", AC: "L", PR: "N", UI: "N", S: "U", C: "H", I: "H"}
	if err := missing.Validate(); err == nil || !strings.Contains(err.Error(), "A") {
		t.Fatalf("Validate did not report the missing metric: %v", err)
	}
}

// TestParseVectorRejections covers the malformed vectors a model actually
// sends, including the 3.0 prefix, which must not be scored with the 3.1 table.
func TestParseVectorRejections(t *testing.T) {
	cases := map[string]string{
		"empty":              "",
		"no prefix":          "AV:N/AC:L/PR:N/UI:N/S:U/C:H/I:H/A:H",
		"version 3.0":        "CVSS:3.0/AV:N/AC:L/PR:N/UI:N/S:U/C:H/I:H/A:H",
		"missing metric":     "CVSS:3.1/AV:N/AC:L/PR:N/UI:N/S:U/C:H/I:H",
		"duplicate metric":   "CVSS:3.1/AV:N/AV:N/AC:L/PR:N/UI:N/S:U/C:H/I:H/A:H",
		"unknown metric":     "CVSS:3.1/AV:N/AC:L/PR:N/UI:N/S:U/C:H/I:H/A:H/E:P",
		"no value":           "CVSS:3.1/AV:/AC:L/PR:N/UI:N/S:U/C:H/I:H/A:H",
		"segment without kv": "CVSS:3.1/AVN/AC:L/PR:N/UI:N/S:U/C:H/I:H/A:H",
		"bad value":          "CVSS:3.1/AV:N/AC:L/PR:N/UI:N/S:U/C:H/I:H/A:X",
	}
	for name, vector := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := ParseVector(vector); err == nil {
				t.Fatalf("ParseVector(%q) accepted a malformed vector", vector)
			}
		})
	}
}

// TestParseVectorCanonicalises covers case folding and a trailing slash, which
// models produce routinely.
func TestParseVectorCanonicalises(t *testing.T) {
	m, err := ParseVector("cvss:3.1/av:n/ac:l/pr:n/ui:n/s:u/c:h/i:h/a:h/")
	if err != nil {
		t.Fatalf("ParseVector: %v", err)
	}
	if got, want := m.Vector(), "CVSS:3.1/AV:N/AC:L/PR:N/UI:N/S:U/C:H/I:H/A:H"; got != want {
		t.Fatalf("Vector() = %q, want %q", got, want)
	}
}

// TestRoundUpFollowsAppendixA pins the rounding rule itself: up to one decimal,
// never to the nearest one, and immune to floating-point noise.
func TestRoundUpFollowsAppendixA(t *testing.T) {
	cases := []struct{ in, want float64 }{
		{4.0, 4.0},
		{4.02, 4.1},
		{4.0000001, 4.0},
		{9.99999, 10.0},
		{0.0, 0.0},
	}
	for _, tc := range cases {
		if got := cvssRoundUp(tc.in); got != tc.want {
			t.Fatalf("cvssRoundUp(%v) = %v, want %v", tc.in, got, tc.want)
		}
	}
}

// TestSeverityBands pins the rating thresholds (table 14).
func TestSeverityBands(t *testing.T) {
	cases := []struct {
		score float64
		want  string
	}{
		{0, "none"}, {0.1, "low"}, {3.9, "low"}, {4.0, "medium"}, {6.9, "medium"},
		{7.0, "high"}, {8.9, "high"}, {9.0, "critical"}, {10.0, "critical"},
	}
	for _, tc := range cases {
		if got := SeverityRating(tc.score); got != tc.want {
			t.Fatalf("SeverityRating(%v) = %q, want %q", tc.score, got, tc.want)
		}
	}
}

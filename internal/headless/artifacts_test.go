package headless

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/abdelrhmansilem/virusai/db"
	"github.com/abdelrhmansilem/virusai/report"
)

// TestArtifactSet covers T008 and T009: the run directory holds 020's seven
// artifacts under their fixed names, run.json carries the status, the targets and
// the budget the run was bounded by, and a cost the engine cannot measure is
// absent rather than zero.
func TestArtifactSet(t *testing.T) {
	dir := t.TempDir()
	started := time.Date(2026, 12, 30, 14, 0, 0, 0, time.UTC)
	finished := started.Add(20 * time.Minute)
	findings := []*db.DBFinding{
		{ID: 11, VulnClass: "SQL Injection", Name: "Union injection in id", Severity: "high", Status: "confirmed", VerificationStatus: db.VerificationVerified},
		{ID: 12, VulnClass: "XSS", Name: "Reflected in q", Severity: "low", Status: "pending", VerificationStatus: db.VerificationUnverified},
	}
	ledger := &db.CoverageLedger{
		Entries: []db.CoverageEntry{{Surface: "app.example.com", RiskArea: "auth", Outcome: db.OutcomeReported}},
		Gaps:    []db.CoverageGap{{Kind: db.GapNeedsFollowUp, RiskArea: "authz"}},
	}

	written, err := WriteRun(dir, RunFacts{
		Findings: findings, Coverage: ledger,
		Status: "done", Mode: "standard", Targets: []string{"app.example.com"},
		Model: "m", Version: "test", StartedAt: started, FinishedAt: finished,
		TokenUsage: 4321, BudgetTokens: 500000, BudgetTurns: 40, FinishReason: "goal met",
	})
	if err != nil {
		t.Fatalf("WriteRun: %v", err)
	}
	if len(written) != 8 { // six fixed files, plus one file per finding
		t.Fatalf("wrote %d artifacts, want 8: %+v", len(written), written)
	}
	for _, name := range []string{
		report.ArtifactExecutiveReport, report.ArtifactFindingsJSON, report.ArtifactFindingsCSV,
		report.ArtifactSARIF, report.ArtifactCoverage, report.ArtifactRun,
	} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Errorf("artifact %s is missing: %v", name, err)
		}
	}
	perFinding, err := os.ReadDir(filepath.Join(dir, report.ArtifactFindingsDir))
	if err != nil {
		t.Fatalf("read %s: %v", report.ArtifactFindingsDir, err)
	}
	if len(perFinding) != 2 {
		t.Fatalf("%s holds %d files, want one per finding (2)", report.ArtifactFindingsDir, len(perFinding))
	}

	raw, err := os.ReadFile(filepath.Join(dir, report.ArtifactRun))
	if err != nil {
		t.Fatalf("read run.json: %v", err)
	}
	var run map[string]any
	if err := json.Unmarshal(raw, &run); err != nil {
		t.Fatalf("run.json is not JSON: %v", err)
	}
	for field, want := range map[string]any{
		"status": "done", "mode": "standard", "model": "m",
		"budget_tokens": float64(500000), "budget_turns": float64(40), "token_usage": float64(4321),
	} {
		if got := run[field]; got != want {
			t.Errorf("run.json %s = %v, want %v", field, got, want)
		}
	}
	if targets, ok := run["targets"].([]any); !ok || len(targets) != 1 || targets[0] != "app.example.com" {
		t.Errorf("run.json targets = %v", run["targets"])
	}
	for _, field := range []string{"cost_usd", "budget_usd"} {
		if _, present := run[field]; present {
			t.Errorf("run.json carries %s it cannot measure: %v", field, run[field])
		}
	}
}

// TestValidatedFindings covers the count the exit code uses: only findings that
// passed the validator are findings.
func TestValidatedFindings(t *testing.T) {
	fs := []*db.DBFinding{
		{ID: 1, VerificationStatus: db.VerificationVerified},
		{ID: 2, VerificationStatus: db.VerificationUnverified},
		{ID: 3, VerificationStatus: db.VerificationBlocked},
		nil,
		{ID: 4, VerificationStatus: db.VerificationVerified},
	}
	if got := ValidatedFindings(fs); got != 2 {
		t.Fatalf("ValidatedFindings = %d, want 2", got)
	}
	if got := ValidatedFindings(nil); got != 0 {
		t.Fatalf("ValidatedFindings(nil) = %d, want 0", got)
	}
}

// TestCoverageIncomplete covers the check a green job is judged by: gaps,
// unexamined classes, a completeness record that says otherwise, an empty ledger,
// and the one case that is complete.
func TestCoverageIncomplete(t *testing.T) {
	entry := db.CoverageEntry{Surface: "app.example.com", RiskArea: "auth", Outcome: db.OutcomeReported}
	cases := []struct {
		name string
		led  *db.CoverageLedger
		want bool
	}{
		{"nil ledger", nil, true},
		{"empty ledger", &db.CoverageLedger{}, true},
		{"gaps", &db.CoverageLedger{Entries: []db.CoverageEntry{entry}, Gaps: []db.CoverageGap{{Kind: db.GapNeedsFollowUp}}}, true},
		{"unexamined", &db.CoverageLedger{Entries: []db.CoverageEntry{entry}, Unexamined: []string{"authz"}}, true},
		{"completeness says no", &db.CoverageLedger{Entries: []db.CoverageEntry{entry}, Completeness: &db.CoverageCompleteness{Complete: false}}, true},
		{"complete", &db.CoverageLedger{Entries: []db.CoverageEntry{entry}, Completeness: &db.CoverageCompleteness{Complete: true}}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := CoverageIncomplete(tc.led); got != tc.want {
				t.Fatalf("CoverageIncomplete = %v, want %v", got, tc.want)
			}
		})
	}
}

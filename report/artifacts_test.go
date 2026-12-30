package report

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/abdelrhmansilem/virusai/db"
)

func artifactSet() ExportSet {
	return ExportSet{
		Findings: []*db.DBFinding{
			{ID: 7, VulnClass: "SQL Injection", Name: "Union injection in id", Severity: "critical", Summary: "id reaches the query", Evidence: "3 of 20 payloads returned rows", Status: "confirmed", TaskDescription: "app.example"},
			{ID: 3, VulnClass: "Reflected XSS", Name: "q echoed", Severity: "low", Summary: "q is echoed", Status: "pending"},
		},
		Coverage: &db.CoverageLedger{
			Entries:    []db.CoverageEntry{{Surface: "app.example", RiskArea: "auth", Outcome: "tested", Evidence: "login attempts"}},
			Gaps:       []db.CoverageGap{{Kind: "needs_follow_up", Surface: "app.example", RiskArea: "upload"}},
			Unexamined: []string{"ssrf"},
			Completeness: &db.CoverageCompleteness{
				Complete: false, State: "budget", Caveat: "The run stopped on budget, so this is not a complete scan.",
			},
		},
		Run: RunInfo{
			Status: "finished", Mode: "standard", Targets: []string{"app.example"}, Model: "claude",
			TokenUsage: 123456, CostUSD: ptrFloat(1.25), BudgetUSD: ptrFloat(5), FinishReason: "goal met", Version: "0.2.0-beta.1",
			BudgetTokens: 500000, BudgetTurns: 40,
		},
		GeneratedAt: time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC),
	}
}

// FR-015: the set is exactly the seven named artifacts (plus one file per finding).
func TestArtifactSetIsComplete(t *testing.T) {
	artifacts, err := Artifacts(artifactSet())
	if err != nil {
		t.Fatal(err)
	}
	paths := map[string]bool{}
	for _, a := range artifacts {
		paths[a.Path] = true
	}
	for _, want := range []string{
		ArtifactExecutiveReport, ArtifactFindingsJSON, ArtifactFindingsCSV,
		ArtifactSARIF, ArtifactCoverage, ArtifactRun,
	} {
		if !paths[want] {
			t.Fatalf("%s is missing from the set: %v", want, paths)
		}
	}
	findingFiles := 0
	for p := range paths {
		if strings.HasPrefix(p, ArtifactFindingsDir+"/") {
			findingFiles++
		}
	}
	if findingFiles != 2 {
		t.Fatalf("%d per-finding files, want one per finding (2)", findingFiles)
	}
}

// FR-017: the executive report names every unresolved gap, and says the run was
// not a complete scan.
func TestExecutiveReportNamesGaps(t *testing.T) {
	artifacts, err := Artifacts(artifactSet())
	if err != nil {
		t.Fatal(err)
	}
	var report string
	for _, a := range artifacts {
		if a.Path == ArtifactExecutiveReport {
			report = string(a.Body)
		}
	}
	for _, want := range []string{"not a complete scan", "needs_follow_up", "upload", "ssrf"} {
		if !strings.Contains(report, want) {
			t.Fatalf("the executive report does not name %q:\n%s", want, report)
		}
	}
}

// FR-018: run.json records what ran, on what, with which model, at what cost and
// why it stopped.
func TestRunJSONRecordsTheRun(t *testing.T) {
	artifacts, err := Artifacts(artifactSet())
	if err != nil {
		t.Fatal(err)
	}
	var body []byte
	for _, a := range artifacts {
		if a.Path == ArtifactRun {
			body = a.Body
		}
	}
	var got map[string]any
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatalf("run.json is not JSON: %v", err)
	}
	for _, key := range []string{"status", "mode", "targets", "model", "token_usage", "cost_usd", "budget_usd", "finish_reason", "generated_at"} {
		if _, ok := got[key]; !ok {
			t.Fatalf("run.json is missing %s: %s", key, body)
		}
	}
}

// The whole set is written through the writer, so a secret in a finding body is
// redacted on disk and every file is atomic.
func TestArtifactSetIsWrittenRedacted(t *testing.T) {
	set := artifactSet()
	set.Findings[0].Evidence = "Authorization: Bearer abcdefghijklmnopqrstuvwxyz012345 returned rows"
	artifacts, err := Artifacts(set)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if _, err := WriteArtifacts(dir, artifacts); err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(filepath.Join(dir, ArtifactFindingsJSON))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(body), "abcdefghijklmnopqrstuvwxyz012345") {
		t.Fatalf("a bearer token reached vulnerabilities.json: %s", body)
	}
}

// Two renders of the same run produce the same bytes, so a diff means a change.
func TestArtifactSetIsDeterministic(t *testing.T) {
	a, err := Artifacts(artifactSet())
	if err != nil {
		t.Fatal(err)
	}
	shuffled := artifactSet()
	shuffled.Findings[0], shuffled.Findings[1] = shuffled.Findings[1], shuffled.Findings[0]
	b, err := Artifacts(shuffled)
	if err != nil {
		t.Fatal(err)
	}
	if len(a) != len(b) {
		t.Fatalf("different artifact counts: %d vs %d", len(a), len(b))
	}
	for i := range a {
		if a[i].Path != b[i].Path || string(a[i].Body) != string(b[i].Body) {
			t.Fatalf("%s differs between renders", a[i].Path)
		}
	}
}

// A run with no coverage ledger says so instead of implying a clean scan.
func TestExecutiveReportWithoutCoverage(t *testing.T) {
	set := artifactSet()
	set.Coverage = nil
	artifacts, err := Artifacts(set)
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range artifacts {
		if a.Path == ArtifactExecutiveReport {
			if !strings.Contains(string(a.Body), "cannot say what was examined") {
				t.Fatalf("a missing ledger was reported as a clean run:\n%s", a.Body)
			}
			return
		}
	}
	t.Fatal("no executive report")
}

// ptrFloat is the pointer the optional cost fields take.
func ptrFloat(f float64) *float64 { return &f }

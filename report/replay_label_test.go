package report

import (
	"strings"
	"testing"
	"time"

	"github.com/abdelrhmansilem/virusai/db"
)

// 024 T033: replay_stable never reads as impact proof, in any export.
//
// SC-005 says the tier is never presented as impact proof anywhere. The label
// lives in one place (db.TierLabel) so a screen or an export cannot invent its
// own wording; these tests check that the exports actually carry it.

func replayFinding() *db.DBFinding {
	return &db.DBFinding{
		ID:             7,
		VulnClass:      "sqli",
		Name:           "SQL injection in q",
		Severity:       "high",
		Status:         "pending",
		Summary:        "the q parameter is concatenated into the query",
		ValidationTier: db.TierReplayStable,
		CreatedAt:      time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC),
	}
}

// The markdown report names the tier and says what it is not.
func TestMarkdownLabelsReplayStable(t *testing.T) {
	out := FindingsMarkdown([]*db.DBFinding{replayFinding()}, time.Date(2026, 12, 30, 13, 0, 0, 0, time.UTC))
	if !strings.Contains(out, db.TierReplayStable) {
		t.Fatalf("the report does not name the tier:\n%s", out)
	}
	if !strings.Contains(out, "repeated signature, not semantic proof of impact") {
		t.Fatalf("the report does not carry the label:\n%s", out)
	}
	// The phrase the criterion forbids. "not semantic proof of impact" contains
	// "proof of impact", so the check is on the unqualified forms.
	for _, forbidden := range []string{"impact proven", "proven impact", "proof of impact)"} {
		if strings.Contains(strings.ToLower(out), forbidden) {
			t.Fatalf("the report presents replay_stable as impact proof (%q):\n%s", forbidden, out)
		}
	}
}

// The CSV carries the same words in its own column, so a spreadsheet does not
// reduce the tier to a bare slug.
func TestCSVLabelsReplayStable(t *testing.T) {
	out := string(FindingsCSV([]*db.DBFinding{replayFinding()}))
	if !strings.Contains(out, "Proof") {
		t.Fatalf("the CSV has no proof column:\n%s", out)
	}
	if !strings.Contains(out, "repeated signature, not semantic proof of impact (replay_stable)") {
		t.Fatalf("the CSV cell does not carry the label:\n%s", out)
	}
}

// A finding with no tier claim gets no proof line rather than an empty one.
func TestExportOmitsAnEmptyTier(t *testing.T) {
	f := replayFinding()
	f.ValidationTier = ""
	md := FindingsMarkdown([]*db.DBFinding{f}, time.Now())
	if strings.Contains(md, "**Proof**") {
		t.Fatalf("a finding with no tier printed a proof line:\n%s", md)
	}
	csvOut := string(FindingsCSV([]*db.DBFinding{f}))
	for _, line := range strings.Split(csvOut, "\n") {
		if strings.HasPrefix(line, "7,") && strings.Contains(line, "(replay_stable)") {
			t.Fatalf("an empty tier still rendered a proof cell: %s", line)
		}
	}
}

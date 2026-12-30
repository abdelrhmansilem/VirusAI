package headless

// Artifacts (specs/022-headless-ci T008, T009): a run directory is 020's export
// set, written by 020's writer.
//
// There is no headless report format. The files are the same seven the desktop
// export produces, rendered by report.Artifacts and written by
// report.WriteArtifacts, which stages each file and renames it into place - so a
// half-written artifact is never visible - and redacts on the way out. A second
// renderer here would be a second place for a secret to escape and a second set
// of names for a downstream tool to guess.

import (
	"time"

	"github.com/abdelrhmansilem/virusai/db"
	"github.com/abdelrhmansilem/virusai/report"
)

// RunFacts is what a finished run knows about itself. Everything here is read
// from the engine or the scope file; nothing is estimated, and a field the engine
// cannot answer stays empty rather than being filled with a plausible number.
type RunFacts struct {
	Findings []*db.DBFinding
	Coverage *db.CoverageLedger

	Status     string   // the terminal task status: done, failed, timeout
	Mode       string   // the scan mode the run was started in
	Targets    []string // the targets from the scope file
	Model      string   // the profile's model, for the report header
	Version    string   // the engine version
	StartedAt  time.Time
	FinishedAt time.Time

	TokenUsage int64 // from the activity ledger
	// BudgetTokens and BudgetTurns are the bounds the run was given. They are
	// what makes run.json answer "was this run allowed enough to be believed".
	BudgetTokens int64
	BudgetTurns  int64
	// FinishReason says why the run stopped: goal met, budget, timeout, error.
	FinishReason string
}

// WriteRun renders the export set and writes it into dir, returning what landed.
func WriteRun(dir string, f RunFacts) ([]report.WrittenArtifact, error) {
	artifacts, err := report.Artifacts(report.ExportSet{
		Findings:    f.Findings,
		Coverage:    f.Coverage,
		GeneratedAt: f.FinishedAt,
		Run: report.RunInfo{
			Status:       f.Status,
			Mode:         f.Mode,
			Targets:      f.Targets,
			Model:        f.Model,
			TokenUsage:   f.TokenUsage,
			BudgetTokens: f.BudgetTokens,
			BudgetTurns:  f.BudgetTurns,
			FinishReason: f.FinishReason,
			StartedAt:    f.StartedAt,
			FinishedAt:   f.FinishedAt,
			Version:      f.Version,
		},
	})
	if err != nil {
		return nil, err
	}
	return report.WriteArtifacts(dir, artifacts)
}

// ValidatedFindings counts the findings that passed the validator. A candidate
// that has not is not a finding, and counting one would fail a pipeline on a
// guess.
func ValidatedFindings(fs []*db.DBFinding) int {
	n := 0
	for _, f := range fs {
		if f != nil && f.VerificationStatus == db.VerificationVerified {
			n++
		}
	}
	return n
}

// CoverageIncomplete reports whether the ledger records work the run did not
// close: open gaps, mandatory classes with no entry, or a completeness record
// that says the scan did not finish. An empty ledger is incomplete rather than
// clean, because a run that recorded nothing has not shown it examined anything.
func CoverageIncomplete(l *db.CoverageLedger) bool {
	if l == nil {
		return true
	}
	if len(l.Gaps) > 0 || len(l.Unexamined) > 0 {
		return true
	}
	if l.Completeness != nil && !l.Completeness.Complete {
		return true
	}
	return len(l.Entries) == 0
}

// BudgetStopped reports whether the run stopped because it ran out of budget
// rather than because it finished. The engine records that as the task's end
// reason (db.EndReasonBudget), so this reads the engine's own word for it.
func BudgetStopped(finishReason string) bool {
	return finishReason == db.EndReasonBudget
}

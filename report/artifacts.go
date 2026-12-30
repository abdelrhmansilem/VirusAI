package report

// 020b T019 / FR-015, FR-017, FR-018: the seven files of a run's export.
//
// The set is fixed and named, because a downstream tool that has to guess which
// file holds what is a downstream tool that reads none of them. Everything here
// is rendered from data the caller already holds and written through
// WriteArtifacts, so redaction and atomic publishing are not optional.

import (
	"encoding/json"
	"fmt"
	"sort"
	"time"

	"github.com/abdelrhmansilem/virusai/db"
)

// The fixed names of the export set.
const (
	ArtifactExecutiveReport = "penetration_test_report.md"
	ArtifactFindingsJSON    = "vulnerabilities.json"
	ArtifactFindingsCSV     = "vulnerabilities.csv"
	ArtifactSARIF           = "findings.sarif"
	ArtifactCoverage        = "coverage.json"
	ArtifactRun             = "run.json"
	ArtifactFindingsDir     = "vulnerabilities"
)

// RunInfo is what run.json records (FR-018): what ran, on what, with which model,
// at what cost, and why it stopped.
//
// A field the engine cannot answer is left out rather than written as zero, and
// the two cost fields are the ones that matter: absent means not measured, not
// free. A run.json that says a run cost nothing is a lie a reader has no way to
// catch, so a caller that has no price for the profile leaves them nil.
type RunInfo struct {
	Status  string   `json:"status"`
	Mode    string   `json:"mode"`
	Targets []string `json:"targets"`
	Model   string   `json:"model"`
	// TokenUsage is the run's total from the activity ledger.
	TokenUsage int64 `json:"token_usage"`
	// CostUSD is measured spend; absent when no price is configured.
	CostUSD *float64 `json:"cost_usd,omitempty"`
	// BudgetUSD is a spend ceiling; absent when the run was bounded in tokens and
	// turns instead, which is what the engine actually enforces.
	BudgetUSD *float64 `json:"budget_usd,omitempty"`
	// BudgetTokens and BudgetTurns are the two dimensions the engine bounds a run
	// by (agent.BudgetsFromEnv). They are what makes "did this run get enough"
	// answerable from run.json.
	BudgetTokens int64     `json:"budget_tokens"`
	BudgetTurns  int64     `json:"budget_turns"`
	FinishReason string    `json:"finish_reason"`
	StartedAt    time.Time `json:"started_at,omitempty"`
	FinishedAt   time.Time `json:"finished_at,omitempty"`
	Version      string    `json:"version,omitempty"`
}

// ExportSet is everything the artifacts are rendered from.
type ExportSet struct {
	Findings    []*db.DBFinding
	Coverage    *db.CoverageLedger
	Run         RunInfo
	GeneratedAt time.Time
}

// Artifacts renders the export set. The order is fixed so the manifest a caller
// publishes is stable across runs.
func Artifacts(set ExportSet) ([]Artifact, error) {
	generatedAt := set.GeneratedAt
	if generatedAt.IsZero() {
		generatedAt = time.Now().UTC()
	}
	findings := sortedFindings(set.Findings)

	out := []Artifact{
		{Path: ArtifactExecutiveReport, Body: []byte(executiveReport(findings, set.Coverage, set.Run, generatedAt))},
	}
	for _, f := range findings {
		out = append(out, Artifact{
			Path: fmt.Sprintf("%s/%s", ArtifactFindingsDir, FindingFilename(f)),
			Body: []byte(SingleFindingMarkdown(f, generatedAt)),
		})
	}

	findingsJSON, err := json.MarshalIndent(findingsForJSON(findings), "", "  ")
	if err != nil {
		return nil, fmt.Errorf("render %s: %w", ArtifactFindingsJSON, err)
	}
	out = append(out, Artifact{Path: ArtifactFindingsJSON, Body: append(findingsJSON, '\n')})

	out = append(out, Artifact{Path: ArtifactFindingsCSV, Body: FindingsCSV(findings)})

	sarif, err := SARIF(findings, SarifOptions{Version: set.Run.Version, GeneratedAt: generatedAt})
	if err != nil {
		return nil, err
	}
	out = append(out, Artifact{Path: ArtifactSARIF, Body: sarif})

	coverage := set.Coverage
	if coverage == nil {
		coverage = &db.CoverageLedger{}
	}
	coverageJSON, err := json.MarshalIndent(coverage, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("render %s: %w", ArtifactCoverage, err)
	}
	out = append(out, Artifact{Path: ArtifactCoverage, Body: append(coverageJSON, '\n')})

	runJSON, err := json.MarshalIndent(struct {
		RunInfo
		GeneratedAt string `json:"generated_at"`
	}{RunInfo: set.Run, GeneratedAt: generatedAt.Format(time.RFC3339)}, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("render %s: %w", ArtifactRun, err)
	}
	out = append(out, Artifact{Path: ArtifactRun, Body: append(runJSON, '\n')})
	return out, nil
}

// sortedFindings orders findings by id so two renders of the same run agree.
func sortedFindings(in []*db.DBFinding) []*db.DBFinding {
	out := make([]*db.DBFinding, 0, len(in))
	for _, f := range in {
		if f != nil {
			out = append(out, f)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// findingsForJSON is the machine-readable shape: the fields a consumer needs,
// with the same names the API uses, and no internal bookkeeping.
func findingsForJSON(fs []*db.DBFinding) []map[string]any {
	out := make([]map[string]any, 0, len(fs))
	for _, f := range fs {
		row := map[string]any{
			"id":         f.ID,
			"vulnclass":  f.VulnClass,
			"name":       f.Name,
			"severity":   f.Severity,
			"summary":    f.Summary,
			"evidence":   f.Evidence,
			"status":     f.Status,
			"created_at": f.CreatedAt.UTC().Format(time.RFC3339),
		}
		if f.TaskID != nil {
			row["task_id"] = *f.TaskID
		}
		if f.VerificationStatus != "" {
			row["verification_status"] = f.VerificationStatus
		}
		if f.PoELevel > 0 {
			row["poe_level"] = f.PoELevel
		}
		if f.Counterevidence != "" {
			row["counterevidence"] = f.Counterevidence
		}
		if f.ConfidenceRationale != "" {
			row["confidence_rationale"] = f.ConfidenceRationale
		}
		out = append(out, row)
	}
	return out
}

// executiveReport is the human document: the findings, then the gaps the run did
// not close (FR-017). A report that lists findings and stays silent about what was
// never examined reads as a complete scan, which is the one thing it must not do.
func executiveReport(findings []*db.DBFinding, coverage *db.CoverageLedger, run RunInfo, generatedAt time.Time) string {
	body := FindingsMarkdown(findings, generatedAt)
	body += "\n\n## Coverage\n\n"
	if coverage == nil {
		return body + "No coverage ledger was recorded for this run, so this report cannot say what was examined.\n"
	}
	if coverage.Completeness != nil && coverage.Completeness.Caveat != "" {
		body += coverage.Completeness.Caveat + "\n\n"
	}
	if len(coverage.Gaps) == 0 && len(coverage.Unexamined) == 0 {
		return body + "No unresolved coverage gaps were recorded.\n"
	}
	body += "The run did not close the following, and this report does not claim it did:\n\n"
	for _, gap := range coverage.Gaps {
		body += "- " + gap.String() + "\n"
	}
	for _, class := range coverage.Unexamined {
		body += "- not examined: " + class + "\n"
	}
	return body
}

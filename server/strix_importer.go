package server

// 021 T021-T026: Strix's reports become candidates, through the path every
// other tool finding already takes.
//
// The bridge (bridge/strix/import_map.py) parses `vulnerabilities.json` and
// `findings.sarif` and returns records; this file is the only place those
// records become rows. Two rules shape it:
//
//   - CVSS is recomputed from the eight metrics with 020's own code. The
//     engine's score is not read, and there is no field on the record for it
//     (FR-010).
//   - Nothing is filed. Every record enters as a candidate with actor `tool`,
//     and 016/020 refuse it later if it is short (FR-011, FR-012).
//
// A record the importer cannot use is refused with its reason in the
// external_scan_imports ledger, because "Strix found nothing" and "we dropped
// what it found" must not read the same afterwards.

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/abdelrhmansilem/virusai/db"
	"github.com/abdelrhmansilem/virusai/report"
)

// strixRequiredFields mirrors 020 FR-001 in this package. The bridge sends its
// own list, and this one is checked again rather than trusted: the guarantee
// that an incomplete report cannot be filed does not depend on the python side
// being right.
var strixRequiredFields = []struct {
	name  string
	value func(StrixImportRecord) string
}{
	{"title", func(r StrixImportRecord) string { return r.Title }},
	{"description", func(r StrixImportRecord) string { return r.Description }},
	{"impact", func(r StrixImportRecord) string { return r.Impact }},
	{"target", func(r StrixImportRecord) string { return r.Target }},
	{"technical_analysis", func(r StrixImportRecord) string { return r.TechnicalAnalysis }},
	{"poc_description", func(r StrixImportRecord) string { return r.PocDescription }},
	{"poc_script_code", func(r StrixImportRecord) string { return r.PocScriptCode }},
	{"remediation_steps", func(r StrixImportRecord) string { return r.RemediationSteps }},
	{"evidence", func(r StrixImportRecord) string { return r.Evidence }},
	{"assumptions", func(r StrixImportRecord) string { return r.Assumptions }},
	{"counterevidence", func(r StrixImportRecord) string { return r.Counterevidence }},
	{"confidence", func(r StrixImportRecord) string { return r.Confidence }},
	{"severity_change_conditions", func(r StrixImportRecord) string { return r.SeverityChangeConditions }},
	{"fix_effort", func(r StrixImportRecord) string { return r.FixEffort }},
}

// strixMetricNames maps a vector's letters onto the eight names 020's breakdown
// takes. An engine may state either form, and this is the side that must not
// depend on the other having normalised it first. A key that is neither is left
// alone, so report.ScoreBreakdown refuses the record and names it.
var strixMetricNames = map[string]string{
	"av": "attack_vector",
	"ac": "attack_complexity",
	"pr": "privileges_required",
	"ui": "user_interaction",
	"s":  "scope",
	"c":  "confidentiality",
	"i":  "integrity",
	"a":  "availability",
}

// strixSeverities are the values 020's report uses. A scanner's own word is
// kept only when it is one of these; the score's rating wins when there is one.
var strixSeverities = map[string]bool{"critical": true, "high": true, "medium": true, "low": true}

// StrixImportRecord is one finding as the bridge's `findings` tool returns it.
// The field names are the JSON names, so the tool's answer unmarshals straight
// into this.
type StrixImportRecord struct {
	ExternalKey              string            `json:"external_key"`
	Source                   string            `json:"source"`
	Host                     string            `json:"host"`
	Title                    string            `json:"title"`
	Description              string            `json:"description"`
	Impact                   string            `json:"impact"`
	Target                   string            `json:"target"`
	TechnicalAnalysis        string            `json:"technical_analysis"`
	PocDescription           string            `json:"poc_description"`
	PocScriptCode            string            `json:"poc_script_code"`
	RemediationSteps         string            `json:"remediation_steps"`
	Evidence                 string            `json:"evidence"`
	Assumptions              string            `json:"assumptions"`
	Counterevidence          string            `json:"counterevidence"`
	Confidence               string            `json:"confidence"`
	SeverityChangeConditions string            `json:"severity_change_conditions"`
	FixEffort                string            `json:"fix_effort"`
	CvssBreakdown            map[string]string `json:"cvss_breakdown"`
	Endpoint                 string            `json:"endpoint"`
	Method                   string            `json:"method"`
	CVE                      string            `json:"cve"`
	CWE                      string            `json:"cwe"`
	CaidoExchangeIDs         []string          `json:"http_exchange_ids"`
	ReportedSeverity         string            `json:"reported_severity"`
}

// StrixImportArtifact is one report file the bridge hashed (021 FR-013).
type StrixImportArtifact struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
}

// StrixImportRequest is one import: the scan, its mapped records and the
// artifacts that came with them.
type StrixImportRequest struct {
	ScanID    int64                 `json:"scan_id"`
	Records   []StrixImportRecord   `json:"records"`
	Artifacts []StrixImportArtifact `json:"artifacts"`
}

// StrixImportResult is what an import did, in the terms the operator asked in.
type StrixImportResult struct {
	Created    int `json:"created"`
	Duplicates int `json:"duplicates"`
	Incomplete int `json:"incomplete"`
	Refused    int `json:"refused"`
	Linked     int `json:"linked"`
	// LedgerLinked and LedgerRefused are the candidate ledger's answer (019
	// T014): a deterministic tool finding is submitted there like the three
	// agent actors, so one root cause is one candidate whatever surfaced it.
	LedgerLinked  int      `json:"ledger_linked"`
	LedgerRefused int      `json:"ledger_refused"`
	FindingIDs    []int64  `json:"finding_ids"`
	Refusals      []string `json:"refusals"`
}

// missingFields names the 020 required fields this record does not carry.
func (r StrixImportRecord) missingFields() []string {
	var missing []string
	for _, field := range strixRequiredFields {
		if strings.TrimSpace(field.value(r)) == "" {
			missing = append(missing, field.name)
		}
	}
	if len(r.CvssBreakdown) == 0 {
		missing = append(missing, "cvss_breakdown")
	}
	return missing
}

// note is the verification note the candidate carries: why it cannot be filed
// yet, and - separately - that its exchange ids are not ours (FR-012, US3.3).
func (r StrixImportRecord) note() string {
	var notes []string
	if missing := r.missingFields(); len(missing) > 0 {
		notes = append(notes, "incomplete_import: missing "+strings.Join(missing, ", "))
	}
	if len(r.CaidoExchangeIDs) > 0 {
		notes = append(notes, "evidence source differs: http_exchange_ids are Caido exchange ids, "+
			"not VirusAI traffic rows, so they are recorded and never bound")
	}
	return strings.Join(notes, "; ")
}

// canonicalBreakdown is a breakdown keyed by 020's metric names, whatever form
// the engine wrote.
func canonicalBreakdown(in map[string]string) map[string]string {
	out := make(map[string]string, len(in))
	for key, value := range in {
		name := strings.TrimSpace(key)
		if canonical, ok := strixMetricNames[strings.ToLower(name)]; ok {
			name = canonical
		}
		out[name] = value
	}
	return out
}

// candidate is the db row for one record, or the reason it cannot be one.
func (r StrixImportRecord) candidate(taskID int64, artifacts []db.EvidenceArtifact) (db.ToolFinding, error) {
	key := strings.TrimSpace(r.ExternalKey)
	if key == "" {
		return db.ToolFinding{}, errors.New("record has no external key")
	}
	if strings.TrimSpace(r.Title) == "" {
		return db.ToolFinding{}, errors.New("record has no title")
	}

	severity := ""
	vector := ""
	score := 0.0
	if len(r.CvssBreakdown) > 0 {
		// FR-010: the score comes from these eight metrics, computed here.
		computed, rating, canonical, err := report.ScoreBreakdown(canonicalBreakdown(r.CvssBreakdown))
		if err != nil {
			return db.ToolFinding{}, fmt.Errorf("cvss: %w", err)
		}
		score, severity, vector = computed, rating, canonical
	}
	if severity == "" {
		reported := strings.ToLower(strings.TrimSpace(r.ReportedSeverity))
		if strixSeverities[reported] {
			severity = reported
		}
	}

	summary := strings.TrimSpace(r.Description)
	if impact := strings.TrimSpace(r.Impact); impact != "" {
		summary = strings.TrimSpace(summary + "\n\nImpact: " + impact)
	}
	vulnClass := strings.TrimSpace(r.CWE)
	if vulnClass == "" {
		vulnClass = key
	}

	out := db.ToolFinding{
		TaskID:     taskID,
		VulnClass:  vulnClass,
		Name:       strings.TrimSpace(r.Title),
		Severity:   severity,
		Summary:    summary,
		Evidence:   strings.TrimSpace(r.Evidence),
		CvssVector: vector,
		CvssScore:  score,
		Note:       r.note(),
		// The engine's own id is the dedupe key within the task, so importing
		// the same run twice lands on one candidate instead of two.
		Host:       r.Host,
		TemplateID: key,
		Artifacts:  artifacts,
	}
	if len(artifacts) > 0 {
		out.ArtifactRef = artifacts[0].Path
	}
	return out, nil
}

// ImportStrixFindings writes one scan's records as candidates.
func (s *Server) ImportStrixFindings(ctx context.Context, req StrixImportRequest) (StrixImportResult, error) {
	var result StrixImportResult
	if s.m == nil || s.m.pg == nil {
		return result, errors.New("no database: an import needs one")
	}
	taskID, err := s.strixScanTaskID(ctx, req.ScanID)
	if err != nil {
		return result, err
	}

	artifacts := make([]db.EvidenceArtifact, 0, len(req.Artifacts))
	for _, a := range req.Artifacts {
		artifacts = append(artifacts, db.EvidenceArtifact{Path: a.Path, SHA256: a.SHA256, Size: a.Size})
	}

	for _, record := range req.Records {
		candidate, err := record.candidate(taskID, artifacts)
		if err != nil {
			result.Refused++
			result.Refusals = append(result.Refusals, record.ExternalKey+": "+err.Error())
			s.recordStrixImport(ctx, req.ScanID, record, 0, "refused", err.Error())
			continue
		}
		id, created, err := s.m.pg.AddToolFindingDeduped(ctx, candidate)
		if err != nil {
			return result, err
		}
		if created {
			result.Created++
			result.FindingIDs = append(result.FindingIDs, id)
		} else {
			result.Duplicates++
		}
		if strings.HasPrefix(candidate.Note, "incomplete_import") {
			result.Incomplete++
		}
		// 020 dedupe, on the same root-cause key the review path uses (T025).
		rootCause := report.RootCauseKey(candidate.Host, candidate.VulnClass, candidate.Name)
		if canonical, err := s.m.pg.LinkRootCause(ctx, id, taskID, rootCause); err == nil && canonical > 0 {
			result.Linked++
		}
		// 019 T014: the same finding also enters the candidate ledger, with the
		// actor that produced it. Without this a deterministic tool finding is a
		// task-scoped row and nothing else, so the ledger's dedup identity - one
		// root cause, one candidate, three submissions - would only ever see the
		// agents. A ledger failure does not undo the finding that was just
		// created: it is counted and reported, and the import still returns what
		// it did.
		evidence := make([]string, 0, len(artifacts))
		for _, a := range artifacts {
			evidence = append(evidence, a.Path)
		}
		if _, err := s.m.pg.SubmitCandidate(ctx, db.CandidateSubmission{
			Class:     candidate.VulnClass,
			Target:    candidate.Host,
			RootCause: rootCause,
			Evidence:  evidence,
			Actor:     "tool",
			Role:      "tool",
			Note:      "deterministic tool finding: " + candidate.Name,
		}); err != nil {
			result.LedgerRefused++
		} else {
			result.LedgerLinked++
		}
		s.recordStrixImport(ctx, req.ScanID, record, id, "imported", candidate.Note)
	}
	return result, nil
}

// strixScanTaskID is the task a scan belongs to. A scan with no task cannot
// produce task-scoped candidates, and 021 FR-011 requires the task id.
func (s *Server) strixScanTaskID(ctx context.Context, scanID int64) (int64, error) {
	if scanID <= 0 {
		return 0, errors.New("import needs a scan id")
	}
	var taskID sql.NullInt64
	if err := s.m.pg.QueryRowContext(ctx,
		`SELECT task_id FROM external_scans WHERE id=$1`, scanID).Scan(&taskID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 0, fmt.Errorf("no scan %d", scanID)
		}
		return 0, err
	}
	if !taskID.Valid || taskID.Int64 <= 0 {
		return 0, fmt.Errorf("scan %d has no task, and an imported finding must have one", scanID)
	}
	return taskID.Int64, nil
}

// recordStrixImport writes the ledger row. The unique (scan_id, external_key)
// makes a second import of the same run update its row rather than append one.
func (s *Server) recordStrixImport(ctx context.Context, scanID int64, record StrixImportRecord, findingID int64, status, reason string) {
	if scanID <= 0 || strings.TrimSpace(record.ExternalKey) == "" {
		return
	}
	payload, _ := json.Marshal(record)
	source := strings.TrimSpace(record.Source)
	if source == "" {
		source = "strix-json"
	}
	var finding any
	if findingID > 0 {
		finding = findingID
	}
	_, _ = s.m.pg.ExecContext(ctx, `
INSERT INTO external_scan_imports (scan_id, source, external_key, finding_id, status, reason, payload)
VALUES ($1, $2, $3, $4, $5, $6, $7)
ON CONFLICT (scan_id, external_key) DO UPDATE
SET finding_id = EXCLUDED.finding_id, status = EXCLUDED.status,
    reason = EXCLUDED.reason, payload = EXCLUDED.payload`,
		scanID, source, record.ExternalKey, finding, status, reason, string(payload))
}

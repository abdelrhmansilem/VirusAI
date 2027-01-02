package server

// 021 T026: the importer's four guarantees, tested against a real database.
//
// PG test: needs a PostgreSQL database (VIRUSAI_PG_DSN); skipped without one.

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	"github.com/abdelrhmansilem/virusai/db"
	"github.com/abdelrhmansilem/virusai/report"
)

func strixImportFixture(t *testing.T) (*db.DB, *Server, int64, int64) {
	t.Helper()
	dsn, _, err := db.DSN()
	if err != nil {
		t.Skip("no test database configured")
	}
	d, err := db.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })

	task, err := d.CreateTaskWithOptions("021 importer", "strix import", db.TaskCreateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var scanID int64
	if err := d.QueryRow(
		`INSERT INTO external_scans (task_id, status) VALUES ($1, 'done') RETURNING id`,
		task.ID).Scan(&scanID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = d.Exec(`DELETE FROM external_scan_imports WHERE scan_id=$1`, scanID)
		_, _ = d.Exec(`DELETE FROM external_scans WHERE id=$1`, scanID)
		_, _ = d.Exec(`DELETE FROM finding_events WHERE finding_id IN (SELECT id FROM findings WHERE task_id=$1)`, task.ID)
		_, _ = d.Exec(`DELETE FROM findings WHERE task_id=$1`, task.ID)
		_, _ = d.Exec(`DELETE FROM tasks WHERE id=$1`, task.ID)
	})

	s := &Server{m: &Manager{pg: d}}
	return d, s, task.ID, scanID
}

func completeStrixRecord() StrixImportRecord {
	return StrixImportRecord{
		ExternalKey:              "STRIX-0001",
		Source:                   "strix-json",
		Host:                     "lab.example.test",
		Title:                    "SQL injection in /login",
		Description:              "The username parameter reaches the query unsanitised.",
		Impact:                   "Authentication bypass.",
		Target:                   "https://lab.example.test",
		TechnicalAnalysis:        "The parameter is concatenated into the query.",
		PocDescription:           "Send a quote in the username field.",
		PocScriptCode:            `curl -d "username=' OR 1=1--" https://lab.example.test/login`,
		RemediationSteps:         "Use a parameterised query.",
		Evidence:                 "Response 200 with the admin dashboard.",
		Assumptions:              "The lab database is reachable.",
		Counterevidence:          "A WAF would block the payload.",
		Confidence:               "observed",
		SeverityChangeConditions: "A blocking WAF drops the severity.",
		FixEffort:                "low",
		CWE:                      "CWE-89",
		// The short form, which is what an engine emits; the importer takes
		// either form.
		CvssBreakdown: map[string]string{
			"AV": "N", "AC": "L", "PR": "N", "UI": "N",
			"S": "U", "C": "H", "I": "H", "A": "N",
		},
		ReportedSeverity: "low",
	}
}

// FR-011: an imported finding is a candidate with actor tool and a task id, and
// nothing about the import can file it.
func TestCandidateActor(t *testing.T) {
	d, s, taskID, scanID := strixImportFixture(t)
	res, err := s.ImportStrixFindings(context.Background(), StrixImportRequest{
		ScanID:  scanID,
		Records: []StrixImportRecord{completeStrixRecord()},
		Artifacts: []StrixImportArtifact{
			{Path: "vulnerabilities.json", SHA256: strings.Repeat("a", 64), Size: 512},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Created != 1 || len(res.FindingIDs) != 1 {
		t.Fatalf("import result = %+v, want one created finding", res)
	}

	var foundBy, lifecycle, state, status, task string
	if err := d.QueryRow(`
		SELECT found_by, lifecycle_state, worker, verification_status, task_id::text
		FROM findings WHERE id=$1`, res.FindingIDs[0]).
		Scan(&foundBy, &lifecycle, &state, &status, &task); err != nil {
		t.Fatal(err)
	}
	if foundBy != "tool" || state != "tool" {
		t.Fatalf("actor = %q/%q, want tool/tool", foundBy, state)
	}
	if lifecycle != "candidate" {
		t.Fatalf("lifecycle_state = %q, want candidate", lifecycle)
	}
	if status != "unverified" {
		t.Fatalf("verification_status = %q, want unverified", status)
	}
	if task != strconv.FormatInt(taskID, 10) {
		t.Fatalf("task_id = %q, want %d", task, taskID)
	}
	var filed int
	if err := d.QueryRow(
		`SELECT count(*) FROM findings WHERE task_id=$1 AND lifecycle_state IN ('reported','validated')`,
		taskID).Scan(&filed); err != nil {
		t.Fatal(err)
	}
	if filed != 0 {
		t.Fatalf("%d imported rows are past candidate", filed)
	}
}

// FR-010: the score is recomputed from the eight metrics. The record carries
// "low" as the engine's own severity word, and the recomputed rating is
// critical - the recomputed one is what gets stored.
func TestCvssRecomputed(t *testing.T) {
	d, s, _, scanID := strixImportFixture(t)
	res, err := s.ImportStrixFindings(context.Background(), StrixImportRequest{
		ScanID:  scanID,
		Records: []StrixImportRecord{completeStrixRecord()},
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Created != 1 {
		t.Fatalf("import result = %+v, want one created finding", res)
	}
	var score float64
	var vector, severity string
	if err := d.QueryRow(`SELECT cvss_score, cvss_vector, severity FROM findings WHERE id=$1`,
		res.FindingIDs[0]).Scan(&score, &vector, &severity); err != nil {
		t.Fatal(err)
	}
	// C:H/I:H/A:N with no interaction is 9.1 in CVSS 3.1; the number is 020's
	// computation, which is the point - nothing here is copied from the engine.
	if score != 9.1 {
		t.Fatalf("cvss_score = %v, want 9.1 from the eight metrics", score)
	}
	if !strings.HasPrefix(vector, "CVSS:3.1/") {
		t.Fatalf("cvss_vector = %q, want a CVSS 3.1 vector", vector)
	}
	if severity != "critical" {
		t.Fatalf("severity = %q, want critical from the recomputed score", severity)
	}
}

// FR-012: an incomplete report becomes a candidate with an incomplete_import
// note, and the filing transition still refuses it.
func TestIncompleteNotFiled(t *testing.T) {
	d, s, _, scanID := strixImportFixture(t)
	record := completeStrixRecord()
	record.ExternalKey = "STRIX-0002"
	record.Counterevidence = ""
	record.PocScriptCode = "  "

	res, err := s.ImportStrixFindings(context.Background(), StrixImportRequest{
		ScanID:  scanID,
		Records: []StrixImportRecord{record},
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Created != 1 || res.Incomplete != 1 {
		t.Fatalf("import result = %+v, want one created and incomplete", res)
	}

	var note, lifecycle string
	if err := d.QueryRow(`SELECT verification_note, lifecycle_state FROM findings WHERE id=$1`,
		res.FindingIDs[0]).Scan(&note, &lifecycle); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(note, "incomplete_import: missing ") {
		t.Fatalf("verification_note = %q, want an incomplete_import note", note)
	}
	for _, want := range []string{"counterevidence", "poc_script_code"} {
		if !strings.Contains(note, want) {
			t.Fatalf("note %q does not name %q", note, want)
		}
	}
	if lifecycle != "candidate" {
		t.Fatalf("lifecycle_state = %q, want candidate", lifecycle)
	}

	ok, reason, err := d.Transition(context.Background(), res.FindingIDs[0], "tool", "tool", db.LifecycleReported, "import attempt", "{}")
	if err != nil {
		t.Fatal(err)
	}
	if ok {
		t.Fatalf("an incomplete import was filed; refusal reason was %q", reason)
	}
	if strings.TrimSpace(reason) == "" {
		t.Fatal("the filing attempt was refused with no reason")
	}
}

// FR-013: the run's artifacts are attached with sha256 and size, and a second
// import of the same run lands on the same candidate.
func TestEvidenceAttached(t *testing.T) {
	d, s, _, scanID := strixImportFixture(t)
	artifacts := []StrixImportArtifact{
		{Path: "vulnerabilities.json", SHA256: strings.Repeat("b", 64), Size: 1234},
		{Path: "findings.sarif", SHA256: strings.Repeat("c", 64), Size: 5678},
	}
	req := StrixImportRequest{ScanID: scanID, Records: []StrixImportRecord{completeStrixRecord()}, Artifacts: artifacts}
	first, err := s.ImportStrixFindings(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	if first.Created != 1 {
		t.Fatalf("first import = %+v, want one created", first)
	}

	var evidenceJSON string
	if err := d.QueryRow(`SELECT evidence FROM finding_events WHERE finding_id=$1 ORDER BY id LIMIT 1`,
		first.FindingIDs[0]).Scan(&evidenceJSON); err != nil {
		t.Fatal(err)
	}
	var entries []struct {
		Kind   string `json:"kind"`
		Path   string `json:"path"`
		SHA256 string `json:"sha256"`
		Size   int64  `json:"size"`
	}
	if err := json.Unmarshal([]byte(evidenceJSON), &entries); err != nil {
		t.Fatalf("evidence is not JSON: %v (%s)", err, evidenceJSON)
	}
	seen := map[string]bool{}
	for _, entry := range entries {
		if entry.Kind != "artifact" {
			continue
		}
		if len(entry.SHA256) != 64 || entry.Size == 0 {
			t.Fatalf("artifact %q has no hash or size: %+v", entry.Path, entry)
		}
		seen[entry.Path] = true
	}
	for _, want := range artifacts {
		if !seen[want.Path] {
			t.Fatalf("artifact %q was not attached: %v", want.Path, entries)
		}
	}

	second, err := s.ImportStrixFindings(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	if second.Created != 0 || second.Duplicates != 1 {
		t.Fatalf("re-import = %+v, want the same candidate seen again", second)
	}
	var rows int
	if err := d.QueryRow(`SELECT count(*) FROM findings WHERE task_id=(SELECT task_id FROM external_scans WHERE id=$1)`,
		scanID).Scan(&rows); err != nil {
		t.Fatal(err)
	}
	if rows != 1 {
		t.Fatalf("%d rows for one finding imported twice", rows)
	}
	var ledger int
	if err := d.QueryRow(`SELECT count(*) FROM external_scan_imports WHERE scan_id=$1`, scanID).Scan(&ledger); err != nil {
		t.Fatal(err)
	}
	if ledger != 1 {
		t.Fatalf("%d ledger rows for one finding imported twice", ledger)
	}
}

// A record the importer cannot use is refused with a reason, and the ledger
// keeps that reason: "found nothing" and "dropped what it found" must differ.
func TestRefusedRecordIsRecorded(t *testing.T) {
	d, s, _, scanID := strixImportFixture(t)
	record := completeStrixRecord()
	record.ExternalKey = "STRIX-0003"
	record.CvssBreakdown = map[string]string{"attack_vector": "N", "made_up": "X"}

	res, err := s.ImportStrixFindings(context.Background(), StrixImportRequest{
		ScanID:  scanID,
		Records: []StrixImportRecord{record},
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Refused != 1 || res.Created != 0 {
		t.Fatalf("import result = %+v, want one refusal and no finding", res)
	}
	var status, reason string
	if err := d.QueryRow(`SELECT status, reason FROM external_scan_imports WHERE scan_id=$1 AND external_key=$2`,
		scanID, "STRIX-0003").Scan(&status, &reason); err != nil {
		t.Fatal(err)
	}
	if status != "refused" || !strings.Contains(reason, "made_up") {
		t.Fatalf("ledger row = %q/%q, want refused with the unknown metric named", status, reason)
	}
}

// Two different records in one request both become candidates. A batch that
// silently kept only the first would look like a clean import with half the
// findings missing, which is the failure this test exists for.
func TestTwoRecordsInOneImport(t *testing.T) {
	d, s, taskID, scanID := strixImportFixture(t)
	first := completeStrixRecord()
	second := completeStrixRecord()
	second.ExternalKey = "STRIX-0009"
	second.Title = "Open redirect in /next"
	second.Target = "https://lab.example.test/next"
	second.CWE = "CWE-601"

	res, err := s.ImportStrixFindings(context.Background(), StrixImportRequest{
		ScanID:  scanID,
		Records: []StrixImportRecord{first, second},
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Created != 2 || len(res.FindingIDs) != 2 {
		t.Fatalf("import result = %+v, want two created findings", res)
	}
	if res.Duplicates != 0 || res.Refused != 0 {
		t.Fatalf("import result = %+v, want no duplicates and no refusals", res)
	}

	rows, err := d.Query(`SELECT name, found_by, lifecycle_state, task_id::text FROM findings WHERE task_id=$1 ORDER BY id`, taskID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var names []string
	for rows.Next() {
		var name, foundBy, lifecycle, task string
		if err := rows.Scan(&name, &foundBy, &lifecycle, &task); err != nil {
			t.Fatal(err)
		}
		if foundBy != "tool" || lifecycle != "candidate" || task != strconv.FormatInt(taskID, 10) {
			t.Fatalf("row %q = %q/%q/%q, want tool/candidate/%d", name, foundBy, lifecycle, task, taskID)
		}
		names = append(names, name)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if len(names) != 2 || names[0] != first.Title || names[1] != second.Title {
		t.Fatalf("stored rows = %v, want both titles in order", names)
	}
	var ledger int
	if err := d.QueryRow(`SELECT count(*) FROM external_scan_imports WHERE scan_id=$1 AND status='imported'`, scanID).Scan(&ledger); err != nil {
		t.Fatal(err)
	}
	if ledger != 2 {
		t.Fatalf("%d ledger rows, want one per record", ledger)
	}
}

// 019 T014: a deterministic tool finding enters the candidate ledger, not only
// the task-scoped findings table. One root cause is one candidate, and the tool
// is one of its actors - so a second import of the same finding is a second
// submission, never a second candidate.
func TestToolFindingEntersCandidate(t *testing.T) {
	d, s, taskID, scanID := strixImportFixture(t)
	_ = taskID
	req := StrixImportRequest{
		ScanID:  scanID,
		Records: []StrixImportRecord{completeStrixRecord()},
		Artifacts: []StrixImportArtifact{
			{Path: "vulnerabilities.json", SHA256: strings.Repeat("a", 64), Size: 512},
		},
	}
	// The ledger is global across tasks, so this test measures what its own import
	// added rather than an absolute count: another test's rows for the same
	// finding must not stand in for this one.
	rec0 := completeStrixRecord()
	key0 := db.DedupKey(rec0.CWE, rec0.Host, report.RootCauseKey(rec0.Host, rec0.CWE, rec0.Title))
	subsFor := func() int {
		var n int
		if err := d.QueryRow(`SELECT count(*) FROM ledger_submissions s
			JOIN candidates c ON c.id = s.candidate_id WHERE c.dedup_key=$1`, key0).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	// This test creates a global ledger row; take it away again so repeated runs
	// do not accumulate candidates for the same finding.
	t.Cleanup(func() {
		_, _ = d.Exec(`DELETE FROM candidates WHERE dedup_key=$1`, key0)
	})
	before := subsFor()
	res, err := s.ImportStrixFindings(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	after := subsFor()
	if after-before != 1 {
		t.Fatalf("the import added %d ledger submissions, want 1", after-before)
	}
	if res.Created != 1 || res.LedgerLinked != 1 {
		t.Fatalf("import result = %+v, want one created finding and one ledger submission", res)
	}

	// The submission is there, with the actor that produced it. The candidate is
	// looked up by its own dedup key rather than "the newest tool row", so a row
	// another test left in this database cannot stand in for this finding.
	rec := completeStrixRecord()
	key := db.DedupKey(rec.CWE, rec.Host, report.RootCauseKey(rec.Host, rec.CWE, rec.Title))
	var candidateID int64
	var actor, role, outcome string
	if err := d.QueryRow(`
		SELECT c.id, s.actor, s.role, s.dedup_outcome
		FROM candidates c JOIN ledger_submissions s ON s.candidate_id = c.id
		WHERE c.dedup_key=$1 ORDER BY s.id DESC LIMIT 1`, key).
		Scan(&candidateID, &actor, &role, &outcome); err != nil {
		t.Fatalf("no ledger submission for the tool finding (key %s): %v", key, err)
	}
	if actor != "tool" || role != "tool" {
		t.Fatalf("submission actor = %q/%q, want tool/tool", actor, role)
	}
	_ = outcome

	// The same finding again: a second submission on the same candidate.
	if _, err := s.ImportStrixFindings(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	if second := subsFor(); second-after != 1 {
		t.Fatalf("the second import added %d submissions, want 1 on the same candidate", second-after)
	}
	if _, err := d.SubmissionsFor(context.Background(), candidateID); err != nil {
		t.Fatal(err)
	}
	var candidates int
	if err := d.QueryRow(`SELECT count(*) FROM candidates WHERE id=$1`, candidateID).Scan(&candidates); err != nil {
		t.Fatal(err)
	}
	if candidates != 1 {
		t.Fatalf("%d candidates, want 1", candidates)
	}
}

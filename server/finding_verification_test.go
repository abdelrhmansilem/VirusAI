package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	actool "github.com/Autumn-27/norma/tool"
	"github.com/abdelrhmansilem/virusai/db"
)

const verificationBody = "HTTP/1.1 200 OK\nuser   admin:\tx7\nend of dump"

func TestNormalizeEvidenceText(t *testing.T) {
	cases := map[string]string{
		"  a\t\tb\r\n c  ": "a b c",
		"Admin  User":      "Admin User", // case is kept
		"":                 "",
	}
	for in, want := range cases {
		if got := normalizeEvidenceText(in); got != want {
			t.Fatalf("normalize(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestShortQuoteCapsAtSixtyRunes(t *testing.T) {
	long := strings.Repeat("é", 100)
	if got := []rune(shortQuote(long)); len(got) != verificationNoteQuoteLen {
		t.Fatalf("shortQuote kept %d runes, want %d", len(got), verificationNoteQuoteLen)
	}
}

// verificationFixture returns a server with one finding whose traffic "a" is
// bound with the given role and whose response body is verificationBody.
func verificationFixture(t *testing.T, role string) (*Server, *db.RecordedFinding, func(string, string, string) *httptest.ResponseRecorder) {
	t.Helper()
	s, f, req := trafficEvidenceServer(t)
	seedServerEvidenceFlow(t, s, "a", []byte(verificationBody))
	// FR-007: a report is only accepted for a validated finding, and its body has
	// to cite the validation review. These tests are about what the report does
	// with proof-of-exploitation evidence, so the finding is driven there first.
	driveFindingToValidated(t, s, f.FindingID)
	if role != "" {
		base := fmt.Sprintf("/api/exploration/findings/%d/traffic", f.FindingID)
		w := req("POST", base, fmt.Sprintf(`{"traffic_refs":[{"traffic_id":"a","role":%q}]}`, role))
		if w.Code != 200 {
			t.Fatalf("bind: %d %s", w.Code, w.Body)
		}
	}
	return s, f, req
}

// updateReport calls update_finding_report with the node id, as the agent does.
func updateReport(t *testing.T, s *Server, nodeID int64, extra string) (string, bool) {
	t.Helper()
	// Cite the validation review, as the FR-007 guard requires.
	findingID, err := s.m.pg.FindingIDByNodeID(nodeID)
	if err != nil {
		t.Fatal(err)
	}
	var validationID int64
	if err := s.m.pg.QueryRow(`SELECT id FROM finding_reviews WHERE finding_id=$1 AND stage='validation' ORDER BY id DESC LIMIT 1`, findingID).Scan(&validationID); err != nil {
		t.Fatal(err)
	}
	in := fmt.Sprintf(`{"finding_id":%d,"report":"# report\n\nValidated by %s","evidence_version":null%s}`, nodeID, db.ReviewRef(validationID), extra)
	res, err := s.toolUpdateFindingReport().Call(context.Background(), json.RawMessage(in), &actool.ToolContext{})
	if err != nil {
		t.Fatal(err)
	}
	return res.Flatten(), res.IsError
}

func storedVerification(t *testing.T, s *Server, findingID int64) (status string, poe int, note, report string) {
	t.Helper()
	if err := s.m.pg.QueryRow(`SELECT verification_status, poe_level, verification_note, report FROM findings WHERE id=$1`, findingID).
		Scan(&status, &poe, &note, &report); err != nil {
		t.Fatal(err)
	}
	return
}

func TestVerificationNoBindingPOE4Unverified(t *testing.T) {
	s, f, _ := verificationFixture(t, "")
	msg, isErr := updateReport(t, s, f.NodeID, `,"poe_level":4,"evidence_quotes":["x7"]`)
	if isErr || !strings.Contains(msg, "verification: unverified - no proof traffic bound") {
		t.Fatalf("unexpected result: err=%v %q", isErr, msg)
	}
	status, poe, note, report := storedVerification(t, s, f.FindingID)
	if status != db.VerificationUnverified || poe != 4 || note != "no proof traffic bound" || report == "" {
		t.Fatalf("stored: status=%s poe=%d note=%q report=%q", status, poe, note, report)
	}
}

func TestVerificationProofPOE3MissingQuoteUnverified(t *testing.T) {
	s, f, _ := verificationFixture(t, "proof")
	msg, isErr := updateReport(t, s, f.NodeID, `,"poe_level":3,"evidence_quotes":["secret=999"]`)
	if isErr || !strings.Contains(msg, "warning:") {
		t.Fatalf("unexpected result: err=%v %q", isErr, msg)
	}
	status, _, note, report := storedVerification(t, s, f.FindingID)
	if status != db.VerificationUnverified || !strings.HasPrefix(note, "quote not found in bound evidence: secret=999") || report == "" {
		t.Fatalf("stored: status=%s note=%q report=%q", status, note, report)
	}
}

func TestVerificationProofPOE3ExactQuoteVerified(t *testing.T) {
	s, f, _ := verificationFixture(t, "verification")
	// The quote differs from the body only in whitespace runs: it must still match.
	msg, isErr := updateReport(t, s, f.NodeID, `,"poe_level":3,"evidence_quotes":["user admin:  x7"]`)
	if isErr || !strings.Contains(msg, "verification: verified (POE L3)") {
		t.Fatalf("unexpected result: err=%v %q", isErr, msg)
	}
	status, poe, note, _ := storedVerification(t, s, f.FindingID)
	if status != db.VerificationVerified || poe != 3 || note != "" {
		t.Fatalf("stored: status=%s poe=%d note=%q", status, poe, note)
	}
}

func TestVerificationShortQuoteUnverified(t *testing.T) {
	s, f, _ := verificationFixture(t, "proof")
	// "x7" is present in the body but below verificationMinQuoteRunes: it must not count.
	msg, isErr := updateReport(t, s, f.NodeID, `,"poe_level":3,"evidence_quotes":["x7"]`)
	if isErr || !strings.Contains(msg, "verification: unverified - evidence quote too short") {
		t.Fatalf("unexpected result: err=%v %q", isErr, msg)
	}
	status, _, note, _ := storedVerification(t, s, f.FindingID)
	if status != db.VerificationUnverified || note != "evidence quote too short" {
		t.Fatalf("stored: status=%s note=%q", status, note)
	}
}

func TestVerificationOldStyleCallUnverifiedWithoutError(t *testing.T) {
	s, f, _ := verificationFixture(t, "proof")
	msg, isErr := updateReport(t, s, f.NodeID, "")
	if isErr || !strings.Contains(msg, "verification: unverified") {
		t.Fatalf("unexpected result: err=%v %q", isErr, msg)
	}
	status, poe, _, report := storedVerification(t, s, f.FindingID)
	if status != db.VerificationUnverified || poe != 0 || report == "" {
		t.Fatalf("stored: status=%s poe=%d report=%q", status, poe, report)
	}
}

func TestVerificationUnreadableStoreNotAssessedReportSaved(t *testing.T) {
	s, f, _ := verificationFixture(t, "proof")
	// Remove the blobs behind the bound snapshot: the evidence store cannot open the body.
	if err := os.RemoveAll(filepath.Join(s.m.dir, "evidence")); err != nil {
		t.Fatal(err)
	}
	msg, isErr := updateReport(t, s, f.NodeID, `,"poe_level":3,"evidence_quotes":["user admin:  x7"]`)
	if isErr || !strings.Contains(msg, "verification: not_assessed") {
		t.Fatalf("unexpected result: err=%v %q", isErr, msg)
	}
	status, _, note, report := storedVerification(t, s, f.FindingID)
	if status != db.VerificationNotAssessed || !strings.HasPrefix(note, "evidence body unreadable") || report == "" {
		t.Fatalf("stored: status=%s note=%q report=%q", status, note, report)
	}
}

func TestVerificationRejectsOutOfRangePOE(t *testing.T) {
	s, f, _ := verificationFixture(t, "proof")
	msg, isErr := updateReport(t, s, f.NodeID, `,"poe_level":9`)
	if !isErr || !strings.Contains(msg, "invalid poe_level 9") {
		t.Fatalf("unexpected result: err=%v %q", isErr, msg)
	}
	if _, _, _, report := storedVerification(t, s, f.FindingID); report != "" {
		t.Fatal("report must not be written when the input is rejected")
	}
}

func TestVerificationColumnsExistWithHonestDefaults(t *testing.T) {
	s, f, _ := trafficEvidenceServer(t)
	var n int
	if err := s.m.pg.QueryRow(`SELECT count(*) FROM information_schema.columns
		WHERE table_name='findings' AND column_name IN ('poe_level','verification_status','verification_note')`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 3 {
		t.Fatalf("expected 3 verification columns, found %d", n)
	}
	// 023: the gate defaults to shadow, so a new row carries the verdict enforce
	// would have reached - not "unjudged", which is what off mode writes, and not
	// "verified", which nothing established.
	status, poe, note, _ := storedVerification(t, s, f.FindingID)
	if status != db.VerificationUnverified || poe != 0 || !strings.Contains(note, "shadow") {
		t.Fatalf("new row: status=%s poe=%d note=%q", status, poe, note)
	}
}

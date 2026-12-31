package server

// 020 T025: the critic gate over the two claims this phase rests on.
//
// The existing tests prove the store refuses when a gate tells it to (a stub
// gate) and that the judge's rules are what they are. Neither of them proves the
// real gate, wired to real captured bytes, ever says no. That is the gap these
// cases go after: each one is an attempt to get a finding filed with evidence
// that does not prove it, or to get one refused that does.

import (
	"context"
	"strconv"
	"strings"
	"testing"

	"github.com/abdelrhmansilem/virusai/db"
	"github.com/abdelrhmansilem/virusai/traffic"

	"path/filepath"
)

// criticServer is the smallest server that can record a finding with real
// traffic evidence: a task, a traffic store, and the evidence store the gate
// rides on.
func criticServer(t *testing.T) (*Server, int64, int64) {
	t.Helper()
	skipWithoutDSN(t)
	m, err := NewManager(t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { m.Close() })
	m.traffic, err = traffic.Open(filepath.Join(m.dir, "traffic"), ":0")
	if err != nil {
		t.Fatal(err)
	}
	task, err := m.CreateTask("critic gate "+t.Name(), "local", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	tid, err := strconv.ParseInt(task.ID, 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { m.pg.DeleteFindingsByTask(tid); m.pg.DeleteTask(tid) })
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	s := New(ctx, m, t.TempDir(), t.TempDir(), t.TempDir())
	s.archiveWG.Wait()
	<-s.side.done
	return s, tid, task.ExpID
}

func criticInput(tid, expID int64, poe int, quotes ...string) db.RecordFindingInput {
	return db.RecordFindingInput{
		TaskID: tid, ExplorationID: expID, Worker: "critic",
		VulnClass: "IDOR", Name: "Cross-tenant read", Severity: "high",
		Summary: "reading another tenant's invoice returned rows", PoELevel: poe, EvidenceQuotes: quotes,
	}
}

func criticRows(t *testing.T, s *Server, tid int64) int {
	t.Helper()
	var n int
	if err := s.m.pg.QueryRow(`SELECT count(*) FROM findings WHERE task_id=$1`, tid).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

const criticProof = "3 of 20 payload variants returned other-tenant invoice rows"

// seedTaskTraffic seeds an exchange attributed to a task, the way the proxy
// records it when a task routes its traffic through it.
func seedTaskTraffic(t *testing.T, s *Server, id string, body []byte, taskID int64) {
	t.Helper()
	if _, err := s.m.traffic.DB().Exec(`INSERT INTO exchanges(id,ts,host,method,url_template,url,status,content_type,req_len,resp_len,path,task_id) VALUES(?,1,'critic.local','POST','/','http://critic.local/',200,'application/octet-stream',0,?,'',?)`, id, len(body), taskID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.m.traffic.DB().Exec(`INSERT INTO exchange_bodies(id,req_head,resp_head,req_body,resp_body) VALUES(?,'POST / HTTP/1.1','HTTP/1.1 200 OK',?,?)`, id, []byte{}, body); err != nil {
		t.Fatal(err)
	}
}

func seedCriticTraffic(t *testing.T, s *Server, taskID int64) {
	t.Helper()
	seedTaskTraffic(t, s, "critic-proof", []byte(`{"note":"baseline ok"}`+"\n"+criticProof+"\n"+`{"end":true}`), taskID)
	seedTaskTraffic(t, s, "critic-decoy", []byte(`{"note":"a different response entirely"}`), taskID)
}

// Claim A, attempt 1: file a finding with a quote that appears nowhere in the
// bound response, in enforce mode. If the real gate is wired, no row exists.
func TestCriticEnforceRefusesAQuoteNotInTheBody(t *testing.T) {
	t.Setenv("VIRUSAI_FINDING_GATE", "enforce")
	s, tid, expID := criticServer(t)
	seedCriticTraffic(t, s, tid)
	in := criticInput(tid, expID, 3, "this sentence was never in any captured response")
	_, err := s.evidenceStore().Record(context.Background(), in, []db.TrafficRef{{TrafficID: "critic-proof", Role: "proof"}})
	if err == nil {
		t.Fatal("enforce mode filed a finding whose quote is in no bound body")
	}
	if !strings.Contains(err.Error(), "not filed") {
		t.Fatalf("refused for the wrong reason: %v", err)
	}
	if n := criticRows(t, s, tid); n != 0 {
		t.Fatalf("%d rows exist after an enforce refusal", n)
	}
}

// Claim B, attempt 1: bind the response that proves nothing and quote the
// response that proves it. The quote is real, but not in the bound body.
func TestCriticEnforceRefusesAQuoteFromAnotherExchange(t *testing.T) {
	t.Setenv("VIRUSAI_FINDING_GATE", "enforce")
	s, tid, expID := criticServer(t)
	seedCriticTraffic(t, s, tid)
	in := criticInput(tid, expID, 3, criticProof)
	_, err := s.evidenceStore().Record(context.Background(), in, []db.TrafficRef{{TrafficID: "critic-decoy", Role: "proof"}})
	if err == nil {
		t.Fatal("a quote lifted from a different exchange was accepted")
	}
	if n := criticRows(t, s, tid); n != 0 {
		t.Fatalf("%d rows written for a quote that is not in the bound body", n)
	}
}

// Claim A, attempt 2: the same payload with the right binding must be filed and
// must be recorded as verified, not merely accepted.
func TestCriticEnforceFilesABoundQuote(t *testing.T) {
	t.Setenv("VIRUSAI_FINDING_GATE", "enforce")
	s, tid, expID := criticServer(t)
	seedCriticTraffic(t, s, tid)
	in := criticInput(tid, expID, 3, criticProof)
	out, err := s.evidenceStore().Record(context.Background(), in, []db.TrafficRef{{TrafficID: "critic-proof", Role: "proof"}})
	if err != nil {
		t.Fatalf("a bound, exact quote was refused: %v", err)
	}
	f, err := s.m.pg.GetFinding(out.FindingID)
	if err != nil || f == nil {
		t.Fatal(err)
	}
	if f.VerificationStatus != db.VerificationVerified {
		t.Fatalf("verification_status = %q, want verified", f.VerificationStatus)
	}
}

// Claim A, attempt 3: shadow mode must write the row and say what enforce would
// have done, or the mode cannot be used to measure the gate before turning it on.
func TestCriticShadowWritesAndSaysEnforceWouldRefuse(t *testing.T) {
	t.Setenv("VIRUSAI_FINDING_GATE", "shadow")
	s, tid, expID := criticServer(t)
	seedCriticTraffic(t, s, tid)
	in := criticInput(tid, expID, 3, "not in the body either")
	out, err := s.evidenceStore().Record(context.Background(), in, []db.TrafficRef{{TrafficID: "critic-proof", Role: "proof"}})
	if err != nil {
		t.Fatalf("shadow mode refused a finding: %v", err)
	}
	f, err := s.m.pg.GetFinding(out.FindingID)
	if err != nil || f == nil {
		t.Fatal(err)
	}
	if !strings.Contains(f.VerificationNote, "shadow") || !strings.Contains(f.VerificationNote, "enforce would have refused") {
		t.Fatalf("shadow verdict does not say what enforce would have done: %q", f.VerificationNote)
	}
}

// Claim A, attempt 4: off mode runs no gate. The finding is written and carries
// no verdict, which is what the old behaviour was.
func TestCriticOffWritesWithNoVerdict(t *testing.T) {
	t.Setenv("VIRUSAI_FINDING_GATE", "off")
	s, tid, expID := criticServer(t)
	seedCriticTraffic(t, s, tid)
	in := criticInput(tid, expID, 3, "not in the body")
	out, err := s.evidenceStore().Record(context.Background(), in, []db.TrafficRef{{TrafficID: "critic-proof", Role: "proof"}})
	if err != nil {
		t.Fatalf("off mode refused a finding: %v", err)
	}
	f, err := s.m.pg.GetFinding(out.FindingID)
	if err != nil || f == nil {
		t.Fatal(err)
	}
	// T025 fix 1: the row says nobody judged it, so it cannot be read as a row
	// the gate refused, or as a row it passed.
	if f.VerificationStatus != db.VerificationUnjudged {
		t.Fatalf("off mode wrote %q, want %q", f.VerificationStatus, db.VerificationUnjudged)
	}
	if strings.Contains(f.VerificationNote, "shadow") || strings.Contains(f.VerificationNote, "refused") {
		t.Fatalf("off mode note reads like a verdict: %q", f.VerificationNote)
	}
}

// Claim A, attempt 5: no proof traffic at all, and a POE below the floor, are
// both refusals rather than silent passes.
func TestCriticEnforceRefusesNoProofAndLowPOE(t *testing.T) {
	t.Setenv("VIRUSAI_FINDING_GATE", "enforce")
	s, tid, expID := criticServer(t)
	seedCriticTraffic(t, s, tid)

	// A baseline binding is not a proof binding.
	if _, err := s.evidenceStore().Record(context.Background(), criticInput(tid, expID, 3, criticProof), []db.TrafficRef{{TrafficID: "critic-proof", Role: "baseline"}}); err == nil {
		t.Fatal("a finding with no proof binding was filed in enforce mode")
	}
	// POE below L3 is not proof either, even with a real quote and binding.
	if _, err := s.evidenceStore().Record(context.Background(), criticInput(tid, expID, 2, criticProof), []db.TrafficRef{{TrafficID: "critic-proof", Role: "proof"}}); err == nil {
		t.Fatal("a POE L2 finding was filed in enforce mode")
	}
	if n := criticRows(t, s, tid); n != 0 {
		t.Fatalf("%d rows written for evidence that does not prove the claim", n)
	}
}

// Claim B, attempt 2: a quote shorter than the floor is not evidence, even when
// it does appear in the bound body.
func TestCriticEnforceRefusesAShortQuote(t *testing.T) {
	t.Setenv("VIRUSAI_FINDING_GATE", "enforce")
	s, tid, expID := criticServer(t)
	seedTaskTraffic(t, s, "critic-short", []byte(`{"a":1}`), tid)
	if _, err := s.evidenceStore().Record(context.Background(), criticInput(tid, expID, 3, `{"a":1}`), []db.TrafficRef{{TrafficID: "critic-short", Role: "proof"}}); err == nil {
		t.Fatal("a quote below the minimum length was accepted as proof")
	}
	if n := criticRows(t, s, tid); n != 0 {
		t.Fatalf("%d rows written for a short quote", n)
	}
}

// Claim B, attempt 3: bind an exchange captured for another task. The quote is
// real and it is in the body - what is wrong is whose evidence it is - so this
// must be refused for that reason and not because the quote failed to bind.
func TestCriticCrossTaskTrafficBinding(t *testing.T) {
	t.Setenv("VIRUSAI_FINDING_GATE", "enforce")
	s, tid, expID := criticServer(t)
	other, err := s.m.CreateTask("critic other task "+t.Name(), "local", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	otherID, _ := strconv.ParseInt(other.ID, 10, 64)
	t.Cleanup(func() { s.m.pg.DeleteFindingsByTask(otherID); s.m.pg.DeleteTask(otherID) })
	seedTaskTraffic(t, s, "critic-foreign", []byte(`{"note":"captured elsewhere"}`+"\n"+criticProof), otherID)

	// The owning task can file it.
	if _, err := s.evidenceStore().Record(context.Background(), criticInput(otherID, other.ExpID, 3, criticProof), []db.TrafficRef{{TrafficID: "critic-foreign", Role: "proof"}}); err != nil {
		t.Fatalf("the owning task could not file its own evidence: %v", err)
	}

	// This task cannot, with the same quote and the same bytes.
	_, err = s.evidenceStore().Record(context.Background(), criticInput(tid, expID, 3, criticProof), []db.TrafficRef{{TrafficID: "critic-foreign", Role: "proof"}})
	if err == nil {
		t.Fatal("a finding filed another task's captured exchange as its own proof")
	}
	if !strings.Contains(err.Error(), "traffic_belongs_to_another_task") {
		t.Fatalf("refused, but not for the attribution reason: %v", err)
	}
	if n := criticRows(t, s, tid); n != 0 {
		t.Fatalf("%d rows written for another task's evidence", n)
	}
}

// Claim B, attempt 4: an exchange with no task attribution is engine-global
// history. Nothing shows it was captured for this task, so it cannot verify it.
func TestCriticUnattributedTrafficIsRefused(t *testing.T) {
	t.Setenv("VIRUSAI_FINDING_GATE", "enforce")
	s, tid, expID := criticServer(t)
	seedServerEvidenceFlow(t, s, "critic-unattributed", []byte(`{"note":"no task"}`+"\n"+criticProof))
	_, err := s.evidenceStore().Record(context.Background(), criticInput(tid, expID, 3, criticProof), []db.TrafficRef{{TrafficID: "critic-unattributed", Role: "proof"}})
	if err == nil {
		t.Fatal("unattributed traffic verified a task-scoped finding")
	}
	if !strings.Contains(err.Error(), "traffic_not_attributed") {
		t.Fatalf("refused, but not for the attribution reason: %v", err)
	}
	if n := criticRows(t, s, tid); n != 0 {
		t.Fatalf("%d rows written for unattributed evidence", n)
	}
}

// T025 fix 2: evidence from another engagement is not background for this one,
// not even as a supporting binding. Context that is needed goes in the notes.
func TestCriticSupportingEvidenceFromAnotherTaskRefused(t *testing.T) {
	t.Setenv("VIRUSAI_FINDING_GATE", "enforce")
	s, tid, expID := criticServer(t)
	other, err := s.m.CreateTask("critic supporting "+t.Name(), "local", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	otherID, _ := strconv.ParseInt(other.ID, 10, 64)
	t.Cleanup(func() { s.m.pg.DeleteFindingsByTask(otherID); s.m.pg.DeleteTask(otherID) })
	seedTaskTraffic(t, s, "critic-foreign-baseline", []byte(`{"note":"another engagement"}`), otherID)
	seedCriticTraffic(t, s, tid)

	// A proof of our own, plus a baseline captured for the other task.
	_, err = s.evidenceStore().Record(context.Background(), criticInput(tid, expID, 3, criticProof), []db.TrafficRef{
		{TrafficID: "critic-proof", Role: "proof"},
		{TrafficID: "critic-foreign-baseline", Role: "baseline"},
	})
	if err == nil {
		t.Fatal("another task's capture was accepted as supporting evidence")
	}
	if !strings.Contains(err.Error(), "traffic_belongs_to_another_task") {
		t.Fatalf("refused, but not for the attribution reason: %v", err)
	}
	if n := criticRows(t, s, tid); n != 0 {
		t.Fatalf("%d rows written with another engagement's evidence", n)
	}
}

// T025 fix 3: "cannot check" is a refusal with its own reason, never a pass.
func TestCriticAttributionUnavailableIsRefused(t *testing.T) {
	s, tid, _ := criticServer(t)
	s.m.traffic = nil
	status, note := s.evidenceAttribution(tid, []db.PreparedTrafficEvidence{{Ref: db.TrafficRef{TrafficID: "critic-proof", Role: "proof"}}})
	if status != db.VerificationUnverified {
		t.Fatalf("status = %q, want unverified", status)
	}
	if !strings.Contains(note, "traffic_attribution_unavailable") {
		t.Fatalf("note does not name the reason: %q", note)
	}
}

// A row that is not in the store has unknown attribution, which is a refusal and
// not the same fact as a row attributed to no task.
func TestCriticMissingExchangeIsNotSkipped(t *testing.T) {
	s, tid, _ := criticServer(t)
	status, note := s.evidenceAttribution(tid, []db.PreparedTrafficEvidence{{Ref: db.TrafficRef{TrafficID: "never-captured", Role: "proof"}}})
	if status != db.VerificationUnverified {
		t.Fatalf("status = %q, want unverified", status)
	}
	if !strings.Contains(note, "traffic_not_attributed") {
		t.Fatalf("note does not name the reason: %q", note)
	}
}

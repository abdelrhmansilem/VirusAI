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

func seedCriticTraffic(t *testing.T, s *Server) {
	t.Helper()
	seedServerEvidenceFlow(t, s, "critic-proof", []byte(`{"note":"baseline ok"}`+"\n"+criticProof+"\n"+`{"end":true}`))
	seedServerEvidenceFlow(t, s, "critic-decoy", []byte(`{"note":"a different response entirely"}`))
}

// Claim A, attempt 1: file a finding with a quote that appears nowhere in the
// bound response, in enforce mode. If the real gate is wired, no row exists.
func TestCriticEnforceRefusesAQuoteNotInTheBody(t *testing.T) {
	t.Setenv("VIRUSAI_FINDING_GATE", "enforce")
	s, tid, expID := criticServer(t)
	seedCriticTraffic(t, s)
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
	seedCriticTraffic(t, s)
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
	seedCriticTraffic(t, s)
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
	seedCriticTraffic(t, s)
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
	seedCriticTraffic(t, s)
	in := criticInput(tid, expID, 3, "not in the body")
	out, err := s.evidenceStore().Record(context.Background(), in, []db.TrafficRef{{TrafficID: "critic-proof", Role: "proof"}})
	if err != nil {
		t.Fatalf("off mode refused a finding: %v", err)
	}
	f, err := s.m.pg.GetFinding(out.FindingID)
	if err != nil || f == nil {
		t.Fatal(err)
	}
	if strings.Contains(f.VerificationNote, "shadow") || f.VerificationStatus == db.VerificationVerified {
		t.Fatalf("off mode wrote a verdict: status=%q note=%q", f.VerificationStatus, f.VerificationNote)
	}
}

// Claim A, attempt 5: no proof traffic at all, and a POE below the floor, are
// both refusals rather than silent passes.
func TestCriticEnforceRefusesNoProofAndLowPOE(t *testing.T) {
	t.Setenv("VIRUSAI_FINDING_GATE", "enforce")
	s, tid, expID := criticServer(t)
	seedCriticTraffic(t, s)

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
	seedServerEvidenceFlow(t, s, "critic-short", []byte(`{"a":1}`))
	if _, err := s.evidenceStore().Record(context.Background(), criticInput(tid, expID, 3, `{"a":1}`), []db.TrafficRef{{TrafficID: "critic-short", Role: "proof"}}); err == nil {
		t.Fatal("a quote below the minimum length was accepted as proof")
	}
	if n := criticRows(t, s, tid); n != 0 {
		t.Fatalf("%d rows written for a short quote", n)
	}
}

// Claim B, attempt 3: bind a real exchange captured while another task was
// running. If the store scopes traffic by task this is refused; if it is not,
// the gate verifies a finding against bytes the task never captured, and that
// limit belongs in the verdict record.
func TestCriticCrossTaskTrafficBinding(t *testing.T) {
	t.Setenv("VIRUSAI_FINDING_GATE", "enforce")
	s, tid, expID := criticServer(t)
	seedCriticTraffic(t, s)
	// A second task, whose finding the exchange was really captured for.
	other, err := s.m.CreateTask("critic other task "+t.Name(), "local", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	otherID, _ := strconv.ParseInt(other.ID, 10, 64)
	t.Cleanup(func() { s.m.pg.DeleteFindingsByTask(otherID); s.m.pg.DeleteTask(otherID) })
	base := s.evidenceStore()
	if _, err := base.Record(context.Background(), criticInput(otherID, other.ExpID, 3, criticProof), []db.TrafficRef{{TrafficID: "critic-proof", Role: "proof"}}); err != nil {
		t.Fatal(err)
	}

	out, err := s.evidenceStore().Record(context.Background(), criticInput(tid, expID, 3, criticProof), []db.TrafficRef{{TrafficID: "critic-proof", Role: "proof"}})
	if err == nil {
		// Not refused: record the limit rather than pretending the claim holds.
		t.Logf("LIMIT: task %d filed a finding on traffic bound first by task %d (finding %d); the evidence store scopes traffic by id, not by task", tid, otherID, out.FindingID)
	}
}

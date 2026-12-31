package evidence

import (
	"context"
	"strings"
	"testing"

	"github.com/abdelrhmansilem/virusai/db"
)

// stubGate is the false-positive gate as the store sees it: a verdict, or a
// refusal that must stop the write.
type stubGate struct {
	verdict Verdict
	err     error
	calls   int
	sawIn   db.RecordFindingInput
	sawPrep int
}

func (g *stubGate) Verdict(_ context.Context, prepared []db.PreparedTrafficEvidence, in db.RecordFindingInput) (Verdict, error) {
	g.calls++
	g.sawIn = in
	g.sawPrep = len(prepared)
	return g.verdict, g.err
}

func gateStore(t *testing.T) (*Store, db.RecordFindingInput) {
	t.Helper()
	store, in, _ := evidenceFixture(t)
	in.PoELevel = 3
	in.EvidenceQuotes = []string{"3 of 20 payload variants returned other-tenant rows"}
	return store, in
}

func countFindings(t *testing.T, s *Store, taskID int64) int {
	t.Helper()
	var n int
	if err := s.DB.QueryRow(`SELECT count(*) FROM findings WHERE task_id=$1`, taskID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// T015 TestEnforceRefusesBeforeWrite: a refusal leaves no finding behind.
func TestEnforceRefusesBeforeWrite(t *testing.T) {
	store, in := gateStore(t)
	gate := &stubGate{verdict: Verdict{Status: db.VerificationUnverified, Note: "no proof traffic bound", Refuse: "the finding was not filed: the false-positive gate could not verify it"}}
	store.SetGate(gate)

	_, err := store.Record(context.Background(), in, nil)
	if err == nil {
		t.Fatal("an enforce refusal returned no error")
	}
	if !strings.Contains(err.Error(), "not filed") {
		t.Fatalf("the refusal is not the gate's: %v", err)
	}
	if n := countFindings(t, store, in.TaskID); n != 0 {
		t.Fatalf("%d findings were written despite the refusal", n)
	}
	if gate.calls != 1 {
		t.Fatalf("gate called %d times, want 1", gate.calls)
	}
	if gate.sawIn.PoELevel != 3 || len(gate.sawIn.EvidenceQuotes) != 1 {
		t.Fatalf("the gate did not receive what the payload carried: poe=%d quotes=%v", gate.sawIn.PoELevel, gate.sawIn.EvidenceQuotes)
	}
}

// T015 TestShadowRecordsOnly: the finding is written and carries the verdict.
func TestShadowRecordsOnly(t *testing.T) {
	store, in := gateStore(t)
	store.SetGate(&stubGate{verdict: Verdict{Status: db.VerificationUnverified, Note: "no proof traffic bound (shadow mode: enforce would have refused this finding)"}})

	out, err := store.Record(context.Background(), in, nil)
	if err != nil {
		t.Fatalf("shadow mode refused a finding: %v", err)
	}
	f, err := store.DB.GetFinding(out.FindingID)
	if err != nil || f == nil {
		t.Fatal(err)
	}
	if f.VerificationStatus != db.VerificationUnverified {
		t.Fatalf("verification_status = %q, want unverified", f.VerificationStatus)
	}
	if !strings.Contains(f.VerificationNote, "shadow") {
		t.Fatalf("verification_note does not say it was a shadow verdict: %q", f.VerificationNote)
	}
	if f.PoELevel != 3 {
		t.Fatalf("poe_level = %d, want the declared 3", f.PoELevel)
	}
}

// T015 TestNotAssessedPolicy: a gate that could not decide is recorded as
// not_assessed and is never mistaken for verified.
func TestNotAssessedPolicy(t *testing.T) {
	store, in := gateStore(t)
	store.SetGate(&stubGate{verdict: Verdict{Status: db.VerificationNotAssessed, Note: "evidence body unreadable"}})
	out, err := store.Record(context.Background(), in, nil)
	if err != nil {
		t.Fatal(err)
	}
	f, err := store.DB.GetFinding(out.FindingID)
	if err != nil || f == nil {
		t.Fatal(err)
	}
	if f.VerificationStatus != db.VerificationNotAssessed {
		t.Fatalf("verification_status = %q, want not_assessed", f.VerificationStatus)
	}
}

// T015 TestValidQuoteWrites: a verified finding is written, and stays verified.
func TestValidQuoteWrites(t *testing.T) {
	store, in := gateStore(t)
	store.SetGate(&stubGate{verdict: Verdict{Status: db.VerificationVerified}})
	out, err := store.Record(context.Background(), in, nil)
	if err != nil {
		t.Fatal(err)
	}
	f, err := store.DB.GetFinding(out.FindingID)
	if err != nil || f == nil {
		t.Fatal(err)
	}
	if f.VerificationStatus != db.VerificationVerified {
		t.Fatalf("verification_status = %q, want verified", f.VerificationStatus)
	}
}

// A gate that cannot decide at all (a broken store) is a refusal, not a pass.
func TestGateErrorRefusesTheWrite(t *testing.T) {
	store, in := gateStore(t)
	store.SetGate(&stubGate{err: context.DeadlineExceeded})
	if _, err := store.Record(context.Background(), in, nil); err == nil {
		t.Fatal("a gate error wrote the finding anyway")
	}
	if n := countFindings(t, store, in.TaskID); n != 0 {
		t.Fatalf("%d findings written after a gate error", n)
	}
}

// With no gate installed (off mode) every finding is written unassessed.
func TestNoGateWritesUnassessed(t *testing.T) {
	store, in := gateStore(t)
	out, err := store.Record(context.Background(), in, nil)
	if err != nil {
		t.Fatal(err)
	}
	f, err := store.DB.GetFinding(out.FindingID)
	if err != nil || f == nil {
		t.Fatal(err)
	}
	// T025 fix 1: a row nobody judged says so. It is not "unverified" (a verdict
	// someone reached) and not "not_assessed" (the gate tried and could not decide).
	if f.VerificationStatus != db.VerificationUnjudged {
		t.Fatalf("off mode wrote %q, want %q", f.VerificationStatus, db.VerificationUnjudged)
	}
	if !strings.Contains(f.VerificationNote, "gate was off") {
		t.Fatalf("off mode note does not say the gate was off: %q", f.VerificationNote)
	}
}

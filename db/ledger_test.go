package db

import (
	"context"
	"errors"
	"sync"
	"testing"
)

// TestLedgerThreeActorsOneCandidate is SC-003: three actors surface the same root
// cause and the ledger holds one candidate with three submissions.
func TestLedgerThreeActorsOneCandidate(t *testing.T) {
	d, _ := openBackfillTestDB(t)
	ctx := context.Background()

	in := CandidateSubmission{
		Class:     "sqli",
		Target:    "https://app.example/search",
		RootCause: "the q parameter is concatenated into the query",
		OwnerRole: "family-injection",
		Evidence:  []string{"evidence/req-1.txt"},
	}
	actors := []struct{ actor, role string }{
		{"recon-a", "recon"},
		{"family-injection-b", "family-injection"},
		{"code-auditor-c", "code-auditor"},
	}
	var ids []int64
	outcomes := make([]string, 0, len(actors))
	for _, a := range actors {
		sub := in
		sub.Actor, sub.Role = a.actor, a.role
		got, err := d.SubmitCandidate(ctx, sub)
		if err != nil {
			t.Fatalf("submit as %s: %v", a.actor, err)
		}
		ids = append(ids, got.CandidateID)
		outcomes = append(outcomes, got.Outcome)
	}

	for i, id := range ids {
		if id != ids[0] {
			t.Fatalf("actor %d landed on candidate %d, the first landed on %d", i, id, ids[0])
		}
	}
	wantOutcomes := []string{DedupNew, DedupDuplicate, DedupDuplicate}
	for i := range wantOutcomes {
		if outcomes[i] != wantOutcomes[i] {
			t.Errorf("actor %d outcome: want %q, got %q", i, wantOutcomes[i], outcomes[i])
		}
	}

	var candidates int
	if err := d.QueryRowContext(ctx, `SELECT count(*) FROM candidates`).Scan(&candidates); err != nil {
		t.Fatal(err)
	}
	if candidates != 1 {
		t.Fatalf("candidates: want 1, got %d", candidates)
	}
	subs, err := d.SubmissionsFor(ctx, ids[0])
	if err != nil {
		t.Fatal(err)
	}
	if len(subs) != 3 {
		t.Fatalf("submissions: want 3, got %d", len(subs))
	}
	if subs[0].Actor != "recon-a" || subs[1].Actor != "family-injection-b" || subs[2].Actor != "code-auditor-c" {
		t.Errorf("submissions are not in arrival order: %+v", subs)
	}
}

// A root cause that differs in one field is a different candidate: a false merge
// would silently drop a finding.
func TestLedgerDoesNotMergeDifferentRootCauses(t *testing.T) {
	d, _ := openBackfillTestDB(t)
	ctx := context.Background()

	base := CandidateSubmission{Class: "sqli", Target: "https://app.example/search", Actor: "recon-a"}
	first := base
	first.RootCause = "the q parameter is concatenated into the query"
	second := base
	second.RootCause = "the id parameter is concatenated into the query"
	third := base
	third.RootCause = "the q parameter is concatenated into the query" // same as the first
	third.Target = "https://app.example/other"

	a, err := d.SubmitCandidate(ctx, first)
	if err != nil {
		t.Fatal(err)
	}
	b, err := d.SubmitCandidate(ctx, second)
	if err != nil {
		t.Fatal(err)
	}
	c, err := d.SubmitCandidate(ctx, third)
	if err != nil {
		t.Fatal(err)
	}
	if a.CandidateID == b.CandidateID {
		t.Error("a different root cause merged into the first candidate")
	}
	if a.CandidateID == c.CandidateID {
		t.Error("the same root cause on a different target merged into the first candidate")
	}
}

// Case and spacing in the class and root cause do not create a second candidate,
// because two agents typing the same thing differently found the same thing.
func TestLedgerNormalisesText(t *testing.T) {
	d, _ := openBackfillTestDB(t)
	ctx := context.Background()

	first, err := d.SubmitCandidate(ctx, CandidateSubmission{
		Class: "SQLi", Target: "https://app.example/search", RootCause: "Unparameterised   q", Actor: "recon-a",
	})
	if err != nil {
		t.Fatal(err)
	}
	second, err := d.SubmitCandidate(ctx, CandidateSubmission{
		Class: "sqli", Target: "https://app.example/search", RootCause: "unparameterised q", Actor: "recon-b",
	})
	if err != nil {
		t.Fatal(err)
	}
	if first.CandidateID != second.CandidateID {
		t.Fatalf("case and spacing created a second candidate: %d vs %d", first.CandidateID, second.CandidateID)
	}
}

// Two actors arriving together must still produce one candidate. The UNIQUE
// constraint and ON CONFLICT DO NOTHING are what make this hold, so the test
// drives them concurrently rather than in sequence.
func TestLedgerConcurrentSubmissions(t *testing.T) {
	d, _ := openBackfillTestDB(t)
	ctx := context.Background()

	const actors = 8
	var wg sync.WaitGroup
	ids := make([]int64, actors)
	errs := make([]error, actors)
	for i := 0; i < actors; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			got, err := d.SubmitCandidate(ctx, CandidateSubmission{
				Class: "sqli", Target: "https://app.example/search",
				RootCause: "the q parameter is concatenated into the query",
				Actor:     "actor-" + string(rune('a'+i)),
			})
			if err != nil {
				errs[i] = err
				return
			}
			ids[i] = got.CandidateID
		}(i)
	}
	wg.Wait()

	for i, err := range errs {
		if err != nil {
			t.Fatalf("actor %d: %v", i, err)
		}
	}
	for i := 1; i < actors; i++ {
		if ids[i] != ids[0] {
			t.Fatalf("concurrent submissions split across candidates: %d vs %d", ids[0], ids[i])
		}
	}
	var candidates, submissions int
	if err := d.QueryRowContext(ctx, `SELECT count(*) FROM candidates`).Scan(&candidates); err != nil {
		t.Fatal(err)
	}
	if err := d.QueryRowContext(ctx, `SELECT count(*) FROM ledger_submissions`).Scan(&submissions); err != nil {
		t.Fatal(err)
	}
	if candidates != 1 || submissions != actors {
		t.Fatalf("want 1 candidate and %d submissions, got %d and %d", actors, candidates, submissions)
	}
}

// A submission that cannot identify a candidate is refused rather than recorded
// as a nameless row.
func TestLedgerRefusesAnIncompleteSubmission(t *testing.T) {
	d, _ := openBackfillTestDB(t)
	ctx := context.Background()

	cases := map[string]CandidateSubmission{
		"no class":      {Target: "https://app.example", RootCause: "x", Actor: "a"},
		"no target":     {Class: "sqli", RootCause: "x", Actor: "a"},
		"no root cause": {Class: "sqli", Target: "https://app.example", Actor: "a"},
		"no actor":      {Class: "sqli", Target: "https://app.example", RootCause: "x"},
	}
	for name, in := range cases {
		if _, err := d.SubmitCandidate(ctx, in); !errors.Is(err, ErrIncompleteSubmission) && err == nil {
			t.Errorf("%s: submission was accepted", name)
		}
	}
	var n int
	if err := d.QueryRowContext(ctx, `SELECT count(*) FROM candidates`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("a refused submission left %d candidate rows", n)
	}
}

package db

import (
	"context"
	"testing"
)

// seedLedger builds a small ledger with plain inserts, so this test reads the
// tables migration 0019 created and does not depend on the submit path: two root
// causes, one of them reached by two actors and reported against two targets.
func seedLedger(t *testing.T, d *DB) {
	t.Helper()
	ctx := context.Background()
	type seed struct {
		key, class, target, rootCause, actor string
		outcome                              string
	}
	rows := []seed{
		{"k-1", "sqli", "https://app.example/search", "the q parameter is concatenated", "recon-a", "new"},
		{"k-1", "sqli", "https://app.example/search", "the q parameter is concatenated", "family-injection-b", "duplicate"},
		{"k-2", "sqli", "https://app.example/filter", "the q parameter is concatenated", "code-auditor-c", "new"},
		{"k-3", "idor", "https://app.example/invoices/2", "the invoice id is not ownership-checked", "family-access-auth-d", "new"},
	}
	for _, r := range rows {
		var id int64
		if err := d.QueryRowContext(ctx, `
INSERT INTO candidates(dedup_key, class, target, root_cause, owner_role)
VALUES ($1, $2, $3, $4, '') ON CONFLICT (dedup_key) DO UPDATE SET updated_at=now() RETURNING id`,
			r.key, r.class, r.target, r.rootCause).Scan(&id); err != nil {
			t.Fatalf("seed candidate %s: %v", r.key, err)
		}
		if _, err := d.ExecContext(ctx, `
INSERT INTO ledger_submissions(candidate_id, actor, role, dedup_outcome) VALUES ($1, $2, 'recon', $3)`,
			id, r.actor, r.outcome); err != nil {
			t.Fatalf("seed submission %s: %v", r.actor, err)
		}
	}
}

// The manager's question is "what did we find, and who found it twice", so the
// ledger groups by root cause and keeps every actor attached.
func TestLedgerGroupsByRootCause(t *testing.T) {
	d, _ := openBackfillTestDB(t)
	seedLedger(t, d)

	view, err := d.ListLedgerByRootCause(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(view.Groups) != 2 {
		t.Fatalf("groups: want 2, got %d (%+v)", len(view.Groups), view.Groups)
	}
	if view.TotalCandidates != 3 {
		t.Errorf("total_candidates: want 3, got %d", view.TotalCandidates)
	}
	if view.TotalSubmissions != 4 {
		t.Errorf("total_submissions: want 4, got %d", view.TotalSubmissions)
	}

	// Groups are ordered by root cause, so a reader sees a stable list.
	if view.Groups[0].RootCause != "the invoice id is not ownership-checked" {
		t.Errorf("first group is %q", view.Groups[0].RootCause)
	}
	sqli := view.Groups[1]
	if len(sqli.Candidates) != 2 {
		t.Fatalf("the sqli group holds %d candidates, want 2 (one per target)", len(sqli.Candidates))
	}
	// The candidate reached by two actors carries both, in arrival order.
	if got := len(sqli.Candidates[0].Submissions); got != 2 {
		t.Errorf("first sqli candidate has %d submissions, want 2", got)
	}
	if sqli.Candidates[0].Submissions[0].Actor != "recon-a" {
		t.Errorf("submissions are not in arrival order: %+v", sqli.Candidates[0].Submissions)
	}
	// Every candidate carries the shape a view needs, including the empty slices
	// a first-day ledger would have.
	if sqli.Candidates[0].Evidence == nil {
		t.Error("evidence is null; it should be an empty list")
	}
}

// An empty ledger is an empty list, not null: a view should not have to
// special-case the first day.
func TestLedgerEmpty(t *testing.T) {
	d, _ := openBackfillTestDB(t)
	view, err := d.ListLedgerByRootCause(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if view.Groups == nil {
		t.Error("groups is null on an empty ledger")
	}
	if len(view.Groups) != 0 || view.TotalCandidates != 0 || view.TotalSubmissions != 0 {
		t.Fatalf("an empty ledger reported %+v", view)
	}
}

// A candidate whose root cause is blank still appears: dropping it would make the
// totals disagree with the table.
func TestLedgerKeepsACandidateWithNoRootCause(t *testing.T) {
	d, _ := openBackfillTestDB(t)
	ctx := context.Background()
	if _, err := d.ExecContext(ctx, `INSERT INTO candidates(dedup_key, class, target) VALUES ('k-noroot', 'sqli', 'https://app.example/x')`); err != nil {
		t.Fatal(err)
	}
	view, err := d.ListLedgerByRootCause(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if view.TotalCandidates != 1 || len(view.Groups) != 1 {
		t.Fatalf("a candidate with no root cause was dropped: %+v", view)
	}
}

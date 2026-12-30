package db

import (
	"context"
	"io/fs"
	"strings"
	"testing"
)

// TestCandidatesLedgerMigrationShape pins what migration 0019 created. A
// migration that stops applying (renamed file, skipped version) fails here
// rather than at the first ledger submission.
func TestCandidatesLedgerMigrationShape(t *testing.T) {
	d, _ := openBackfillTestDB(t)
	ctx := context.Background()

	var name string
	if err := d.QueryRowContext(ctx, `SELECT name FROM schema_migrations WHERE version=19`).Scan(&name); err != nil {
		t.Fatalf("migration 0019 not recorded: %v", err)
	}
	if name != "0019_candidates_ledger.sql" {
		t.Fatalf("migration 0019 name=%q want 0019_candidates_ledger.sql", name)
	}

	candidates := map[string]string{
		"dedup_key":  "text",
		"class":      "text",
		"target":     "text",
		"root_cause": "text",
		"owner_role": "text",
		"state":      "text",
		"evidence":   "jsonb",
	}
	for col, want := range candidates {
		var dataType string
		err := d.QueryRowContext(ctx, `SELECT data_type FROM information_schema.columns
			WHERE table_schema=current_schema() AND table_name='candidates' AND column_name=$1`, col).Scan(&dataType)
		if err != nil {
			t.Fatalf("candidates.%s missing: %v", col, err)
		}
		if dataType != want {
			t.Errorf("candidates.%s type=%q want %q", col, dataType, want)
		}
	}

	submissions := map[string]string{
		"candidate_id":  "bigint",
		"actor":         "text",
		"role":          "text",
		"dedup_outcome": "text",
		"note":          "text",
	}
	for col, want := range submissions {
		var dataType string
		err := d.QueryRowContext(ctx, `SELECT data_type FROM information_schema.columns
			WHERE table_schema=current_schema() AND table_name='ledger_submissions' AND column_name=$1`, col).Scan(&dataType)
		if err != nil {
			t.Fatalf("ledger_submissions.%s missing: %v", col, err)
		}
		if dataType != want {
			t.Errorf("ledger_submissions.%s type=%q want %q", col, dataType, want)
		}
	}
}

// The dedup key is the thing that makes "one candidate, three submissions" true
// in the database. If the UNIQUE constraint is missing, three actors create
// three rows and the report inflates.
func TestCandidatesDedupKeyIsUnique(t *testing.T) {
	d, _ := openBackfillTestDB(t)
	ctx := context.Background()

	if _, err := d.ExecContext(ctx, `INSERT INTO candidates(dedup_key, class, target, root_cause)
		VALUES ('k-1', 'sqli', 'https://app.example', 'unparameterised id')`); err != nil {
		t.Fatalf("first insert: %v", err)
	}
	if _, err := d.ExecContext(ctx, `INSERT INTO candidates(dedup_key, class, target, root_cause)
		VALUES ('k-1', 'sqli', 'https://app.example', 'unparameterised id')`); err == nil {
		t.Fatal("a duplicate dedup_key was accepted; the UNIQUE constraint is missing")
	}
	// A different key is a different candidate.
	if _, err := d.ExecContext(ctx, `INSERT INTO candidates(dedup_key, class, target, root_cause)
		VALUES ('k-2', 'sqli', 'https://app.example', 'different cause')`); err != nil {
		t.Fatalf("second key rejected: %v", err)
	}
}

// A submission belongs to a candidate and goes with it: deleting the candidate
// must not leave orphan submissions behind.
func TestLedgerSubmissionsFollowTheirCandidate(t *testing.T) {
	d, _ := openBackfillTestDB(t)
	ctx := context.Background()

	var id int64
	if err := d.QueryRowContext(ctx, `INSERT INTO candidates(dedup_key) VALUES ('k-cascade') RETURNING id`).Scan(&id); err != nil {
		t.Fatalf("insert candidate: %v", err)
	}
	for _, actor := range []string{"recon-a", "family-injection-b", "code-auditor-c"} {
		if _, err := d.ExecContext(ctx, `INSERT INTO ledger_submissions(candidate_id, actor, role, dedup_outcome)
			VALUES ($1, $2, 'recon', 'duplicate')`, id, actor); err != nil {
			t.Fatalf("insert submission for %s: %v", actor, err)
		}
	}
	var n int
	if err := d.QueryRowContext(ctx, `SELECT count(*) FROM ledger_submissions WHERE candidate_id=$1`, id).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 3 {
		t.Fatalf("submissions: want 3, got %d", n)
	}
	if _, err := d.ExecContext(ctx, `DELETE FROM candidates WHERE id=$1`, id); err != nil {
		t.Fatalf("delete candidate: %v", err)
	}
	if err := d.QueryRowContext(ctx, `SELECT count(*) FROM ledger_submissions WHERE candidate_id=$1`, id).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("submissions survived their candidate: %d rows", n)
	}
}

// A submission with no candidate must be refused, so a ledger row cannot point
// at nothing.
func TestLedgerSubmissionNeedsACandidate(t *testing.T) {
	d, _ := openBackfillTestDB(t)
	if _, err := d.ExecContext(context.Background(),
		`INSERT INTO ledger_submissions(candidate_id, actor) VALUES (999999, 'ghost')`); err == nil {
		t.Fatal("a submission with no candidate was accepted")
	}
}

// Re-applying the migration must change nothing: an existing database that runs
// it again (a re-deploy, a replayed migration) keeps its data.
func TestCandidatesLedgerMigrationIsIdempotent(t *testing.T) {
	d, _ := openBackfillTestDB(t)
	ctx := context.Background()

	raw, err := fs.ReadFile(migrationsFS(), "0019_candidates_ledger.sql")
	if err != nil {
		t.Fatalf("read migration: %v", err)
	}
	if _, err := d.ExecContext(ctx, `INSERT INTO candidates(dedup_key) VALUES ('k-idem')`); err != nil {
		t.Fatalf("insert before re-applying: %v", err)
	}
	if _, err := d.ExecContext(ctx, string(raw)); err != nil {
		t.Fatalf("re-applying 0019 failed: %v", err)
	}
	var n int
	if err := d.QueryRowContext(ctx, `SELECT count(*) FROM candidates WHERE dedup_key='k-idem'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("the row did not survive re-applying the migration: %d", n)
	}
	// And the constraint is still there.
	if _, err := d.ExecContext(ctx, `INSERT INTO candidates(dedup_key) VALUES ('k-idem')`); err == nil {
		t.Fatal("re-applying the migration dropped the unique constraint")
	}
}

// A migration file with no transaction-splitting hazards is not something a test
// can prove, but a file that forgot IF NOT EXISTS would fail the idempotency test
// above; this asserts the intent is written down.
func TestCandidatesLedgerMigrationIsAdditive(t *testing.T) {
	raw, err := fs.ReadFile(migrationsFS(), "0019_candidates_ledger.sql")
	if err != nil {
		t.Fatalf("read migration: %v", err)
	}
	for _, want := range []string{"CREATE TABLE IF NOT EXISTS candidates", "CREATE TABLE IF NOT EXISTS ledger_submissions"} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("migration does not contain %q", want)
		}
	}
}

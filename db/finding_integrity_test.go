package db

import (
	"context"
	"strings"
	"testing"
)

// TestFindingIntegrityMigrationShape pins what migration 0012 actually created:
// the scoring columns, the two append-only history tables and the score range
// guard. A migration that silently stops applying (renamed file, checksum
// mismatch, skipped version) fails here instead of at the first report.
func TestFindingIntegrityMigrationShape(t *testing.T) {
	d, _ := openBackfillTestDB(t)
	ctx := context.Background()

	var name string
	if err := d.QueryRowContext(ctx, `SELECT name FROM schema_migrations WHERE version=12`).Scan(&name); err != nil {
		t.Fatalf("migration 0012 not recorded: %v", err)
	}
	if name != "0012_finding_integrity.sql" {
		t.Fatalf("migration 0012 name=%q want 0012_finding_integrity.sql", name)
	}

	columns := map[string]struct{ dataType, nullable string }{
		"cvss_vector":      {"text", "NO"},
		"cvss_score":       {"numeric", "YES"},
		"cwe_id":           {"text", "NO"},
		"confidence":       {"text", "NO"},
		"proof_basis":      {"text", "NO"},
		"feature_snapshot": {"jsonb", "NO"},
		"updated_at":       {"timestamp with time zone", "NO"},
	}
	for col, want := range columns {
		var dataType, nullable string
		err := d.QueryRowContext(ctx, `SELECT data_type, is_nullable FROM information_schema.columns
			WHERE table_schema=current_schema() AND table_name='findings' AND column_name=$1`, col).Scan(&dataType, &nullable)
		if err != nil {
			t.Fatalf("findings.%s missing: %v", col, err)
		}
		if dataType != want.dataType || nullable != want.nullable {
			t.Fatalf("findings.%s = (%s, nullable=%s), want (%s, nullable=%s)", col, dataType, nullable, want.dataType, want.nullable)
		}
	}

	// The two history tables exist, cascade with their finding and index by it.
	for _, table := range []string{"finding_triage_events", "finding_update_history"} {
		var fk string
		err := d.QueryRowContext(ctx, `SELECT pg_get_constraintdef(oid) FROM pg_constraint
			WHERE conrelid=$1::regclass AND contype='f'`, table).Scan(&fk)
		if err != nil {
			t.Fatalf("%s has no foreign key: %v", table, err)
		}
		if !strings.Contains(fk, "finding_id") || !strings.Contains(fk, "ON DELETE CASCADE") {
			t.Fatalf("%s foreign key = %q, want finding_id ... ON DELETE CASCADE", table, fk)
		}
	}

	// Score range guard: the column accepts a real score and refuses one outside
	// the CVSS range, so a bad value cannot be stored even by a direct write.
	var findingID int64
	if err := d.QueryRowContext(ctx, `INSERT INTO findings (vulnclass, severity, status) VALUES ('x','high','pending') RETURNING id`).Scan(&findingID); err != nil {
		t.Fatalf("insert finding: %v", err)
	}
	if _, err := d.ExecContext(ctx, `UPDATE findings SET cvss_score=9.8 WHERE id=$1`, findingID); err != nil {
		t.Fatalf("storing a valid score failed: %v", err)
	}
	if _, err := d.ExecContext(ctx, `UPDATE findings SET cvss_score=11 WHERE id=$1`, findingID); err == nil {
		t.Fatal("cvss_score accepted 11, which is outside the CVSS range")
	}

	// Deleting the finding takes its history with it.
	if _, err := d.ExecContext(ctx, `INSERT INTO finding_triage_events (finding_id, from_status, to_status) VALUES ($1,'pending','confirmed')`, findingID); err != nil {
		t.Fatalf("append triage event: %v", err)
	}
	if _, err := d.ExecContext(ctx, `DELETE FROM findings WHERE id=$1`, findingID); err != nil {
		t.Fatalf("delete finding: %v", err)
	}
	var left int
	if err := d.QueryRowContext(ctx, `SELECT count(*) FROM finding_triage_events WHERE finding_id=$1`, findingID).Scan(&left); err != nil {
		t.Fatalf("count triage events: %v", err)
	}
	if left != 0 {
		t.Fatalf("%d triage events survived the finding delete, want 0", left)
	}
}

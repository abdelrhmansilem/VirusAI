package agent

// A skip is not a pass, and the difference has to live in the code rather than
// in a report: a test database whose migrations disagree with this binary makes
// every test in the package run nothing. That must fail loudly.

import (
	"errors"
	"fmt"
	"testing"

	"github.com/abdelrhmansilem/virusai/db"
)

func TestTestDBOpenClassification(t *testing.T) {
	mismatch := fmt.Errorf("apply migrations: %w: migration 0019: database records file 0019_agent_wait_claim.sql but this binary has 0019_candidates_ledger.sql",
		db.ErrMigrationStateMismatch)
	if !testDBOpenIsFatal(mismatch) {
		t.Fatal("a migration-state mismatch was classified as skippable; the package would report a false green")
	}
	if testDBOpenIsFatal(errors.New("dial tcp 127.0.0.1:5432: connect: connection refused")) {
		t.Fatal("an absent database was classified as fatal; that is the case skipping exists for")
	}
	if testDBOpenIsFatal(nil) {
		t.Fatal("nil classified as fatal")
	}
}

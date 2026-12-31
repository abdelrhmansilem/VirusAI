package server

// 024 T013: an unowned class cannot reach specialist_validated.
//
// The tier machine takes the ownership answer as a parameter (db does not import
// the family manifest), so the state-machine test has to walk the whole path an
// agent would: the manifest says whether the class is owned, the gate derives the
// answer, and the machine is asked with it. A test that only asked the machine
// with ownsClass=false would prove the machine and not FR-003.

import (
	"context"
	"strings"
	"testing"

	"github.com/abdelrhmansilem/virusai/agent"
	"github.com/abdelrhmansilem/virusai/agent/families"
	"github.com/abdelrhmansilem/virusai/db"
)

// newUnownedTierFixture creates a task and a finding whose class no family owns,
// and returns the store plus the finding id.
func newUnownedTierFixture(t *testing.T, class, foundBy string) (*db.DB, int64) {
	t.Helper()
	dsn, _, err := db.DSN()
	if err != nil {
		t.Skip("test postgres not configured")
	}
	pg, err := db.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pg.Close() })

	var expID, taskID, fid int64
	if err := pg.QueryRow(`INSERT INTO explorations (description, goal) VALUES ('t013', 't013') RETURNING id`).Scan(&expID); err != nil {
		t.Fatal(err)
	}
	if err := pg.QueryRow(`INSERT INTO tasks (name, description, goal, exploration_id)
		VALUES ('t013', '', 't013', $1) RETURNING id`, expID).Scan(&taskID); err != nil {
		t.Fatal(err)
	}
	if err := pg.QueryRow(`INSERT INTO findings(task_id, worker, vulnclass, name, severity, summary, evidence, found_by)
		VALUES ($1, $2, $3, 'candidate', 'medium', 'summary', 'proof', $2) RETURNING id`, taskID, foundBy, class).Scan(&fid); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pg.Exec(`DELETE FROM finding_tier_events WHERE finding_id=$1`, fid)
		_, _ = pg.Exec(`DELETE FROM findings WHERE id=$1`, fid)
	})
	return pg, fid
}

// The unowned class is refused for every family role, the refusal is recorded as
// a violation, and the finding stays where it was.
func TestUnownedClassCannotReachSpecialistValidated(t *testing.T) {
	skipWithoutDSN(t)
	manifest, err := families.Load()
	if err != nil {
		t.Fatal(err)
	}
	const unowned = "unowned-class-xyz"
	if owner, ok := manifest.FamilyFor(unowned); ok {
		t.Fatalf("the fixture class is owned by %q; pick one the manifest does not list", owner)
	}

	pg, fid := newUnownedTierFixture(t, unowned, manifest.Families[0].Role)
	ctx := context.Background()

	for _, f := range manifest.Families {
		owns, err := agent.ClassOwnershipFor(f.Role, unowned)
		if err != nil {
			t.Fatalf("role %q: %v", f.Role, err)
		}
		ok, reason, err := pg.SetTier(ctx, fid, f.Role, f.Role, db.TierSpecialistValidated, "mine", "[]", owns)
		if err != nil {
			t.Fatalf("role %q: %v", f.Role, err)
		}
		if ok {
			t.Fatalf("role %q reached specialist_validated for the unowned class %q", f.Role, unowned)
		}
		if !strings.Contains(reason, "specialist_validated") {
			t.Fatalf("role %q: the refusal does not name the tier: %q", f.Role, reason)
		}
	}

	// The refusals are on the record, and the finding never moved.
	events, err := pg.TierHistory(ctx, fid)
	if err != nil {
		t.Fatal(err)
	}
	violations := 0
	for _, e := range events {
		if e.EventType == "violation" {
			violations++
		}
	}
	if violations != len(manifest.Families) {
		t.Fatalf("%d violations recorded, want %d", violations, len(manifest.Families))
	}
	var tier string
	if err := pg.QueryRowContext(ctx, `SELECT COALESCE(validation_tier,'') FROM findings WHERE id=$1`, fid).Scan(&tier); err != nil {
		t.Fatal(err)
	}
	if tier != db.TierNone {
		t.Fatalf("the finding moved to %q, want it to stay unset", tier)
	}
}

// The same path succeeds once the class is one a family owns, so the refusal
// above is ownership and not the tier machine refusing everything.
func TestOwnedClassReachesSpecialistValidated(t *testing.T) {
	skipWithoutDSN(t)
	manifest, err := families.Load()
	if err != nil {
		t.Fatal(err)
	}
	first := manifest.Families[0]
	class := first.Classes[0]

	pg, fid := newUnownedTierFixture(t, class, first.Role)
	ctx := context.Background()
	owns, err := agent.ClassOwnershipFor(first.Role, class)
	if err != nil || !owns {
		t.Fatalf("the owning family does not own %q: owns=%v err=%v", class, owns, err)
	}
	ok, reason, err := pg.SetTier(ctx, fid, first.Role, first.Role, db.TierSpecialistValidated, "mine", "[]", owns)
	if err != nil || !ok {
		t.Fatalf("the owning family was refused %q: %s %v", class, reason, err)
	}
	var tier string
	if err := pg.QueryRowContext(ctx, `SELECT COALESCE(validation_tier,'') FROM findings WHERE id=$1`, fid).Scan(&tier); err != nil {
		t.Fatal(err)
	}
	if tier != db.TierSpecialistValidated {
		t.Fatalf("tier %q, want specialist_validated", tier)
	}
}

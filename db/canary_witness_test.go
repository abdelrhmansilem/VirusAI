package db

import (
	"context"
	"strings"
	"testing"
	"time"
)

// 024 T032c: the gateway fetch has to be in the guard's own record.
//
// T032 let a validator assert a gateway evidence path. A path a caller typed
// proves that someone can type; the guard's audit log proves a gated tool call
// happened. These tests pin the second thing, including the part that carries
// the weight: the command has to name the canary host, because an allowed entry
// on its own only says that some gated tool ran.

// pocFindingWithCanary walks a finding to a state where a validator may claim
// poc_verified, and enrolls a live canary for it.
func pocFindingWithCanary(t *testing.T, d *DB, host string) (int64, int64, Canary) {
	t.Helper()
	ctx := context.Background()
	t.Cleanup(func() { _, _ = d.Exec(`DELETE FROM canaries WHERE host=$1`, host) })
	id := pocFinding(t, d)
	c, err := d.EnrollCanary(ctx, CanaryEnroll{Host: host, Path: "/p", Token: "witness-token-01", Actor: "subject=owner"})
	if err != nil {
		t.Fatal(err)
	}
	return id, findingTaskID(t, d, id), c
}

// A recorded, allowed fetch that names the canary host is what lets the claim
// through.
func TestPocVerifiedWithARecordedFetch(t *testing.T) {
	d, _ := openBackfillTestDB(t)
	id, taskID, c := pocFindingWithCanary(t, d, "witness.example.test")
	allowFetch(t, d, taskID, time.Now().Unix(), "curl -sS https://witness.example.test/p?t=witness-token-01")

	w := validateAtPoc(t, d, id, c.ID)
	if w.PocBlocked != "" {
		t.Fatalf("a recorded fetch was blocked: %q", w.PocBlocked)
	}
	if got := tierOf(t, d, id); got != TierPocVerified {
		t.Fatalf("tier = %q", got)
	}
}

// No guard entry at all: the claim is refused with a reason an operator can act
// on, not a silent false.
func TestPocVerifiedWithoutAGuardEntry(t *testing.T) {
	d, _ := openBackfillTestDB(t)
	id, _, c := pocFindingWithCanary(t, d, "noguard.example.test")

	w := validateAtPoc(t, d, id, c.ID)
	if !strings.Contains(w.PocBlocked, "no allowed guard_audit entry for task") {
		t.Fatalf("blocked reason = %q", w.PocBlocked)
	}
	if !strings.Contains(w.PocBlocked, "noguard.example.test") {
		t.Fatalf("the reason does not name the host: %q", w.PocBlocked)
	}
	if got := tierOf(t, d, id); got != TierSpecialistValidated {
		t.Fatalf("the tier moved without a witness: %q", got)
	}
}

// The witness has to be a fetch of this canary, not any gated call.
func TestPocVerifiedWitnessCases(t *testing.T) {
	cases := []struct {
		name    string
		command string
		action  string
		before  time.Duration // recorded this long before the canary was enrolled
		want    bool
	}{
		{"allowed fetch of the canary", "curl https://w.example.test/p", "allow", 0, true},
		{"command does not reach the canary", "curl https://other.example.test/", "allow", 0, false},
		{"the call was blocked", "curl https://w.example.test/p", "block", 0, false},
		{"recorded before the canary existed", "curl https://w.example.test/p", "allow", -2 * time.Hour, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d, _ := openBackfillTestDB(t)
			id, taskID, c := pocFindingWithCanary(t, d, "w.example.test")
			ts := time.Now().Add(tc.before).Unix()
			if err := d.InsertGuardAudit(context.Background(), taskID, ts, "WebFetch", tc.action, "", tc.command); err != nil {
				t.Fatal(err)
			}
			w := validateAtPoc(t, d, id, c.ID)
			passed := w.PocBlocked == ""
			if passed != tc.want {
				t.Fatalf("passed=%v want %v (blocked: %q)", passed, tc.want, w.PocBlocked)
			}
		})
	}
}

// An audit entry on another task is not a witness for this one.
func TestPocVerifiedWitnessIgnoresAnotherTask(t *testing.T) {
	d, _ := openBackfillTestDB(t)
	id, _, c := pocFindingWithCanary(t, d, "othertask.example.test")
	other := seedHuntingTask(t, d)
	allowFetch(t, d, other, time.Now().Unix(), "curl https://othertask.example.test/p")

	w := validateAtPoc(t, d, id, c.ID)
	if !strings.Contains(w.PocBlocked, "no allowed guard_audit entry") {
		t.Fatalf("another task's fetch counted as a witness: %q", w.PocBlocked)
	}
}

package agent

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/abdelrhmansilem/virusai/agent/families"
	"github.com/abdelrhmansilem/virusai/db"
)

// recordingStore is the ViolationRecorder a test needs: it keeps what the gate
// refused, so the test can assert the attempt was recorded and not only refused.
type recordingStore struct {
	violations []db.HuntViolation
	err        error
}

func (s *recordingStore) RecordHuntViolation(_ context.Context, v db.HuntViolation) error {
	s.violations = append(s.violations, v)
	return s.err
}

func roleCtx(role string) context.Context {
	return WithRunInfo(context.Background(), RunInfo{Role: role})
}

func TestCheckCandidateClassOwnershipAllows(t *testing.T) {
	cases := []struct {
		name  string
		role  string
		class string
	}{
		{"a family role and its own class", "family-injection", "sqli"},
		{"a family role and another of its own classes", "family-access-auth", "idor"},
		{"case and spacing from a model do not change ownership", "family-injection", "  SQLi "},
		{"a generic finder records what it saw", "webapp", "sqli"},
		{"a chat or legacy run carries no role", "", "sqli"},
		{"an unowned class is a candidate, not a refusal", "family-injection", "not-a-real-class"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if err := CheckCandidateClassOwnership(c.role, c.class); err != nil {
				t.Fatalf("role %q recording class %q should be allowed: %v", c.role, c.class, err)
			}
		})
	}
}

func TestCheckCandidateClassOwnershipRefuses(t *testing.T) {
	cases := []struct {
		name   string
		role   string
		class  string
		wantIn string
	}{
		{"another family's class", "family-injection", "stored-xss", "family-client-side"},
		{"a class from the api family", "family-api", "sqli", "family-injection"},
		{"a family role with no class at all", "family-injection", "   ", "must name the vulnerability class"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := CheckCandidateClassOwnership(c.role, c.class)
			if err == nil {
				t.Fatalf("role %q recording class %q should be refused", c.role, c.class)
			}
			if !strings.Contains(err.Error(), c.wantIn) {
				t.Fatalf("refusal %q does not mention %q", err.Error(), c.wantIn)
			}
		})
	}
}

// The gate is the call-time form: a refusal is recorded, not only returned, and
// the record names the actor, the tool and the reason.
func TestRequireCandidateClassOwnershipRecordsTheAttempt(t *testing.T) {
	store := &recordingStore{}
	err := RequireCandidateClassOwnership(roleCtx("family-injection"), store, 42, "hunter-a", "stored-xss")
	if err == nil {
		t.Fatal("the gate allowed another family's class")
	}
	if len(store.violations) != 1 {
		t.Fatalf("violations recorded: want 1, got %d", len(store.violations))
	}
	v := store.violations[0]
	if v.TaskID != 42 || v.AgentID != "hunter-a" || v.Role != "family-injection" || v.Tool != "add_finding" {
		t.Errorf("recorded violation does not identify the attempt: %+v", v)
	}
	if !strings.Contains(v.Reason, "stored-xss") || !strings.Contains(v.Reason, "family-client-side") {
		t.Errorf("recorded reason does not name the class and its owner: %q", v.Reason)
	}
}

func TestRequireCandidateClassOwnershipRecordsNothingWhenAllowed(t *testing.T) {
	store := &recordingStore{}
	if err := RequireCandidateClassOwnership(roleCtx("family-injection"), store, 42, "hunter-a", "sqli"); err != nil {
		t.Fatalf("the gate refused an owned class: %v", err)
	}
	if len(store.violations) != 0 {
		t.Fatalf("an allowed candidate recorded %d violations", len(store.violations))
	}
}

// A manifest that cannot be read must refuse rather than allow every class: a
// gate that fails open is not a gate.
func TestCheckCandidateClassOwnershipFailsClosed(t *testing.T) {
	saved := loadFamilyManifest
	loadFamilyManifest = func() (*families.Manifest, error) { return nil, errors.New("manifest unreadable") }
	defer func() { loadFamilyManifest = saved }()

	if err := CheckCandidateClassOwnership("family-injection", "sqli"); err == nil {
		t.Fatal("a family role was allowed through with no manifest")
	}
	// A generic finder does not depend on the manifest, so it still records.
	if err := CheckCandidateClassOwnership("webapp", "sqli"); err != nil {
		t.Fatalf("a generic finder should not be blocked by the manifest: %v", err)
	}
}

// 024 T013: the specialist_validated claim. A class no family owns is unowned,
// and every family role's answer for it is "not mine" - which is what keeps an
// unowned class out of specialist_validated until a family owns it.
func TestClassOwnershipForUnownedClass(t *testing.T) {
	manifest, err := families.Load()
	if err != nil {
		t.Fatal(err)
	}
	const unowned = "unowned-class-xyz"
	if owner, ok := manifest.FamilyFor(unowned); ok {
		t.Fatalf("the fixture class is owned by %q; pick one the manifest does not list", owner)
	}
	for _, f := range manifest.Families {
		owns, err := ClassOwnershipFor(f.Role, unowned)
		if err != nil {
			t.Fatalf("role %q: %v", f.Role, err)
		}
		if owns {
			t.Fatalf("role %q claims the unowned class %q", f.Role, unowned)
		}
	}
	// An owned class still answers yes for its own family, so the refusal above is
	// about ownership and not about the check being broken.
	first := manifest.Families[0]
	if owns, err := ClassOwnershipFor(first.Role, first.Classes[0]); err != nil || !owns {
		t.Fatalf("role %q does not own its own class %q: owns=%v err=%v", first.Role, first.Classes[0], owns, err)
	}
}

// A family role reaching for another family's class is refused and recorded, and
// the refusal names the family that does own it.
func TestRequireTierClassOwnershipRefusesAndRecords(t *testing.T) {
	manifest, err := families.Load()
	if err != nil {
		t.Fatal(err)
	}
	first, second := manifest.Families[0], manifest.Families[1]
	class := first.Classes[0]
	store := &recordingStore{}
	err = RequireTierClassOwnership(roleCtx(second.Role), store, 42, "hunter-a", class)
	if err == nil {
		t.Fatalf("role %q was allowed to assert specialist_validated for %q, owned by %q", second.Role, class, first.Role)
	}
	if !strings.Contains(err.Error(), first.Role) {
		t.Fatalf("the refusal does not name the owning family: %v", err)
	}
	if len(store.violations) != 1 || store.violations[0].Tool != "specialist_validated" {
		t.Fatalf("the attempt was not recorded: %+v", store.violations)
	}
}

// An unowned class is refused for every role, and the refusal says why.
func TestRequireTierClassOwnershipRefusesUnowned(t *testing.T) {
	manifest, err := families.Load()
	if err != nil {
		t.Fatal(err)
	}
	store := &recordingStore{}
	err = RequireTierClassOwnership(roleCtx(manifest.Families[0].Role), store, 42, "hunter-a", "unowned-class-xyz")
	if err == nil || !strings.Contains(err.Error(), "no owning family") {
		t.Fatalf("an unowned class was allowed: %v", err)
	}
	if len(store.violations) != 1 {
		t.Fatalf("an unowned claim recorded %d violations", len(store.violations))
	}
}

// The claim is allowed for the class the caller's own family owns.
func TestRequireTierClassOwnershipAllowsOwned(t *testing.T) {
	manifest, err := families.Load()
	if err != nil {
		t.Fatal(err)
	}
	first := manifest.Families[0]
	store := &recordingStore{}
	if err := RequireTierClassOwnership(roleCtx(first.Role), store, 42, "hunter-a", first.Classes[0]); err != nil {
		t.Fatalf("the gate refused an owned class: %v", err)
	}
	if len(store.violations) != 0 {
		t.Fatalf("an allowed claim recorded %d violations", len(store.violations))
	}
}

// Without a manifest the tier gate fails closed: nothing can be shown to be owned.
func TestClassOwnershipForFailsClosed(t *testing.T) {
	saved := loadFamilyManifest
	loadFamilyManifest = func() (*families.Manifest, error) { return nil, errors.New("manifest unreadable") }
	defer func() { loadFamilyManifest = saved }()

	if owns, err := ClassOwnershipFor("family-injection", "sqli"); err == nil || owns {
		t.Fatalf("with no manifest: owns=%v err=%v, want a refusal", owns, err)
	}
	store := &recordingStore{}
	if err := RequireTierClassOwnership(roleCtx("family-injection"), store, 42, "hunter-a", "sqli"); err == nil {
		t.Fatal("the tier gate allowed a claim with no manifest")
	}
	if len(store.violations) != 1 {
		t.Fatalf("the refusal was not recorded: %+v", store.violations)
	}
}

// 024 G-auth: the family gates read the role from the run header, which the server
// fills from the task row, and they take no role argument - so a model cannot name
// a role to widen what it may claim. These are the two cases a model could try to
// talk its way into: a role that does not own the class, and no role at all.
func TestFamilyGatesUseTheRunHeaderNotToolInput(t *testing.T) {
	manifest, err := families.Load()
	if err != nil {
		t.Fatal(err)
	}
	owned := manifest.Families[0]

	// A non-family run (the 016 finders) is allowed to record a candidate, but it
	// cannot assert specialist_validated for a class it does not own.
	store := &recordingStore{}
	if err := RequireCandidateClassOwnership(roleCtx("webapp"), store, 42, "hunter-a", owned.Classes[0]); err != nil {
		t.Fatalf("a non-family finder should still record the candidate: %v", err)
	}
	if err := RequireTierClassOwnership(roleCtx("webapp"), store, 42, "hunter-a", owned.Classes[0]); err == nil {
		t.Fatalf("a non-family run asserted specialist_validated for %q", owned.Classes[0])
	}

	// role_missing: no role header means no ownership, so the tier claim is refused
	// rather than falling back to the old permissive behavior.
	if err := RequireTierClassOwnership(context.Background(), store, 42, "hunter-a", owned.Classes[0]); err == nil {
		t.Fatal("a run with no role header asserted specialist_validated")
	}
	// A family run still passes, so the refusals above are about the header.
	if err := RequireTierClassOwnership(roleCtx(owned.Role), store, 42, "hunter-a", owned.Classes[0]); err != nil {
		t.Fatalf("the owning family was refused its own class: %v", err)
	}
}

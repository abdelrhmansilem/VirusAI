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

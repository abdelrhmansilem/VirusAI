package agent

// Phase 024 T012: class ownership at candidate creation.
//
// A family role owns a closed class set (agent/families/manifest.json). It may
// record a candidate only for a class in that set: a class belonging to another
// family is refused and the attempt recorded, so a specialist cannot quietly
// widen its coverage by relabelling what it found. A class no family owns is a
// different case and is allowed to exist as a candidate; FR-003 keeps it out of
// specialist_validated instead, which is T013's gate, not this one.

import (
	"context"
	"fmt"
	"strings"

	"github.com/abdelrhmansilem/virusai/agent/families"
	"github.com/abdelrhmansilem/virusai/db"
)

// loadFamilyManifest is a variable so a test can inject a manifest that fails to
// load and check the gate fails closed rather than open.
var loadFamilyManifest = families.Load

// IsFamilyRole reports whether role is one of the nine family specialists.
func IsFamilyRole(role string) bool {
	return strings.HasPrefix(strings.TrimSpace(role), families.RolePrefix)
}

// CheckCandidateClassOwnership reports whether role may record a candidate for
// class. A nil error means the candidate may be created.
//
//   - no role (a chat or legacy run): allowed, nothing to check against.
//   - a non-family role: allowed. The 016 finders are the discovery layer; they
//     may record what they saw, and the tier rule is what keeps them out of
//     specialist_validated.
//   - a family role: the class must be in its set. A class owned by another
//     family is refused; an unowned class is allowed and stays a candidate.
func CheckCandidateClassOwnership(role, class string) error {
	role = strings.TrimSpace(role)
	if role == "" || !IsFamilyRole(role) {
		return nil
	}
	manifest, err := loadFamilyManifest()
	if err != nil {
		// Fail closed: without a manifest there is no ownership to check, and
		// guessing "probably fine" would let a specialist claim any class.
		return fmt.Errorf("cannot check class ownership for role %q: %w", role, err)
	}
	class = strings.TrimSpace(class)
	if class == "" {
		return fmt.Errorf("role %q must name the vulnerability class it is recording", role)
	}
	if manifest.Owns(role, class) {
		return nil
	}
	if owner, owned := manifest.FamilyFor(class); owned {
		return fmt.Errorf("role %q does not own class %q: it belongs to %q, and a candidate for it must come from that family", role, class, owner)
	}
	// Unowned: allowed as a candidate. FR-003 keeps it out of
	// specialist_validated until a family owns the class.
	return nil
}

// RequireCandidateClassOwnership is the call-time gate, the sibling of
// RequireStageForTool: it refuses a candidate whose class the caller does not
// own, and records the attempt before returning. A refusal is recorded because a
// specialist reaching for another family's class is exactly the kind of thing an
// operator needs to see, and a tool error alone leaves no trace of it.
func RequireCandidateClassOwnership(ctx context.Context, store ViolationRecorder, taskID int64, agentID, class string) error {
	role := strings.TrimSpace(RunInfoFrom(ctx).Role)
	err := CheckCandidateClassOwnership(role, class)
	if err == nil {
		return nil
	}
	if store != nil {
		_ = store.RecordHuntViolation(ctx, db.HuntViolation{
			TaskID: taskID, AgentID: agentID, Role: role, Tool: "add_finding",
			Stage: string(StageDiscovery), Reason: err.Error(),
		})
	}
	return err
}

// Phase 024 T013: class ownership at the tier claim.
//
// T012 keeps a family role from recording another family's class as a candidate.
// This is the other end: the specialist_validated claim itself. A class no family
// owns is unowned, and FR-003 keeps an unowned class out of specialist_validated
// until a family owns it. The answer comes from the manifest, never from the
// caller, so a run cannot assert ownership it does not have.

// ClassOwnershipFor answers FR-003 for a tier claim: may role assert
// specialist_validated for class?
//
// Fail closed: without a readable manifest nothing is owned, because a gate that
// cannot read its rules must not wave a claim through.
func ClassOwnershipFor(role, class string) (bool, error) {
	manifest, err := loadFamilyManifest()
	if err != nil {
		return false, fmt.Errorf("cannot check class ownership for role %q: %w", role, err)
	}
	return manifest.Owns(strings.TrimSpace(role), strings.TrimSpace(class)), nil
}

// RequireTierClassOwnership is the call-time gate for a specialist_validated
// claim. It refuses a class the caller's family does not own, which includes
// every unowned class, and records the attempt: a run claiming a class no family
// owns is the thing an operator needs to see, and a tool error alone leaves no
// trace of it.
func RequireTierClassOwnership(ctx context.Context, store ViolationRecorder, taskID int64, agentID, class string) error {
	role := strings.TrimSpace(RunInfoFrom(ctx).Role)
	class = strings.TrimSpace(class)
	manifest, err := loadFamilyManifest()
	if err == nil {
		if manifest.Owns(role, class) {
			return nil
		}
		if owner, owned := manifest.FamilyFor(class); owned {
			err = fmt.Errorf("role %q does not own class %q: it belongs to %q", role, class, owner)
		} else {
			err = fmt.Errorf("class %q has no owning family, so it cannot reach specialist_validated until a family owns it", class)
		}
	} else {
		err = fmt.Errorf("cannot check class ownership for role %q: %w", role, err)
	}
	if store != nil {
		_ = store.RecordHuntViolation(ctx, db.HuntViolation{
			TaskID: taskID, AgentID: agentID, Role: role, Tool: "specialist_validated",
			Stage: string(StageValidation), Reason: err.Error(),
		})
	}
	return err
}

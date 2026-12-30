package agent

// Phase 019c T009/FR-005: no hunter starts before the run has a threat model.
//
// The spec puts this check at the tool level, which is why it is a function the
// spawn tool calls rather than a rule buried in Coordinator.Spawn: the refusal
// then surfaces as the tool result, with its reason, and the tool call is what
// the activity log already records.

import (
	"context"
	"fmt"
	"strings"

	"github.com/abdelrhmansilem/virusai/db"
)

// ThreatModelLister is the one read the spawn gate needs.
type ThreatModelLister interface {
	ListThreatModels(ctx context.Context, taskID int64) ([]*db.ThreatModel, error)
}

// IsHunterRole reports whether a role touches the target, which is what makes it
// a hunter for FR-005. Hunters are the roles that carry the find capability
// (recon, webapp, api, mobile, cloud); manager, critic, validator, reporter and
// qa do not touch the target and are not gated, because the root has to be able
// to write the model the hunters will use.
func IsHunterRole(roleKey string) bool {
	return db.RoleCarriesCapability(strings.TrimSpace(roleKey), db.CapabilityFind)
}

// RequireThreatModelBeforeHunterSpawn refuses a hunter spawn when the run has no
// threat model to give it (FR-005).
//
// A named target must have its own model. A hunter spawn that names no target is
// allowed only when the run has exactly one model, because then there is no
// ambiguity about which one it would work from; a run with several targets has
// to say which, otherwise the caller could dodge the per-target check by leaving
// the field empty.
func RequireThreatModelBeforeHunterSpawn(ctx context.Context, store ThreatModelLister, taskID int64, roleKey, targetKey string) error {
	if !IsHunterRole(roleKey) {
		return nil
	}
	models, err := store.ListThreatModels(ctx, taskID)
	if err != nil {
		return fmt.Errorf("cannot check the threat model before spawning %s: %w", roleKey, err)
	}
	if len(models) == 0 {
		return &ErrRefusal{Reason: "threat_model_required",
			Details: fmt.Sprintf("no threat model for this run yet; save one before spawning a %s hunter (FR-005)", roleKey)}
	}
	targetKey = strings.TrimSpace(targetKey)
	if targetKey == "" {
		if len(models) == 1 {
			return nil
		}
		keys := make([]string, 0, len(models))
		for _, m := range models {
			keys = append(keys, m.TargetKey)
		}
		return &ErrRefusal{Reason: "threat_model_required",
			Details: fmt.Sprintf("this run has %d threat models (%s); name the target this %s hunter works on", len(models), strings.Join(keys, ", "), roleKey)}
	}
	for _, m := range models {
		if m.TargetKey == targetKey {
			return nil
		}
	}
	return &ErrRefusal{Reason: "threat_model_required",
		Details: fmt.Sprintf("no threat model for target %q; save one before spawning a %s hunter (FR-005)", targetKey, roleKey)}
}

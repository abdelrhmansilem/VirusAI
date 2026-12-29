package agent

import (
	"context"
	"strings"
	"testing"

	"github.com/abdelrhmansilem/virusai/db"
)

type fakeModelLister struct {
	models []*db.ThreatModel
	err    error
}

func (f fakeModelLister) ListThreatModels(context.Context, int64) ([]*db.ThreatModel, error) {
	return f.models, f.err
}

// FR-005: the gate applies to target-touching roles only.
func TestHunterRoleSet(t *testing.T) {
	for _, role := range []string{"recon", "webapp", "api", "mobile", "cloud"} {
		if !IsHunterRole(role) {
			t.Fatalf("%s carries find and must be gated", role)
		}
	}
	for _, role := range []string{"manager", "critic", "validator", "reporter", "qa", "", "nonsense"} {
		if IsHunterRole(role) {
			t.Fatalf("%q must not be gated as a hunter", role)
		}
	}
}

// T010: TestHunterSpawnRequiresModel.
func TestHunterSpawnRequiresModel(t *testing.T) {
	ctx := context.Background()
	one := []*db.ThreatModel{{ID: 1, TaskID: 7, TargetKey: "acme.example", Body: fullModelBody()}}
	two := append(append([]*db.ThreatModel{}, one...), &db.ThreatModel{ID: 2, TaskID: 7, TargetKey: "beta.example", Body: fullModelBody()})

	// No model at all: refused, and the refusal says why.
	err := RequireThreatModelBeforeHunterSpawn(ctx, fakeModelLister{}, 7, "recon", "acme.example")
	if err == nil || !strings.Contains(err.Error(), "no threat model for this run yet") {
		t.Fatalf("hunter spawn with no model allowed: %v", err)
	}

	// Non-hunters are never gated, even with no model: the root has to be able
	// to write the model first.
	for _, role := range []string{"manager", "validator", "reporter"} {
		if err := RequireThreatModelBeforeHunterSpawn(ctx, fakeModelLister{}, 7, role, ""); err != nil {
			t.Fatalf("%s was gated: %v", role, err)
		}
	}

	// One model and no target named: unambiguous, allowed.
	if err := RequireThreatModelBeforeHunterSpawn(ctx, fakeModelLister{models: one}, 7, "webapp", ""); err != nil {
		t.Fatalf("single-target run refused: %v", err)
	}
	// A named target must have its own model.
	if err := RequireThreatModelBeforeHunterSpawn(ctx, fakeModelLister{models: one}, 7, "webapp", "beta.example"); err == nil || !strings.Contains(err.Error(), `no threat model for target "beta.example"`) {
		t.Fatalf("unknown target allowed: %v", err)
	}
	if err := RequireThreatModelBeforeHunterSpawn(ctx, fakeModelLister{models: two}, 7, "api", "beta.example"); err != nil {
		t.Fatalf("known target refused: %v", err)
	}
	// Several targets and none named: the caller must say which, so an empty
	// field cannot dodge the per-target check.
	err = RequireThreatModelBeforeHunterSpawn(ctx, fakeModelLister{models: two}, 7, "api", "")
	if err == nil || !strings.Contains(err.Error(), "acme.example, beta.example") {
		t.Fatalf("ambiguous spawn allowed: %v", err)
	}

	// A store error is a refusal, never a silent pass.
	err = RequireThreatModelBeforeHunterSpawn(ctx, fakeModelLister{err: context.DeadlineExceeded}, 7, "recon", "acme.example")
	if err == nil || !strings.Contains(err.Error(), "cannot check the threat model") {
		t.Fatalf("store failure passed the gate: %v", err)
	}
}

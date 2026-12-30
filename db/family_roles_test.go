package db

import "testing"

// familyRoleNames is the nine phase-024 family specialists, in the order
// agent/families/manifest.json declares them.
var familyRoleNames = []string{
	"family-injection",
	"family-client-side",
	"family-access-auth",
	"family-request-forgery",
	"family-file-path",
	"family-business-logic",
	"family-infra",
	"family-api",
	"family-llm-security",
}

// TestFamilyRolesAreSeededFinders covers 024 T002: the nine family roles are in
// the phase-016 seed catalog, they are finders only, and nothing phase 016
// shipped was removed or renumbered. It reads the seed catalog rather than the
// roles table, so it needs no database.
func TestFamilyRolesAreSeededFinders(t *testing.T) {
	byName := make(map[string]Role, len(seededRoles))
	for _, r := range seededRoles {
		if _, dup := byName[r.Name]; dup {
			t.Fatalf("role %q is seeded twice", r.Name)
		}
		byName[r.Name] = r
	}

	for _, name := range familyRoleNames {
		r, ok := byName[name]
		if !ok {
			t.Errorf("family role %q is not seeded", name)
			continue
		}
		if r.PromptKey != name {
			t.Errorf("role %q prompt_key: want %q, got %q", name, name, r.PromptKey)
		}
		if !RoleCarriesCapability(name, CapabilityFind) {
			t.Errorf("role %q must carry %q", name, CapabilityFind)
		}
		// A family role is a finder. If it could validate, it could approve its
		// own candidate, which is the one thing SC-002 forbids.
		if RoleCarriesCapability(name, CapabilityValidate) {
			t.Errorf("role %q must not carry %q", name, CapabilityValidate)
		}
		if RoleCarriesCapability(name, CapabilityReport) {
			t.Errorf("role %q must not carry %q", name, CapabilityReport)
		}
	}

	// The ten phase-016 roles are untouched: additive means nothing removed.
	for _, name := range []string{"unassigned", "manager", "recon", "webapp", "api", "mobile", "cloud", "critic", "validator", "reporter", "qa"} {
		if _, ok := byName[name]; !ok {
			t.Errorf("phase-016 role %q is missing from the seed", name)
		}
	}

	if got, want := len(seededRoles), 20; got != want {
		t.Errorf("seeded roles: want %d, got %d", want, got)
	}
}

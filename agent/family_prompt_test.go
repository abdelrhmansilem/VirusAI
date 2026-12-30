package agent

import (
	"strings"
	"testing"

	"github.com/abdelrhmansilem/virusai/agent/families"
)

// TestFamilyPromptSeeds covers 024 T011: one prompt per family role, each
// declaring the role name, its family and its full class set, and each stating
// that a family specialist finds and never validates.
func TestFamilyPromptSeeds(t *testing.T) {
	seeds, err := FamilyPromptSeeds()
	if err != nil {
		t.Fatalf("render the family prompts: %v", err)
	}
	manifest, err := families.Load()
	if err != nil {
		t.Fatalf("load the manifest: %v", err)
	}
	if len(seeds) != families.FamilyCount {
		t.Fatalf("family prompts: want %d, got %d", families.FamilyCount, len(seeds))
	}
	for _, f := range manifest.Families {
		body, ok := seeds[f.Role]
		if !ok {
			t.Errorf("no prompt seeded for role %q", f.Role)
			continue
		}
		if !strings.Contains(body, f.Role) {
			t.Errorf("%s prompt does not name its role", f.Role)
		}
		if !strings.Contains(body, f.Family) {
			t.Errorf("%s prompt does not name its family", f.Role)
		}
		for _, class := range f.Classes {
			if !strings.Contains(body, class) {
				t.Errorf("%s prompt omits class %q", f.Role, class)
			}
		}
		// The one rule a family prompt must never lose: it finds, it does not
		// validate. A prompt that drops this reads as permission.
		if !strings.Contains(body, "You find. You never validate.") {
			t.Errorf("%s prompt does not state that a family specialist never validates", f.Role)
		}
		if !strings.Contains(body, "specialist_validated") {
			t.Errorf("%s prompt does not name the tier it may assert", f.Role)
		}
		// The proof side of the same rule: no tier is awarded on a claim. A
		// prompt that leaves this out reads as permission to self-certify.
		if !strings.Contains(body, "No tier is awarded on your word") {
			t.Errorf("%s prompt does not say that no tier is awarded on a claim", f.Role)
		}
	}
}

// A family prompt asks for a family or role name that does not exist must fail
// loudly rather than render an empty prompt.
func TestFamilyPromptRefusesAnUnknownFamily(t *testing.T) {
	m, err := families.Load()
	if err != nil {
		t.Fatalf("load the manifest: %v", err)
	}
	if _, err := m.Prompt("family-does-not-exist"); err == nil {
		t.Fatal("an unknown family rendered a prompt")
	}
	// Both spellings resolve: the family name and the role name.
	byRole, err := m.Prompt("family-injection")
	if err != nil {
		t.Fatalf("render by role: %v", err)
	}
	byFamily, err := m.Prompt("injection")
	if err != nil {
		t.Fatalf("render by family: %v", err)
	}
	if byRole != byFamily {
		t.Error("the role name and the family name render different prompts")
	}
}

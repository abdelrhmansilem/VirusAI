package server

import (
	"path/filepath"
	"sort"
	"testing"

	"github.com/Autumn-27/norma/skill"
)

// TestPromptBudgetPerRole is 005B T015: with the pack installed, every role's
// worst case still fits the prompt budget.
//
// "Worst case" is the point. A role is not measured with the skills it happens
// to have today; it is measured with the five most expensive skills it is ALLOWED
// to carry, because five is the spawn cap (agent.MaxAgentSkills) and descriptions
// are the only per-skill text that reaches every turn. A test that summed the
// average would pass while the worst spawn overran the budget.
func TestPromptBudgetPerRole(t *testing.T) {
	manifest, err := LoadSkillLibrary(filepath.Join("..", "skills", "library.json"))
	if err != nil {
		t.Fatalf("read the shipped manifest: %v", err)
	}
	if manifest == nil {
		t.Fatal("no skills/library.json: the budget test cannot measure anything, and passing would be a lie")
	}
	reg, err := skill.LoadDir(filepath.Join("..", "skills"))
	if err != nil || reg == nil {
		t.Fatalf("load the shipped skills: %v", err)
	}

	// Tags come from the manifest, keyed by the directory name the registry uses.
	tagsByDir := make(map[string][]string, len(manifest.Skills))
	for _, e := range manifest.Skills {
		if e.Dir != "" {
			tagsByDir[filepath.Base(filepath.ToSlash(e.Dir))] = e.Tags
		}
	}

	roles := []string{"manager", "recon", "webapp", "api", "mobile", "cloud", "critic", "validator", "reporter", "qa"}
	measured := 0
	for _, role := range roles {
		var allowed []skill.Skill
		for _, s := range reg.List() {
			if ok, _, _ := SkillRoleAllows(role, tagsByDir[filepath.Base(filepath.ToSlash(s.Dir))]); ok {
				allowed = append(allowed, s)
			}
		}
		// Worst case: the five most expensive descriptions this role may carry.
		sort.Slice(allowed, func(i, j int) bool {
			return SkillDescriptionsBytes([]skill.Skill{allowed[i]}) > SkillDescriptionsBytes([]skill.Skill{allowed[j]})
		})
		if len(allowed) > 5 {
			allowed = allowed[:5]
		}
		total := SkillDescriptionsBytes(allowed)
		if SkillDescriptionBudgetExceeded(total) {
			t.Errorf("role %q: worst-case description budget is %d bytes, over the %d-byte budget (skills: %s)",
				role, total, skillDescriptionBudgetBytes, skillNames(allowed))
		}
		t.Logf("role %-10s worst case %5d bytes over %d skills (budget %d)", role, total, len(allowed), skillDescriptionBudgetBytes)
		measured++
	}
	if measured != len(roles) {
		t.Fatalf("measured %d roles, want %d", measured, len(roles))
	}
}

// skillNames lists a skill set for a failure message, so a budget break names
// the skills that caused it rather than just a number.
func skillNames(skills []skill.Skill) string {
	out := ""
	for i, s := range skills {
		if i > 0 {
			out += ", "
		}
		out += s.Name
	}
	return out
}

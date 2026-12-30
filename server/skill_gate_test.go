package server

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Autumn-27/norma/skill"
)

// writeGateSkills builds a skills dir with two skills and a manifest that marks
// one of them degraded, which is the state the Strix pack produces for a skill
// naming a binary the image lacks.
func writeGateSkills(t *testing.T) (skillsDir string, reg *skill.Registry) {
	t.Helper()
	root := t.TempDir()
	skillsDir = filepath.Join(root, "skills")
	for _, name := range []string{"ok-skill", "bad-skill"} {
		dir := filepath.Join(skillsDir, name)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		md := "---\nname: " + name + "\ndescription: test skill\n---\n\nbody\n"
		if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(md), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	manifest := `{"version":1,"skills":[
		{"name":"ok-skill","dir":"skills/ok-skill","status":"ok"},
		{"name":"bad-skill","dir":"skills/bad-skill","status":"degraded","unmet":["binary naabu"]}
	]}`
	if err := os.WriteFile(filepath.Join(skillsDir, "library.json"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	all, err := skill.LoadDir(skillsDir)
	if err != nil {
		t.Fatal(err)
	}
	return skillsDir, all
}

// TestGateRegistryDropsDegraded is 005A FR-005 through the real call site: the
// degraded skill is not in the registry the agent is offered.
func TestGateRegistryDropsDegraded(t *testing.T) {
	skillsDir, all := writeGateSkills(t)
	got := gateRegistry(all, skillsDir, "worker")
	if got == nil {
		t.Fatal("every skill was dropped, want the ok one kept")
	}
	list := got.List()
	if len(list) != 1 || list[0].Name != "ok-skill" {
		t.Fatalf("registry = %+v, want only ok-skill", list)
	}
}

// TestGateRegistryFailsClosed covers the two fail-closed paths at the call site.
func TestGateRegistryFailsClosed(t *testing.T) {
	skillsDir, all := writeGateSkills(t)

	if got := gateRegistry(all, skillsDir, ""); got != nil {
		t.Fatalf("an agent with no role got %d skills, want none", len(got.List()))
	}

	// A directory with no manifest is a supported layout (hand-written skills,
	// 005A plan §4): the skills stay offered, and the gate logs that their
	// requirement status is unknown. Silence is what it must not do - the log
	// line is the assertion a human can see, the behaviour here is the assertion
	// the test can make.
	if got := gateRegistry(all, t.TempDir(), "worker"); got == nil || len(got.List()) != 2 {
		t.Fatalf("a missing manifest should keep the hand-written skills, got %v", got)
	}

	// A manifest that exists but cannot be parsed is a fault, not a layout: the
	// requirement state is unknowable, so nothing is offered.
	broken := t.TempDir()
	if err := os.WriteFile(filepath.Join(broken, "library.json"), []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := gateRegistry(all, broken, "worker"); got != nil {
		t.Fatalf("a corrupt manifest produced %d skills, want none", len(got.List()))
	}
}

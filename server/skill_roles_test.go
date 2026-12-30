package server

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestSkillRoleAllows covers the mapping and, more importantly, the exception:
// an unrestricted role is allowed anything, and the caller can tell why.
func TestSkillRoleAllows(t *testing.T) {
	cases := []struct {
		role       string
		tags       []string
		wantAllow  bool
		wantRestr  bool
		wantPermit string
	}{
		{"recon", []string{"recon"}, true, true, "recon"},
		{"recon", []string{"web"}, false, true, "recon"},
		{"webapp", []string{"web", "api"}, true, true, "web"},
		{"webapp", []string{"infra"}, false, true, "web"},
		{"api", []string{"api"}, true, true, "api"},
		{"reporter", []string{"rep"}, true, true, "rep"},
		{"critic", []string{"critic"}, true, true, "critic"},
		{"validator", []string{"validator"}, true, true, "validator"},
		{"mobile", []string{"mobile"}, true, true, "mobile"},
		{"cloud", []string{"cloud"}, true, true, "cloud"},
		// The exception: no declared tags means nothing to restrict.
		{"manager", []string{"web"}, true, false, ""},
		{"qa", nil, true, false, ""},
		// A role the mapping does not know is unrestricted too, rather than
		// silently refused for a role key added after this file was written.
		{"some-new-role", []string{"infra"}, true, false, ""},
		// Case and whitespace are not the caller's problem.
		{" Recon ", []string{"recon"}, true, true, "recon"},
	}
	for _, c := range cases {
		allowed, permitted, restricted := SkillRoleAllows(c.role, c.tags)
		if allowed != c.wantAllow || restricted != c.wantRestr {
			t.Errorf("role %q tags %v: allowed=%v restricted=%v, want allowed=%v restricted=%v",
				c.role, c.tags, allowed, restricted, c.wantAllow, c.wantRestr)
		}
		if c.wantPermit != "" && (len(permitted) == 0 || permitted[0] != c.wantPermit) {
			t.Errorf("role %q: permitted=%v, want %q first", c.role, permitted, c.wantPermit)
		}
	}
}

// TestCheckSkillRoles is the spawn-time half: the mapping applied against a real
// manifest, including the two cases that would otherwise break the manager.
func TestCheckSkillRoles(t *testing.T) {
	dir := t.TempDir()
	manifest := `{"version":1,"skills":[
		{"name":"web-x","dir":"skills/web-x","status":"ok","tags":["web"]},
		{"name":"recon-x","dir":"skills/recon-x","status":"ok","tags":["recon"]}
	]}`
	if err := os.WriteFile(filepath.Join(dir, "library.json"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := CheckSkillRoles(dir, "recon", []string{"recon-x"}); err != nil {
		t.Errorf("recon with a recon skill was refused: %v", err)
	}
	err := CheckSkillRoles(dir, "recon", []string{"web-x"})
	if err == nil {
		t.Fatal("recon with a web skill was allowed")
	}
	if !strings.Contains(err.Error(), "web-x") || !strings.Contains(err.Error(), "recon") {
		t.Errorf("refusal does not name the skill and the permitted tags: %v", err)
	}
	// The exception: a manager has no declared tags, so nothing restricts it.
	if err := CheckSkillRoles(dir, "manager", []string{"web-x"}); err != nil {
		t.Errorf("manager was refused a skill, which is backwards: %v", err)
	}
	if err := CheckSkillRoles(dir, "manager", nil); err != nil {
		t.Errorf("manager with no skills was refused: %v", err)
	}

	// No manifest at all: there are no tags to check, and the T013 gate logs that
	// case. Not a refusal here.
	if err := CheckSkillRoles(t.TempDir(), "recon", []string{"web-x"}); err != nil {
		t.Errorf("a missing manifest should not refuse the spawn: %v", err)
	}
	// A manifest that exists but cannot be parsed: the tags are unknowable, so the
	// spawn is refused rather than letting anything through.
	broken := t.TempDir()
	if err := os.WriteFile(filepath.Join(broken, "library.json"), []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := CheckSkillRoles(broken, "recon", []string{"web-x"}); err == nil {
		t.Error("a corrupt manifest let the spawn through")
	}
}

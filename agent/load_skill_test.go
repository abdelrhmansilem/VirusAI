package agent

import "testing"

// TestGateSkillsFailsClosed covers the case that matters most: when nothing can
// be established, the list is empty. A gate that returns everything on an
// unreadable manifest is worse than no gate, because it looks like it worked.
func TestGateSkillsFailsClosed(t *testing.T) {
	// A nil manifest is what an unreadable skills/library.json produces.
	if got := GateSkills(nil, "worker"); len(got.Loadable) != 0 {
		t.Fatalf("nil manifest produced %d loadable skills, want 0", len(got.Loadable))
	}
	// An agent with no role is not bound to anything.
	entries := []SkillGateEntry{
		{Name: "web-x", Dir: "web-x", Status: "ok"},
		{Name: "web-y", Dir: "web-y", Status: "ok"},
	}
	got := GateSkills(entries, "")
	if len(got.Loadable) != 0 {
		t.Fatalf("an agent with no role got %d skills, want 0", len(got.Loadable))
	}
	if len(got.Excluded) != 2 {
		t.Fatalf("excluded = %d, want 2 (each with a named reason)", len(got.Excluded))
	}
}

// TestGateSkillsExcludesDegraded is 005A FR-005: a skill with an unmet
// requirement must not be listed, and the reason must name the requirement.
func TestGateSkillsExcludesDegraded(t *testing.T) {
	entries := []SkillGateEntry{
		{Name: "clean", Dir: "clean", Status: "ok"},
		{Name: "needs-nmap", Dir: "needs-nmap", Status: "degraded", Unmet: []string{"binary nmap"}},
		{Name: "unmet-only", Dir: "unmet-only", Status: "ok", Unmet: []string{"binary naabu"}},
		{Name: "no-status", Dir: "no-status"},
		{Name: "no-dir", Status: "ok"},
	}
	got := GateSkills(entries, "worker")
	if len(got.Loadable) != 1 || got.Loadable[0].Name != "clean" {
		t.Fatalf("loadable = %+v, want only clean", got.Loadable)
	}
	reasons := map[string]string{}
	for _, x := range got.Excluded {
		reasons[x.Name] = x.Reason
	}
	for _, name := range []string{"needs-nmap", "unmet-only", "no-status", "no-dir"} {
		if reasons[name] == "" {
			t.Errorf("%s was excluded without a reason", name)
		}
	}
	if reasons["unmet-only"] != "unmet requirements: binary naabu" {
		t.Errorf("reason for unmet-only = %q, want the requirement named", reasons["unmet-only"])
	}
}

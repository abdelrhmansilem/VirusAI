package server

import (
	"os"
	"path/filepath"
	"testing"
)

func writeSkill(t *testing.T, root, rel, name string) {
	t.Helper()
	dir := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	md := "---\nname: " + name + "\ndescription: d\n---\n\nbody\n"
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(md), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestSkillNodesFromDisk is 005B T016's backend half: a pack skill three levels
// down is listed, a first-party skill keeps its row, a hand-written skill with
// no manifest row shows "unknown", and two skills sharing a base name in
// different categories stay two rows.
func TestSkillNodesFromDisk(t *testing.T) {
	root := t.TempDir()
	writeSkill(t, root, "api-recon", "api-recon")
	writeSkill(t, root, "strix/vulnerabilities/sql_injection", "sql-injection")
	writeSkill(t, root, "strix/web/sql_injection", "sql-injection-web")
	writeSkill(t, root, "hand-written", "hand-written")

	manifest := &LibraryManifest{Version: 1, Skills: []LibraryEntry{
		{Name: "api-recon", Dir: "skills/api-recon", Status: "ok"}, // 005A form, with the prefix
		{Name: "vulnerabilities-sql_injection", Dir: "strix/vulnerabilities/sql_injection", Status: "ok", Pack: "strix"},
		{Name: "web-sql_injection", Dir: "strix/web/sql_injection", Status: "degraded", Pack: "strix", Unmet: []string{"binary naabu"}},
	}}

	nodes, err := skillNodesFromDisk(root, manifest)
	if err != nil {
		t.Fatal(err)
	}
	byDir := map[string]skillFileNode{}
	for _, n := range nodes {
		byDir[n.Dir] = n
	}
	if len(nodes) != 4 {
		t.Fatalf("listed %d skills, want 4: %+v", len(nodes), nodes)
	}
	if got := byDir["api-recon"]; got.Status != "ok" || got.Pack != "" {
		t.Errorf("first-party row = %+v, want status ok and no pack", got)
	}
	if got := byDir["strix/vulnerabilities/sql_injection"]; got.Pack != "strix" || got.Status != "ok" {
		t.Errorf("pack row = %+v, want pack strix status ok", got)
	}
	if got := byDir["strix/web/sql_injection"]; got.Status != "degraded" || len(got.Unmet) != 1 {
		t.Errorf("degraded pack row = %+v, want degraded with the unmet reason", got)
	}
	if got := byDir["hand-written"]; got.Status != "unknown" {
		t.Errorf("a skill with no manifest row = %q, want unknown", got.Status)
	}
	// The two same-named skills are separate rows, which is the whole reason the
	// match is by path and not by base name.
	if byDir["strix/vulnerabilities/sql_injection"].Dir == byDir["strix/web/sql_injection"].Dir {
		t.Fatal("two skills collapsed into one row")
	}
}

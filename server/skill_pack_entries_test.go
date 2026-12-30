package server

// A 005B pack row is shaped differently from a first-party row: the name is
// "<category>-<source-name>" and the dir is the relative
// "<pack>/<category>/<source-name>". The skills page read both as if every row
// were first-party, so every imported pack skill showed as locally modified and
// failed validation - the page would have called a clean install broken.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writePackSkill(t *testing.T, skillsDir, pack, category, sourceName, body string) LibraryEntry {
	t.Helper()
	dir := filepath.Join(skillsDir, pack, category, sourceName)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	raw := []byte(body)
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(canonicalSkillMDContent(raw))
	return LibraryEntry{
		Name:   category + "-" + sourceName,
		Dir:    filepath.ToSlash(filepath.Join(pack, category, sourceName)),
		SHA256: hex.EncodeToString(sum[:]),
		Trust:  "unreviewed",
		Pack:   pack,
	}
}

func TestPackEntryIsNotModifiedAfterImport(t *testing.T) {
	skillsDir := t.TempDir()
	entry := writePackSkill(t, skillsDir, "strix", "cloud", "aws", "# AWS\n\nUse aws.\n")

	if got := ValidateLibraryEntry(entry); got != "" {
		t.Fatalf("a clean pack row must validate, got %q", got)
	}
	if SkillEntryModified(entry, skillsDir) {
		t.Fatal("a pack row whose SKILL.md matches its hash must not read as modified")
	}

	// And the check still bites when the file really does change.
	raw := []byte("# AWS\n\nedited\n")
	if err := os.WriteFile(filepath.Join(skillsDir, "strix", "cloud", "aws", "SKILL.md"), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	if !SkillEntryModified(entry, skillsDir) {
		t.Fatal("an edited pack row must read as modified")
	}
}

func TestFirstPartyEntryStillResolvesUnderSkillsDir(t *testing.T) {
	skillsDir := t.TempDir()
	dir := filepath.Join(skillsDir, "report-writing")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	raw := []byte("# Report\n")
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(canonicalSkillMDContent(raw))
	entry := LibraryEntry{
		Name: "report-writing",
		// A path from the machine that imported it: it does not exist here.
		Dir:    "/somewhere/else/skills/report-writing",
		SHA256: hex.EncodeToString(sum[:]),
		Trust:  "first-party",
	}
	if got := ValidateLibraryEntry(entry); got != "" {
		t.Fatalf("a first-party row must validate, got %q", got)
	}
	if SkillEntryModified(entry, skillsDir) {
		t.Fatal("a first-party row is served from <skillsDir>/<name>, whatever absolute dir it recorded")
	}
}

// One helper, both shapes: every caller that reads or edits an existing skill by
// name has to resolve the same way, or the same bug comes back a fifth time.
func TestSkillDirForNameResolvesBothShapes(t *testing.T) {
	skillsDir := t.TempDir()
	pack := writePackSkill(t, skillsDir, "strix", "cloud", "aws", "# AWS\n")

	firstParty := filepath.Join(skillsDir, "report-writing")
	if err := os.MkdirAll(firstParty, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(firstParty, "SKILL.md"), []byte("# Report\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	manifest := LibraryManifest{Skills: []LibraryEntry{
		pack,
		{Name: "report-writing", Dir: "/imported/on/another/machine/skills/report-writing", SHA256: strings.Repeat("a", 64), Trust: "first-party"},
	}}
	raw, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(skillsDir, "library.json"), raw, 0o644); err != nil {
		t.Fatal(err)
	}

	s := &Server{skillDir: skillsDir}

	if dir, ok := s.skillDirForName("cloud-aws"); !ok || dir != filepath.Join(skillsDir, "strix", "cloud", "aws") {
		t.Errorf("pack row resolved to %q ok=%v, want the manifest dir", dir, ok)
	}
	if dir, ok := s.skillDirForName("report-writing"); !ok || dir != firstParty {
		t.Errorf("first-party row resolved to %q ok=%v, want %q", dir, ok, firstParty)
	}
	if _, ok := s.skillDirForName("does-not-exist"); ok {
		t.Error("an unknown name must not resolve")
	}
}

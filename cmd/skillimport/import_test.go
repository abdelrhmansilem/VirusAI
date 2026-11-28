package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fixture creates a fake corpus + destination + selection. The selection
// table mirrors the real SELECTION.md layout so the parser under test is the
// same one that runs against the real file.
type fixture struct {
	t       *testing.T
	root    string // sourceRoot
	dest    string
	selPath string
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	return &fixture{
		t:    t,
		root: t.TempDir(),
		dest: filepath.Join(t.TempDir(), "skills"),
	}
}

// addSkill writes a source skill dir with the given content under an alias.
// A %s in the content is replaced with the skill name (the okSkill template).
func (f *fixture) addSkill(alias, name, content string) {
	f.t.Helper()
	sub, ok := aliasDirs[alias]
	if !ok {
		sub = alias + "-dir"
		aliasDirs[alias] = sub
		f.t.Cleanup(func() { delete(aliasDirs, alias) })
	}
	dir := filepath.Join(f.root, filepath.FromSlash(sub), name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		f.t.Fatal(err)
	}
	if content != "" {
		if strings.Contains(content, "%s") {
			content = fmt.Sprintf(content, name)
		}
		if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(content), 0o644); err != nil {
			f.t.Fatal(err)
		}
	}
}

// selection finishes the fixture with a SELECTION.md table.
func (f *fixture) selection(header string, rows ...string) {
	f.t.Helper()
	if header == "" {
		header = "| # | Name | Source | Roles | Requirements | Why |\n|---|---|---|---|---|---|"
	}
	f.selPath = filepath.Join(f.root, "SELECTION.md")
	var b strings.Builder
	b.WriteString("# Selection\n\n## New selection (N)\n\n")
	b.WriteString(header + "\n")
	for _, r := range rows {
		b.WriteString(r + "\n")
	}
	if err := os.WriteFile(f.selPath, []byte(b.String()), 0o644); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) opts() importOptions {
	f.t.Helper()
	return importOptions{
		selectionPath: f.selPath,
		dest:          f.dest,
		sourceRoot:    f.root,
		manifestPath:  filepath.Join(f.dest, "library.json"),
		registeredMCP: map[string]bool{"browser": true},
	}
}

const okSkill = "---\nname: %s\ndescription: \"Test skill for the importer.\"\n---\n\n# Body\n"

func mustImport(t *testing.T, opts importOptions) importResult {
	t.Helper()
	res, err := runImport(opts)
	if err != nil {
		t.Fatalf("runImport: %v", err)
	}
	return res
}

func readManifest(t *testing.T, path string) *LibraryManifest {
	t.Helper()
	m, err := loadManifest(path)
	if err != nil {
		t.Fatalf("loadManifest: %v", err)
	}
	return m
}

// The full pipeline: a valid skill is imported, its manifest entry carries
// every FR-001 field, and a second identical run performs zero writes
// (idempotence, SC-003 — proven by mtime).
func TestImportThenIdempotent(t *testing.T) {
	f := newFixture(t)
	f.addSkill("cbh", "hunt-x", okSkill)
	f.selection("", "| 1 | `hunt-x` | cbh `hunt-x` | web | - | earns a slot |")

	res := mustImport(t, f.opts())
	if len(res.Imported) != 1 || len(res.Refused) != 0 {
		t.Fatalf("res=%+v", res)
	}
	entryPath := filepath.Join(f.dest, "hunt-x", "SKILL.md")
	if _, err := os.Stat(entryPath); err != nil {
		t.Fatalf("skill not copied: %v", err)
	}
	m := readManifest(t, filepath.Join(f.dest, "library.json"))
	if len(m.Skills) != 1 {
		t.Fatalf("manifest entries: %d", len(m.Skills))
	}
	e := m.Skills[0]
	for field, v := range map[string]string{
		"name": e.Name, "dir": e.Dir, "source": e.Source, "trust": e.Trust,
		"imported_at": e.ImportedAt, "sha256": e.SHA256, "status": e.Status,
	} {
		if v == "" {
			t.Errorf("entry.%s empty (FR-001 requires real provenance)", field)
		}
	}
	if e.Trust != "reviewed" {
		t.Errorf("trust = %q, want reviewed for an imported skill", e.Trust)
	}
	if !strings.HasSuffix(e.Dir, "hunt-x") {
		t.Errorf("dir = %q", e.Dir)
	}
	// Idempotence: second run must not touch the copied file (mtime proof).
	before, err := os.Stat(entryPath)
	if err != nil {
		t.Fatal(err)
	}
	res2 := mustImport(t, f.opts())
	if len(res2.Imported) != 0 || len(res2.Skipped) != 1 {
		t.Fatalf("second run res=%+v (want 1 skipped, 0 imported)", res2)
	}
	after, err := os.Stat(entryPath)
	if err != nil {
		t.Fatal(err)
	}
	if !before.ModTime().Equal(after.ModTime()) {
		t.Errorf("mtime changed on no-op run: %v → %v (SC-003 violated)", before.ModTime(), after.ModTime())
	}
}

// Dedupe + skip semantics: an existing skill with the same name is skipped
// unless --force, and a hand-written skill (on disk, no manifest entry) is
// never taken over silently.
func TestDedupeAndHandwrittenProtection(t *testing.T) {
	f := newFixture(t)
	f.addSkill("cbh", "dup", okSkill)
	f.selection("", "| 1 | `dup` | cbh `dup` | web | - | - |")

	// First import.
	mustImport(t, f.opts())

	// Hand-written skill with no manifest entry must not be overwritten.
	hw := filepath.Join(f.dest, "dup")
	opts := f.opts()
	opts.names = []string{"dup"}
	// Remove the manifest entry to simulate hand-written.
	m := readManifest(t, filepath.Join(f.dest, "library.json"))
	m.Skills = nil
	if err := saveManifest(filepath.Join(f.dest, "library.json"), m); err != nil {
		t.Fatal(err)
	}
	res := mustImport(t, opts)
	if len(res.Refused) != 1 || !strings.Contains(res.Reasons[0], "hand-written") {
		t.Fatalf("res=%+v, want refusal naming hand-written", res)
	}
	if _, err := os.Stat(hw); err != nil {
		t.Fatalf("hand-written dir removed: %v", err)
	}

	// Manifest-known + unchanged → skipped without write; --force → re-import.
	opts.force = true
	res = mustImport(t, opts)
	if len(res.Imported) != 1 {
		t.Fatalf("force re-import res=%+v", res)
	}
	opts.force = false
	res = mustImport(t, opts)
	if len(res.Skipped) != 1 {
		t.Fatalf("unchanged re-run res=%+v, want skip", res)
	}
}

// The three planted bad skills are all refused with distinct reasons, and
// none of them reaches the destination (User Story 2 / SC-002).
func TestPlantedBadSkillsRefused(t *testing.T) {
	f := newFixture(t)
	f.addSkill("cbh", "no-description", "---\nname: no-description\nlicense: MIT\n---\n\nbody\n")
	f.addSkill("cbh", "name-mismatch", "---\nname: other-name\ndescription: \"desc\"\n---\n\nbody\n")
	f.addSkill("cbh", "oversize", "---\nname: oversize\ndescription: \"desc\"\n---\n\n"+strings.Repeat("payload ", 64*1024/8)+"\n")
	f.selection("",
		"| 1 | `no-description` | cbh `no-description` | web | - | - |",
		"| 2 | `name-mismatch` | cbh `name-mismatch` | web | - | - |",
		"| 3 | `oversize` | cbh `oversize` | web | - | - |",
	)
	res := mustImport(t, f.opts())
	if len(res.Refused) != 3 {
		t.Fatalf("res=%+v, want 3 refusals", res)
	}
	reasons := strings.Join(res.Reasons, "\n")
	if !strings.Contains(reasons, "no description") {
		t.Errorf("missing-description refusal not named: %s", reasons)
	}
	if !strings.Contains(reasons, "differs from directory name") {
		t.Errorf("name-mismatch refusal not named: %s", reasons)
	}
	if !strings.Contains(reasons, "cap is") {
		t.Errorf("size-cap refusal not named with measured size: %s", reasons)
	}
	for _, name := range []string{"no-description", "name-mismatch", "oversize"} {
		if _, err := os.Stat(filepath.Join(f.dest, name)); !os.IsNotExist(err) {
			t.Errorf("refused skill %s reached the destination", name)
		}
	}
	if len(res.Imported) != 0 {
		t.Errorf("imported=%v", res.Imported)
	}
}

// A traversal name and a Windows reserved name are refused (G-auth).
func TestTraversalAndReservedNamesRefused(t *testing.T) {
	f := newFixture(t)
	f.addSkill("cbh", "safe", okSkill)
	f.selection("",
		"| 1 | `../evil` | cbh `safe` | web | - | - |",
		"| 2 | `CON` | cbh `safe` | web | - | - |",
	)
	res := mustImport(t, f.opts())
	if len(res.Refused) != 2 {
		t.Fatalf("res=%+v, want 2 refusals", res)
	}
	joined := strings.Join(res.Reasons, "\n")
	if !strings.Contains(joined, `does not match`) {
		t.Errorf("regex refusal missing: %s", joined)
	}
	if _, err := os.Stat(filepath.Join(f.dest, "..", "evil")); !os.IsNotExist(err) {
		t.Errorf("traversal path created")
	}
}

// A symlinked source resolving outside the declared root is refused (plan §3
// step 1). Skipped on platforms where symlinks cannot be created without
// privileges.
func TestSymlinkEscapeRefused(t *testing.T) {
	f := newFixture(t)
	// The real skill lives OUTSIDE the declared root; the alias directory
	// inside the root holds only a symlink to it.
	outside := t.TempDir()
	outsideSkill := filepath.Join(outside, "escskill")
	if err := os.MkdirAll(outsideSkill, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(outsideSkill, "SKILL.md"), []byte(okSkill), 0o644); err != nil {
		t.Fatal(err)
	}
	aliasDir := filepath.Join(f.root, "esc-alias")
	if err := os.MkdirAll(aliasDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outsideSkill, filepath.Join(aliasDir, "escskill")); err != nil {
		t.Skipf("symlinks unavailable on this platform: %v", err)
	}
	aliasDirs["esc"] = "esc-alias"
	t.Cleanup(func() { delete(aliasDirs, "esc") })

	f.selection("", "| 1 | `escskill` | esc `escskill` | web | - | - |")
	res := mustImport(t, f.opts())
	if len(res.Refused) != 1 || !strings.Contains(res.Reasons[0], "outside the declared root") {
		t.Fatalf("res=%+v, want symlink-escape refusal", res)
	}
	if _, err := os.Stat(filepath.Join(f.dest, "escskill")); !os.IsNotExist(err) {
		t.Errorf("escaped skill was copied")
	}
}

// Requirement resolution (FR-004): a declared binary absent from PATH marks
// the skill degraded with the name recorded; present binaries resolve to ok.
func TestRequirementResolutionMarksDegraded(t *testing.T) {
	f := newFixture(t)
	f.addSkill("cbh", "needs-jadx", okSkill)
	f.addSkill("cbh", "needs-mcp", "---\nname: needs-mcp\ndescription: \"d\"\nmcps: unregistered-mcp\n---\nbody")
	f.addSkill("cbh", "needs-browser", "---\nname: needs-browser\ndescription: \"d\"\nmcps: browser\n---\nbody")
	f.selection("",
		"| 1 | `needs-jadx` | cbh `needs-jadx` | mobile | bins: surely-absent-binary-xyz | - |",
		"| 2 | `needs-mcp` | cbh `needs-mcp` | web | - | - |",
		"| 3 | `needs-browser` | cbh `needs-browser` | web | - | - |",
	)
	res := mustImport(t, f.opts())
	m := readManifest(t, filepath.Join(f.dest, "library.json"))
	byName := map[string]LibraryEntry{}
	for _, e := range m.Skills {
		byName[e.Name] = e
	}
	e := byName["needs-jadx"]
	if e.Status != "degraded" || len(e.Unmet) != 1 || e.Unmet[0] != "binary surely-absent-binary-xyz" {
		t.Errorf("needs-jadx status=%q unmet=%v", e.Status, e.Unmet)
	}
	e = byName["needs-mcp"]
	if e.Status != "degraded" || len(e.Unmet) != 1 || e.Unmet[0] != "mcp unregistered-mcp" {
		t.Errorf("needs-mcp status=%q unmet=%v", e.Status, e.Unmet)
	}
	e = byName["needs-browser"]
	if e.Status != "ok" || len(e.Unmet) != 0 {
		t.Errorf("needs-browser status=%q unmet=%v, want ok", e.Status, e.Unmet)
	}
	if res.Degraded[0] != "needs-jadx" {
		t.Errorf("summary degraded list = %v", res.Degraded)
	}
}

// A duplicate name across two sources is refused, never shadowed (FR-007).
func TestDuplicateNameRefused(t *testing.T) {
	f := newFixture(t)
	f.addSkill("cbh", "same", okSkill)
	f.addSkill("aih", "same", okSkill)
	f.selection("",
		"| 1 | `same` | cbh `same` | web | - | first |",
		"| 2 | `same` | aih `same` | web | - | second |",
	)
	res := mustImport(t, f.opts())
	if len(res.Refused) != 1 || !strings.Contains(res.Reasons[0], "duplicate name") {
		t.Fatalf("res=%+v, want one duplicate refusal", res)
	}
	m := readManifest(t, filepath.Join(f.dest, "library.json"))
	if len(m.Skills) != 1 {
		t.Errorf("manifest has %d entries, want exactly one", len(m.Skills))
	}
}

// Dry run writes nothing at all.
func TestDryRunWritesNothing(t *testing.T) {
	f := newFixture(t)
	f.addSkill("cbh", "dry", okSkill)
	f.selection("", "| 1 | `dry` | cbh `dry` | web | - | - |")
	opts := f.opts()
	opts.dryRun = true
	res := mustImport(t, opts)
	if len(res.Imported) != 1 {
		t.Fatalf("res=%+v", res)
	}
	if _, err := os.Stat(filepath.Join(f.dest, "dry")); !os.IsNotExist(err) {
		t.Errorf("dry run copied the skill")
	}
	if _, err := os.Stat(filepath.Join(f.dest, "library.json")); !os.IsNotExist(err) {
		t.Errorf("dry run wrote the manifest")
	}
}

// remove deletes the directory and the manifest entry, and refuses a
// hand-written skill that has no manifest entry (FR-008).
func TestRemoveManifestOnly(t *testing.T) {
	f := newFixture(t)
	f.addSkill("cbh", "gone", okSkill)
	f.selection("", "| 1 | `gone` | cbh `gone` | web | - | - |")
	mustImport(t, f.opts())

	// Hand-written skill: present on disk, absent from the manifest.
	hwDir := filepath.Join(f.dest, "handmade")
	if err := os.MkdirAll(hwDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(hwDir, "SKILL.md"), []byte(okSkill), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := runRemove(filepath.Join(f.dest, "library.json"), f.dest, "handmade"); err == nil {
		t.Errorf("remove of a manifest-absent skill must refuse")
	}
	if _, err := os.Stat(hwDir); err != nil {
		t.Errorf("hand-written dir was removed")
	}

	if err := runRemove(filepath.Join(f.dest, "library.json"), f.dest, "gone"); err != nil {
		t.Fatalf("remove: %v", err)
	}
	if _, err := os.Stat(filepath.Join(f.dest, "gone")); !os.IsNotExist(err) {
		t.Errorf("dir not removed")
	}
	m := readManifest(t, filepath.Join(f.dest, "library.json"))
	if len(m.Skills) != 0 {
		t.Errorf("manifest entry not dropped: %+v", m.Skills)
	}
}

// verify reports drift: locally editing an imported SKILL.md makes verify
// fail with the hash difference (FR-010 modification state).
func TestVerifyDetectsLocalEdit(t *testing.T) {
	f := newFixture(t)
	f.addSkill("cbh", "watched", okSkill)
	f.selection("", "| 1 | `watched` | cbh `watched` | web | - | - |")
	mustImport(t, f.opts())

	if err := runVerify(filepath.Join(f.dest, "library.json"), f.dest); err != nil {
		t.Fatalf("clean verify failed: %v", err)
	}
	md := filepath.Join(f.dest, "watched", "SKILL.md")
	if err := os.WriteFile(md, []byte("---\nname: watched\ndescription: \"edited locally\"\n---\nbody"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := runVerify(filepath.Join(f.dest, "library.json"), f.dest); err == nil {
		t.Errorf("verify must fail after a local edit")
	}
}

// The BOM corruption mode: a UTF-8 BOM in front of the `---` hides the whole
// frontmatter from the norma loader and silently empties name+description.
// The importer strips the BOM on copy, so a BOM'd source still produces a
// skill the loader can parse (mirrors server/shipped_skills_test.go).
func TestBOMStrippedOnImport(t *testing.T) {
	f := newFixture(t)
	f.addSkill("cbh", "bombed", "\xEF\xBB\xBF---\nname: bombed\ndescription: \"stripped on copy\"\n---\nbody")
	f.selection("", "| 1 | `bombed` | cbh `bombed` | web | - | - |")
	res := mustImport(t, f.opts())
	if len(res.Imported) != 1 || len(res.Refused) != 0 {
		t.Fatalf("res=%+v, want clean import with BOM stripped", res)
	}
	raw, err := os.ReadFile(filepath.Join(f.dest, "bombed", "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.HasPrefix(string(raw), "\xEF\xBB\xBF") {
		t.Errorf("BOM survived the copy")
	}
	if !strings.HasPrefix(string(raw), "---") {
		t.Errorf("copied SKILL.md does not start with frontmatter")
	}
	// The manifest hash is of the canonical (stripped) bytes: verifying right
	// after import must be clean.
	if err := runVerify(filepath.Join(f.dest, "library.json"), f.dest); err != nil {
		t.Errorf("verify after import: %v", err)
	}
}

// A changed selection row (different reason) must be picked up by a re-import
// with --force and REWRITE the manifest. This guards the shallow-copy aliasing
// bug where a `before := *manifest` snapshot shared the Skills backing array
// and made every change look like a no-op.
func TestManifestRewrittenWhenEntryChanges(t *testing.T) {
	f := newFixture(t)
	f.addSkill("cbh", "changelog", okSkill)
	f.selection("", "| 1 | `changelog` | cbh `changelog` | web | - | first reason |")
	mustImport(t, f.opts())

	mp := filepath.Join(f.dest, "library.json")
	h1 := fileHash(t, mp)

	f.selection("", "| 1 | `changelog` | cbh `changelog` | web | - | changed reason |")
	opts := f.opts()
	opts.force = true
	res := mustImport(t, opts)
	if len(res.Imported) != 1 {
		t.Fatalf("res=%+v", res)
	}
	h2 := fileHash(t, mp)
	if h1 == h2 {
		t.Errorf("manifest bytes unchanged after an entry change (aliased snapshot bug)")
	}
	m := readManifest(t, mp)
	if m.Skills[0].Notes != "changed reason" {
		t.Errorf("notes=%q, want the changed reason", m.Skills[0].Notes)
	}
}

func fileHash(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// Manifest serialization is stable: saving, loading and saving again produces
// identical bytes (used by the idempotence check).
func TestManifestRoundTripStable(t *testing.T) {
	m := &LibraryManifest{Version: 1, GeneratedAt: "2026-01-01T00:00:00Z"}
	m.Skills = append(m.Skills, LibraryEntry{
		Name: "a", Dir: "skills/a", Source: "src", SourceRef: "git:abc12345",
		ImportedAt: "2026-01-01T00:00:00Z", SHA256: strings.Repeat("ab", 32),
		Trust: "reviewed", Roles: []string{"web"}, Tags: []string{"web"},
		Requires: LibraryRequires{MCPs: []string{}, Binaries: []string{"curl"}},
		License:  "MIT", Status: "ok",
	})
	p := filepath.Join(t.TempDir(), "library.json")
	if err := saveManifest(p, m); err != nil {
		t.Fatal(err)
	}
	b1, _ := os.ReadFile(p)
	m2, err := loadManifest(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := saveManifest(p, m2); err != nil {
		t.Fatal(err)
	}
	b2, _ := os.ReadFile(p)
	if string(b1) != string(b2) {
		t.Errorf("round trip changed the bytes")
	}
	var doc map[string]any
	if err := json.Unmarshal(b1, &doc); err != nil {
		t.Fatalf("not valid JSON: %v", err)
	}
	for _, key := range []string{"version", "generated_at", "skills"} {
		if _, ok := doc[key]; !ok {
			t.Errorf("manifest JSON missing %q", key)
		}
	}
}

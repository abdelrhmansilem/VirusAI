// Package main implements the skill-library importer for phase 005A: it copies
// curated skills from a source corpus into skills/, validates them before the
// copy, and maintains skills/library.json (the manifest with provenance, trust,
// roles and requirement status that the rest of the system reads).
//
// Run by a developer, never by the server (plan §3):
//
//	skillimport --selection specs/005A-skill-library/SELECTION.md --dest skills --dry-run
//	skillimport --name hunt-ssrf --force
//	skillimport --verify
//	skillimport --remove hunt-ssrf
//
// Exit codes: 0 clean, 1 refused items present, 2 usage error.
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const (
	// manifestVersion is the library.json schema version this tool writes.
	manifestVersion = 1

	// FR-006 size caps: SKILL.md at 64 KB, whole skill directory at 2 MB.
	maxSkillMDBytes  = 64 * 1024
	maxSkillDirBytes = 2 * 1024 * 1024
)

// LibraryRequires are the declared external dependencies of one skill
// (FR-001): MCP server names resolved against the registered set, and
// binaries resolved against PATH.
type LibraryRequires struct {
	MCPs     []string `json:"mcps"`
	Binaries []string `json:"binaries"`
}

// LibraryEntry is one manifest row (FR-001). Status carries the requirement
// outcome recorded at import time: "ok" or "degraded" (FR-004); Unmet lists
// the concrete missing requirement names ("mcp foo" / "binary jadx").
type LibraryEntry struct {
	Name       string `json:"name"`
	Dir        string `json:"dir"`
	Source     string `json:"source"`
	SourceRef  string `json:"source_ref"`
	ImportedAt string `json:"imported_at"`
	SHA256     string `json:"sha256"`
	// Pack names the source pack ("strix" for 005B). Empty on 005A rows, and
	// omitempty keeps those rows byte-identical to what 005A wrote.
	Pack     string          `json:"pack,omitempty"`
	Trust    string          `json:"trust"`
	Tags     []string        `json:"tags"`
	Roles    []string        `json:"roles"`
	Requires LibraryRequires `json:"requires"`
	License  string          `json:"license"`
	Notes    string          `json:"notes"`
	Status   string          `json:"status"`
	Unmet    []string        `json:"unmet,omitempty"`
}

// LibraryManifest is the whole skills/library.json document.
type LibraryManifest struct {
	Version     int            `json:"version"`
	GeneratedAt string         `json:"generated_at"`
	Skills      []LibraryEntry `json:"skills"`
}

// entryIndex returns the position of name in m.Skills (case-insensitive, FR-006
// edge case: names compare case-insensitively so a silent overwrite on Windows
// is impossible), or -1 when absent.
func (m *LibraryManifest) entryIndex(name string) int {
	for i := range m.Skills {
		if strings.EqualFold(m.Skills[i].Name, name) {
			return i
		}
	}
	return -1
}

// upsert replaces or appends the entry, keeping manifest order deterministic:
// appended entries land at the end in the order they were first imported, and
// the 200-skill cap in the server enforces that same order. Every slice is
// normalised to a non-nil value so library.json always serializes real arrays.
func (m *LibraryManifest) upsert(e LibraryEntry) {
	e.Tags = orEmpty(e.Tags)
	e.Roles = orEmpty(e.Roles)
	e.Requires.MCPs = orEmpty(e.Requires.MCPs)
	e.Requires.Binaries = orEmpty(e.Requires.Binaries)
	if i := m.entryIndex(e.Name); i >= 0 {
		m.Skills[i] = e
		return
	}
	m.Skills = append(m.Skills, e)
}

// loadManifest reads skills/library.json. A missing file is an empty manifest
// (first import on a clean checkout), a malformed one is an error.
func loadManifest(path string) (*LibraryManifest, error) {
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return &LibraryManifest{Version: manifestVersion}, nil
	}
	if err != nil {
		return nil, err
	}
	var m LibraryManifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	if m.Version == 0 {
		m.Version = manifestVersion
	}
	return &m, nil
}

// saveManifest writes library.json with a stable formatting (2-space indent,
// trailing newline) so a no-op rewrite is byte-identical and idempotence
// (FR-002) can be proven with a hash diff.
func saveManifest(path string, m *LibraryManifest) error {
	raw, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	// Write only when the bytes change. T010 asserts "zero writes on the second
	// run" by mtime, and an unconditional rewrite makes that assertion impossible
	// to keep honestly: the content was identical, but the file was touched.
	if existing, err := os.ReadFile(path); err == nil && string(existing) == string(raw) {
		return nil
	}
	return os.WriteFile(path, raw, 0o644)
}

// canonicalSkillMD returns the canonical SKILL.md content: UTF-8 BOM stripped
// and CRLF normalised to LF. The sha256 recorded in the manifest is the hash
// of THIS canonical form, so a verify on Windows, Linux or a fresh checkout of
// the same commit agrees (the repo's .gitattributes stores *.md as LF). The
// same canonicalisation is what the norma parser needs — a leading BOM makes
// it miss the frontmatter entirely and silently empty the metadata.
func canonicalSkillMD(raw []byte) []byte {
	raw = []byte(strings.ReplaceAll(string(raw), "\r\n", "\n"))
	raw = []byte(strings.TrimPrefix(string(raw), "\xEF\xBB\xBF"))
	return raw
}

// hashSkillMD hashes the canonical form of the SKILL.md at dir.
func hashSkillMD(dir string) (string, error) {
	raw, err := os.ReadFile(filepath.Join(dir, "SKILL.md"))
	if err != nil {
		return "", err
	}
	return hashOf(canonicalSkillMD(raw)), nil
}

// hashOf hashes already-canonical SKILL.md bytes.
func hashOf(canonical []byte) string {
	sum := sha256.Sum256(canonical)
	return hex.EncodeToString(sum[:])
}

// skillDirSize walks dir and returns the total byte size of all regular files,
// refusing nothing — the caller compares it against maxSkillDirBytes. It stops
// early with an error on unreadable entries so a size can never be understated.
func skillDirSize(dir string) (int64, error) {
	var total int64
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		total += info.Size()
		return nil
	})
	return total, err
}

// sortedNames returns names in a deterministic order for summary output.
func sortedNames(names []string) []string {
	out := append([]string(nil), names...)
	sort.Strings(out)
	return out
}

package server

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/Autumn-27/norma/skill"
)

// Phase 005A skill library — pure manifest handling for the loader side.
// The importer (cmd/skillimport) writes skills/library.json; everything the
// server needs to decide what reaches an agent lives here as pure functions
// (plan §4): manifest loading, requirement classification, degraded filtering,
// the 200-skill cap and the description-byte budget. No DB, no filesystem
// writes; callers wire these into the runtime.

const (
	// SkillLibraryCap is the hard cap on loaded skills (FR-006): the
	// description list must stay bounded so the Skill tool stays usable.
	SkillLibraryCap = 200

	// skillDescriptionBudgetBytes is the prompt budget for the aggregated
	// skill descriptions (plan §8: "measure the description bytes in a test
	// and fail above 24 KB").
	skillDescriptionBudgetBytes = 24 * 1024
)

// libraryTrustVocabulary is the FR-001 trust set.
var libraryTrustVocabulary = map[string]bool{
	"first-party": true,
	"reviewed":    true,
	"unreviewed":  true,
}

// LibraryRequires mirrors the manifest's requires object.
type LibraryRequires struct {
	MCPs     []string `json:"mcps"`
	Binaries []string `json:"binaries"`
}

// LibraryEntry mirrors one skills/library.json row (see
// skills/manifest.schema.json for the field contract).
type LibraryEntry struct {
	Name       string          `json:"name"`
	Dir        string          `json:"dir"`
	Source     string          `json:"source"`
	SourceRef  string          `json:"source_ref"`
	ImportedAt string          `json:"imported_at"`
	SHA256     string          `json:"sha256"`
	Trust      string          `json:"trust"`
	Tags       []string        `json:"tags"`
	Roles      []string        `json:"roles"`
	Requires   LibraryRequires `json:"requires"`
	License    string          `json:"license"`
	Notes      string          `json:"notes"`
	Status     string          `json:"status"`
	Unmet      []string        `json:"unmet,omitempty"`
	// Pack names the source pack ("strix" for 005B). Empty on first-party rows.
	Pack string `json:"pack,omitempty"`
}

// LibraryManifest is the whole skills/library.json document.
type LibraryManifest struct {
	Version     int            `json:"version"`
	GeneratedAt string         `json:"generated_at"`
	Skills      []LibraryEntry `json:"skills"`
}

// LoadSkillLibrary reads skills/library.json. A missing file is not an error:
// the caller then treats every on-disk skill as hand-written (plan §4), so
// (nil, nil) means "no manifest". The skill gate (skill_gate.go) is what decides
// what that means for an agent: it offers the skills as before but logs that
// their requirement status is unknown, rather than pretending the manifest was
// read. An unreadable or corrupt manifest is an error and the gate offers
// nothing.
func LoadSkillLibrary(path string) (*LibraryManifest, error) {
	raw, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var m LibraryManifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, err
	}
	return &m, nil
}

// requirementUnmet classifies one requirement set against the available sets
// (FR-004 at run time): every MCP must be registered, every binary must have
// been resolvable. The returned names are the UI-facing reason fragments.
func requirementUnmet(reqs LibraryRequires, mcps, binaries map[string]bool) []string {
	var unmet []string
	for _, m := range reqs.MCPs {
		if !mcps[strings.ToLower(m)] {
			unmet = append(unmet, "mcp "+m)
		}
	}
	for _, b := range reqs.Binaries {
		if !binaries[b] {
			unmet = append(unmet, "binary "+b)
		}
	}
	sort.Strings(unmet)
	return unmet
}

// SkillUnavailableReason renders the Skills-page reason string for a skill
// whose requirements are not met (FR-004 / FR-005: "the Skills page MUST show
// why"). Empty when everything is available.
func SkillUnavailableReason(e LibraryEntry, mcps, binaries map[string]bool) string {
	unmet := requirementUnmet(e.Requires, mcps, binaries)
	if len(unmet) == 0 {
		return ""
	}
	return "unmet: " + strings.Join(unmet, "; ")
}

// FilterSkillsForRun splits the manifest entries into what an agent may see
// and what must be hidden (FR-005, plan §4 "simpler and safer": a degraded
// skill is filtered out entirely). Availability maps are lowercase MCP names
// and PATH-resolved binary names. Order is preserved — manifest order is the
// deterministic order the cap enforces.
func FilterSkillsForRun(entries []LibraryEntry, mcps, binaries map[string]bool) (available, degraded []LibraryEntry) {
	for _, e := range entries {
		if len(requirementUnmet(e.Requires, mcps, binaries)) == 0 {
			available = append(available, e)
		} else {
			degraded = append(degraded, e)
		}
	}
	return available, degraded
}

// CapSkills enforces the FR-006 hard cap deterministically: manifest order
// wins, everything past the cap is dropped (the caller warns at startup).
func CapSkills(entries []LibraryEntry, max int) (kept, overflow []LibraryEntry) {
	if max <= 0 {
		max = SkillLibraryCap
	}
	if len(entries) <= max {
		return entries, nil
	}
	return entries[:max], entries[max:]
}

// skillDescClip is the per-description clip the norma Skill listing applies
// (norma/skill maxSkillDescChars = 500) before rendering the available-skills
// block. The prompt cost of a description is therefore min(len, 500) bytes,
// not the raw frontmatter length.
const skillDescClip = 500

// SkillDescriptionsBytes sums the prompt cost of the skill descriptions: what
// the Skill tool listing actually renders — each description clipped at the
// norma listing limit (500 chars) plus the "- name: " line overhead. The
// budget guards the prompt: descriptions are the only per-skill text that
// reaches every turn.
func SkillDescriptionsBytes(skills []skill.Skill) int {
	total := 0
	for _, s := range skills {
		desc := s.Description
		if len(desc) > skillDescClip {
			desc = desc[:skillDescClip] + "…"
		}
		total += len(desc) + len(s.Name) + 9 // "- " + name + ": " separators
	}
	return total
}

// SkillDescriptionBudgetExceeded reports whether the aggregated description
// bytes are over the prompt budget (plan §8 — asserted by a test on the
// shipped library).
func SkillDescriptionBudgetExceeded(totalBytes int) bool {
	return totalBytes > skillDescriptionBudgetBytes
}

// canonicalSkillMDContent returns the canonical SKILL.md form: UTF-8 BOM
// stripped and CRLF normalised to LF. This is the exact content the manifest
// sha256 is computed over (same rule as the importer), so hash comparisons
// agree on Windows checkouts, Linux CI and fresh clones alike.
func canonicalSkillMDContent(raw []byte) []byte {
	raw = []byte(strings.ReplaceAll(string(raw), "\r\n", "\n"))
	raw = []byte(strings.TrimPrefix(string(raw), "\xEF\xBB\xBF"))
	return raw
}

// SkillEntryModified reports whether a manifest entry's SKILL.md drifted from
// the recorded hash (FR-010 modification state for the Skills page). A missing
// directory or file counts as modified — the skill cannot be served as
// recorded.
func SkillEntryModified(e LibraryEntry, skillsDir string) bool {
	raw, err := os.ReadFile(filepath.Join(libraryEntryDir(skillsDir, e), "SKILL.md"))
	if err != nil {
		return true
	}
	sum := sha256.Sum256(canonicalSkillMDContent(raw))
	return hex.EncodeToString(sum[:]) != e.SHA256
}

// libraryEntryDir resolves where a manifest row lives under skillsDir.
//
// The manifest dir has two shapes. A first-party row stores the full path it was
// imported to; a pack row stores the relative "<pack>/<category>/<source-name>".
// A relative dir is joined to skillsDir, an absolute one is used as it is.
func libraryEntryDir(skillsDir string, e LibraryEntry) string {
	// A first-party row is served from <skillsDir>/<name> when that directory is
	// there, whatever absolute path the row recorded at import time - the manifest
	// may have been written on another machine.
	if e.Name != "" {
		if dir := filepath.Join(skillsDir, e.Name); dirExistsAt(dir) {
			return dir
		}
	}
	rel := e.Dir
	if rel == "" {
		rel = e.Name
	}
	dir := filepath.FromSlash(rel)
	if filepath.IsAbs(dir) {
		return dir
	}
	return filepath.Join(skillsDir, dir)
}

// dirExistsAt reports whether path is a directory.
func dirExistsAt(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// libraryEntryNameMatchesDir reports whether a row's name agrees with where it
// lives. A first-party row's directory is named exactly like the entry; a pack
// row's basename is the source name, which is the suffix of
// "<category>-<source-name>".
func libraryEntryNameMatchesDir(e LibraryEntry) bool {
	base := filepath.Base(filepath.FromSlash(e.Dir))
	return base == e.Name || strings.HasSuffix(e.Name, "-"+base)
}

// skillDirForName resolves where an existing skill lives, for the callers that
// read or edit one skill by name. A first-party skill sits at <skillDir>/<name>; a
// 005B pack skill sits at <skillDir>/<pack>/<category>/<source-name> and only the
// manifest knows that path. Building <skillDir>/<name> by hand is the mistake that
// made pack skills look missing here, in the importer's verify, and on the page.
func (s *Server) skillDirForName(name string) (string, bool) {
	if dir := filepath.Join(s.skillDir, name); dirExistsAt(dir) {
		return dir, true
	}
	if m, err := LoadSkillLibrary(filepath.Join(s.skillDir, "library.json")); err == nil {
		for _, e := range m.Skills {
			if e.Name != name {
				continue
			}
			dir := libraryEntryDir(s.skillDir, e)
			return dir, dirExistsAt(dir)
		}
	}
	return filepath.Join(s.skillDir, name), false
}

// ValidateLibraryEntry checks the structural contract of one manifest row:
// name agreeing with the directory, the FR-001 trust vocabulary, and a full-hash
// sha256. Returns the reason string when invalid, "" when fine.
func ValidateLibraryEntry(e LibraryEntry) string {
	if !libraryEntryNameMatchesDir(e) {
		return "name " + e.Name + " does not match dir " + e.Dir
	}
	if !libraryTrustVocabulary[e.Trust] {
		return "trust " + e.Trust + " outside the FR-001 vocabulary"
	}
	if len(e.SHA256) != 64 {
		return "sha256 not a full 64-hex hash"
	}
	return ""
}

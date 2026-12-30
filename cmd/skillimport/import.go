package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// FR-003 / plan §7: destination directory name is validated against this
// regex; Windows reserved names are refused separately so no traversal, no
// absolute names, no CON/NUL tricks.
var skillNameRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,63}$`)

var windowsReserved = map[string]bool{
	"con": true, "prn": true, "aux": true, "nul": true,
	"com1": true, "com2": true, "com3": true, "com4": true, "com5": true,
	"com6": true, "com7": true, "com8": true, "com9": true,
	"lpt1": true, "lpt2": true, "lpt3": true, "lpt4": true, "lpt5": true,
	"lpt6": true, "lpt7": true, "lpt8": true, "lpt9": true,
}

// frontmatter is the subset of SKILL.md frontmatter the loader needs
// (FR-003). Unknown keys are ignored, matching the norma loader's behaviour.
type frontmatter struct {
	Name        string       `yaml:"name"`
	Description string       `yaml:"description"`
	License     string       `yaml:"license"`
	MCPs        scalarOrList `yaml:"mcps"`
}

// scalarOrList accepts an mcps value written either as a bare scalar
// ("ScopeSentry") or as a YAML list / comma form, matching the norma loader's
// stringOrList behaviour so validation agrees with what the server parses.
type scalarOrList []string

func (s *scalarOrList) UnmarshalYAML(value *yaml.Node) error {
	var str string
	if err := value.Decode(&str); err == nil {
		*s = splitList(str)
		return nil
	}
	var list []string
	if err := value.Decode(&list); err == nil {
		for _, p := range list {
			if p = strings.TrimSpace(p); p != "" {
				*s = append(*s, p)
			}
		}
	}
	return nil
}

// splitList splits a scalar list value ("a, b" or "[a, b]", quotes optional).
func splitList(v string) []string {
	v = strings.TrimSpace(v)
	v = strings.TrimPrefix(v, "[")
	v = strings.TrimSuffix(v, "]")
	var out []string
	for _, p := range strings.Split(v, ",") {
		if p = strings.TrimSpace(strings.Trim(p, `"' `)); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// importResult accumulates the summary counters (G-evidence: the summary with
// skipped and failed counts and each reason with the source path).
type importResult struct {
	Imported []string
	Skipped  []string
	Refused  []string
	Degraded []string
	Reasons  []string // one line per item: "<verb> <name>: <reason>"
}

func (r *importResult) refuse(name, reason string) {
	r.Refused = append(r.Refused, name)
	r.Reasons = append(r.Reasons, fmt.Sprintf("refused %s: %s", name, reason))
}

func (r *importResult) skip(name, reason string) {
	r.Skipped = append(r.Skipped, name)
	r.Reasons = append(r.Reasons, fmt.Sprintf("skipped %s: %s", name, reason))
}

func (r *importResult) markImported(name string) {
	r.Imported = append(r.Imported, name)
}

func (r *importResult) print() {
	fmt.Printf("imported=%d skipped=%d refused=%d degraded=%d\n",
		len(r.Imported), len(r.Skipped), len(r.Refused), len(r.Degraded))
	for _, line := range r.Reasons {
		fmt.Println("  " + line)
	}
}

// importOptions carries the resolved flags for one import run.
type importOptions struct {
	selectionPath string
	dest          string
	sourceRoot    string
	manifestPath  string
	names         []string // explicit --name / positional names
	all           bool
	force         bool
	dryRun        bool
	registeredMCP map[string]bool
}

// skipError marks a benign skip (reported in the summary, not a refusal).
type skipError struct{ msg string }

func (e *skipError) Error() string { return e.msg }

// runImport validates and copies every selected skill, updates the manifest
// and prints the summary. Refused items are accumulated (not fatal) so one
// bad skill does not block the rest; the exit code reflects them.
func runImport(opts importOptions) (importResult, error) {
	var res importResult
	sel, err := parseSelection(opts.selectionPath)
	if err != nil {
		return res, err
	}

	// FR-007: duplicate names across sources are refused, not shadowed —
	// check within the selection itself first (case-insensitive).
	seen := map[string]string{} // lowercased name → first source
	var wanted []selectionSkill
	for _, sk := range sel.New {
		key := strings.ToLower(sk.Name)
		if prev, dup := seen[key]; dup {
			res.refuse(sk.Name, fmt.Sprintf("duplicate name in selection (already selected from %s)", prev))
			continue
		}
		seen[key] = sk.Source
		if len(opts.names) == 0 || containsFold(opts.names, sk.Name) {
			wanted = append(wanted, sk)
		}
	}
	if len(opts.names) > 0 {
		for _, n := range opts.names {
			if _, ok := seen[strings.ToLower(n)]; !ok {
				return res, fmt.Errorf("name %q is not in the selection", n)
			}
		}
	}

	if err := os.MkdirAll(opts.dest, 0o755); err != nil {
		return res, err
	}
	manifest, err := loadManifest(opts.manifestPath)
	if err != nil {
		return res, err
	}
	// Idempotence snapshot: marshal BEFORE any mutation. A struct copy would
	// alias the Skills slice (upsert writes into the shared backing array) and
	// make every change look like a no-op.
	beforeBytes, err := json.Marshal(manifest)
	if err != nil {
		return res, err
	}

	// Bundled skills: verified and manifest-recorded, never copied (they are
	// already in the destination and owned by the repository).
	for _, sk := range sel.Bundled {
		if len(opts.names) > 0 && !containsFold(opts.names, sk.Name) {
			continue
		}
		created, err := ensureBundledEntry(opts, manifest, sk)
		if err != nil {
			res.refuse(sk.Name, err.Error())
			continue
		}
		if created {
			res.markImported(sk.Name)
		} else {
			res.skip(sk.Name, "first-party entry already recorded and unchanged")
		}
	}

	for _, sk := range wanted {
		err := importOne(opts, manifest, sk)
		if err == nil {
			res.markImported(sk.Name)
		} else {
			var se *skipError
			if errors.As(err, &se) {
				res.skip(sk.Name, se.msg)
			} else {
				res.refuse(sk.Name, err.Error())
			}
			continue
		}
		if i := manifest.entryIndex(sk.Name); i >= 0 && manifest.Skills[i].Status == "degraded" {
			res.Degraded = append(res.Degraded, sk.Name)
		}
	}

	// Idempotence (FR-002): write the manifest only when it actually changed;
	// a second run with no changes performs zero file writes (SC-003).
	if !opts.dryRun {
		afterBytes, err := json.Marshal(manifest)
		if err != nil {
			return res, err
		}
		if !bytes.Equal(beforeBytes, afterBytes) {
			manifest.GeneratedAt = nowRFC3339()
			if err := saveManifest(opts.manifestPath, manifest); err != nil {
				return res, err
			}
		}
	}
	return res, nil
}

// importOne runs the full validation pipeline for one skill (plan §3 steps
// 1-7) and, if everything passes, copies it and upserts the manifest entry.
func importOne(opts importOptions, manifest *LibraryManifest, sk selectionSkill) error {
	name := sk.Name
	if err := validateName(name); err != nil {
		return err
	}
	if i := manifest.entryIndex(name); i >= 0 && manifest.Skills[i].Trust == "first-party" {
		return fmt.Errorf("name collides with first-party skill %q (operator decision required)", name)
	}

	srcDir, err := resolveSourceDir(sk, opts.sourceRoot)
	if err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(srcDir, "SKILL.md")); err != nil {
		return fmt.Errorf("source %s has no SKILL.md: %v", toSlash(srcDir), err)
	}
	// Plan §3 step 1: refuse a symlinked source that resolves outside the
	// declared root.
	if err := checkSymlinkEscape(srcDir, opts.sourceRoot); err != nil {
		return err
	}

	// Plan §3 step 2: frontmatter must carry what the loader needs (FR-003).
	canonical, fm, err := readCanonicalFrontmatter(srcDir)
	if err != nil {
		return err
	}
	if strings.TrimSpace(fm.Description) == "" {
		return fmt.Errorf("frontmatter has no description (broken YAML or missing field)")
	}
	if fm.Name != "" && fm.Name != name {
		return fmt.Errorf("frontmatter name %q differs from directory name %q", fm.Name, name)
	}

	// Plan §3 step 3: size caps (FR-006).
	if int64(len(canonical)) > maxSkillMDBytes {
		return fmt.Errorf("SKILL.md is %d bytes, cap is %d", len(canonical), maxSkillMDBytes)
	}
	total, err := skillDirSize(srcDir)
	if err != nil {
		return fmt.Errorf("measure dir size: %v", err)
	}
	if total > maxSkillDirBytes {
		return fmt.Errorf("skill directory is %d bytes, cap is %d — refused whole, nothing partially copied", total, maxSkillDirBytes)
	}

	// Dedupe (FR-002 / FR-007 / edge cases): existing dir with the same name
	// → skip unless --force; a hand-written skill (on disk, absent from the
	// manifest) is never overwritten silently.
	destDir := filepath.Join(opts.dest, name)
	var existing *LibraryEntry
	if i := manifest.entryIndex(name); i >= 0 {
		existing = &manifest.Skills[i]
	}
	if dirExists(destDir) {
		switch {
		case existing == nil && !opts.force:
			return fmt.Errorf("%s already exists on disk but has no manifest entry (hand-written? --force takes it over)", toSlash(destDir))
		case existing != nil && !opts.force && existing.SHA256 == hashOf(canonical):
			return &skipError{msg: fmt.Sprintf("already imported from %s, content unchanged — no write", existing.Source)}
		case existing != nil && !opts.force:
			return &skipError{msg: fmt.Sprintf("already imported from %s, content differs (locally edited) — kept, use --force to overwrite", existing.Source)}
		}
	}

	// Plan §3 step 4: secret scan — count and path only, never the value
	// (FR-011 / SC-005).
	hits, _, err := scanSkillDir(srcDir)
	if err != nil {
		return fmt.Errorf("secret scan: %v", err)
	}
	for _, h := range hits {
		fmt.Printf("  secret-scan %s/%s: pattern %s, %d hit(s) — review (value not printed)\n", opts.dest, name, h.Pattern, h.Count)
	}

	// Plan §3 step 5: resolve requirements; unresolved are recorded and the
	// skill is marked degraded (FR-004).
	entry := buildEntry(sk, srcDir, canonical, fm, opts.dest)
	entry.Status, entry.Unmet = resolveRequirements(sk, fm, opts)

	// Plan §3 step 6: copy via temp dir then rename — a failed copy leaves
	// nothing behind.
	if !opts.dryRun {
		if err := copySkillTree(srcDir, destDir, opts.force); err != nil {
			return fmt.Errorf("copy: %v", err)
		}
	}

	// Plan §3 step 7: append or update the manifest entry. imported_at never
	// changes when the content is unchanged (plan §2).
	if existing != nil && existing.SHA256 == entry.SHA256 && existing.ImportedAt != "" {
		entry.ImportedAt = existing.ImportedAt
	}
	manifest.upsert(entry)
	return nil
}

// ensureBundledEntry makes sure a bundled skill has a first-party manifest
// entry with a real hash and real provenance (T-01). Bundled skills are never
// copied — they live in the repository. Returns whether an entry was created.
func ensureBundledEntry(opts importOptions, manifest *LibraryManifest, sk selectionSkill) (bool, error) {
	name := sk.Name
	if err := validateName(name); err != nil {
		return false, fmt.Errorf("bundled %s", err)
	}
	dir := filepath.Join(opts.dest, name)
	raw, err := os.ReadFile(filepath.Join(dir, "SKILL.md"))
	if err != nil {
		return false, fmt.Errorf("bundled skill missing under %s: %v", toSlash(dir), err)
	}
	canonical := canonicalSkillMD(raw)
	if i := manifest.entryIndex(name); i >= 0 {
		e := manifest.Skills[i]
		if e.Trust == "first-party" && e.SHA256 == hashOf(canonical) {
			return false, nil // already recorded, unchanged
		}
	}
	ref, at := bundledProvenance(opts.dest, name)
	entry := LibraryEntry{
		Name:       name,
		Dir:        toSlash(filepath.Join(opts.dest, name)),
		Source:     "bundled (VirusAI repository, " + toSlash(filepath.Join(opts.dest, name)) + ")",
		SourceRef:  ref,
		ImportedAt: at,
		SHA256:     hashOf(canonical),
		Trust:      "first-party",
		Roles:      sk.Roles,
		License:    "VirusAI (first-party)",
		Status:     "ok",
	}
	entry.Requires.MCPs = append(entry.Requires.MCPs, sk.Requirements.MCPs...)
	entry.Requires.Binaries = append(entry.Requires.Binaries, sk.Requirements.Binaries...)
	entry.Status, entry.Unmet = requirementStatus(Requirements{
		MCPs:     entry.Requires.MCPs,
		Binaries: entry.Requires.Binaries,
	}, opts.registeredMCP)
	manifest.upsert(entry)
	return true, nil
}

// bundledProvenance returns a real git ref + commit date for a bundled skill:
// the last commit that touched its directory. git runs with cwd = dest so the
// pathspec is relative to the skills dir itself. Zero provenance ("unknown")
// is impossible while git is available; the fallback records the day itself.
func bundledProvenance(dest, name string) (string, string) {
	run := func(args ...string) (string, bool) {
		cmd := exec.Command("git", args...)
		cmd.Dir = dest
		out, err := cmd.Output()
		if err != nil {
			return "", false
		}
		return strings.TrimSpace(string(out)), true
	}
	if h, ok := run("log", "-1", "--format=%h", "--", name); ok && h != "" {
		date, _ := run("log", "-1", "--format=%cI", "--", name)
		if date == "" {
			date = nowRFC3339()
		}
		return "git:" + h, date
	}
	if h, ok := run("rev-parse", "--short=8", "HEAD"); ok && h != "" {
		return "git:" + h, time.Now().UTC().Format("2006-01-02")
	}
	return "bundled", time.Now().UTC().Format("2006-01-02")
}

// buildEntry assembles the manifest row for one imported skill from the
// selection metadata and the parsed frontmatter (FR-001 fields).
func buildEntry(sk selectionSkill, srcDir string, canonical []byte, fm frontmatter, dest string) LibraryEntry {
	// Source ref: a git pin when the source repo is one, else the file's own
	// modification date (SC-004: a real source and a real date on every row).
	ref := sourceRef(srcDir)
	if ref == "" {
		ref = "local-snapshot:" + fileDate(filepath.Join(srcDir, "SKILL.md"))
	}
	entry := LibraryEntry{
		Name:       sk.Name,
		Dir:        toSlash(filepath.Join(dest, sk.Name)),
		Source:     toSlash(srcDir),
		SourceRef:  ref,
		ImportedAt: nowRFC3339(),
		SHA256:     hashOf(canonical),
		Trust:      "reviewed", // curated through the five selection rules (plan §6)
		Tags:       orEmpty(sk.Roles),
		Roles:      orEmpty(sk.Roles),
		License:    firstNonEmpty(fm.License, "see source"),
		Notes:      sk.Reason,
	}
	entry.Requires.MCPs = append(entry.Requires.MCPs, fm.MCPs...)
	entry.Requires.MCPs = append(entry.Requires.MCPs, sk.Requirements.MCPs...)
	entry.Requires.Binaries = append(entry.Requires.Binaries, sk.Requirements.Binaries...)
	entry.Requires.MCPs = orEmpty(entry.Requires.MCPs)
	entry.Requires.Binaries = orEmpty(entry.Requires.Binaries)
	return entry
}

// resolveRequirements merges the frontmatter mcps and the selection-declared
// requirements, resolves them (plan §3 step 5) and returns the resulting
// status ("ok" / "degraded") plus the unmet names.
func resolveRequirements(sk selectionSkill, fm frontmatter, opts importOptions) (string, []string) {
	reqs := Requirements{
		MCPs:     append(append([]string{}, fm.MCPs...), sk.Requirements.MCPs...),
		Binaries: append([]string{}, sk.Requirements.Binaries...),
	}
	return requirementStatus(reqs, opts.registeredMCP)
}

// requirementStatus classifies one requirement set (FR-004): every MCP must be
// in the registered set, every binary must resolve on PATH. Anything missing
// marks the entry degraded with the concrete names recorded.
func requirementStatus(reqs Requirements, registeredMCP map[string]bool) (string, []string) {
	var unmet []string
	for _, m := range reqs.MCPs {
		if !registeredMCP[strings.ToLower(m)] {
			unmet = append(unmet, "mcp "+m)
		}
	}
	for _, b := range reqs.Binaries {
		if _, err := exec.LookPath(b); err != nil {
			unmet = append(unmet, "binary "+b)
		}
	}
	sort.Strings(unmet)
	if len(unmet) > 0 {
		return "degraded", unmet
	}
	return "ok", nil
}

// readCanonicalFrontmatter reads the source SKILL.md, canonicalises it (BOM
// strip + CRLF→LF) and parses the frontmatter the loader needs. The canonical
// bytes are returned for hashing and the later copy.
func readCanonicalFrontmatter(srcDir string) ([]byte, frontmatter, error) {
	raw, err := os.ReadFile(filepath.Join(srcDir, "SKILL.md"))
	if err != nil {
		return nil, frontmatter{}, err
	}
	canonical := canonicalSkillMD(raw)
	text := string(canonical)
	var fm frontmatter
	if !strings.HasPrefix(text, "---") {
		return canonical, fm, fmt.Errorf("SKILL.md has no frontmatter block")
	}
	rest := strings.TrimLeft(strings.TrimPrefix(text, "---"), "\n")
	i := strings.Index(rest, "\n---")
	if i < 0 {
		return canonical, fm, fmt.Errorf("SKILL.md frontmatter block is never closed")
	}
	if err := yaml.Unmarshal([]byte(rest[:i]), &fm); err != nil {
		return canonical, fm, fmt.Errorf("frontmatter YAML: %v", err)
	}
	return canonical, fm, nil
}

// checkSymlinkEscape refuses a source that resolves outside the declared root
// (plan §3 step 1, G-auth). The path is walked component by component: every
// component must be a regular directory, and the first symlinked component is
// resolved with EvalSymlinks and must land inside the root. Whole-path deep
// evaluation is deliberately avoided — on Windows EvalSymlinks fails with
// "cannot find the path" on plain directories whose name is a prefix of a
// sibling (8.3 short-name aliasing, e.g. `Skills` vs `Skills-Repos`), and a
// plain-directory corpus must import cleanly.
func checkSymlinkEscape(srcDir, sourceRoot string) error {
	rootAbs, err := filepath.Abs(sourceRoot)
	if err != nil {
		return err
	}
	srcAbs, err := filepath.Abs(srcDir)
	if err != nil {
		return err
	}
	rel, err := filepath.Rel(rootAbs, srcAbs)
	if err != nil || filepath.IsAbs(rel) {
		return fmt.Errorf("source %s is not inside the declared root %s", toSlash(srcDir), toSlash(rootAbs))
	}
	cur := rootAbs
	for _, comp := range strings.Split(rel, string(os.PathSeparator)) {
		if comp == "" || comp == "." {
			continue
		}
		cur = filepath.Join(cur, comp)
		info, err := os.Lstat(cur)
		if err != nil {
			return fmt.Errorf("source %s: component %s: %v", toSlash(srcDir), comp, err)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			real, err := filepath.EvalSymlinks(cur)
			if err != nil {
				return fmt.Errorf("source %s: symlink %s unreadable: %v", toSlash(srcDir), comp, err)
			}
			realAbs, err := filepath.Abs(real)
			if err != nil {
				return err
			}
			if !withinDir(rootAbs, realAbs) {
				return fmt.Errorf("source %s: symlink %s resolves to %s, outside the declared root %s", toSlash(srcDir), comp, toSlash(realAbs), toSlash(rootAbs))
			}
			continue
		}
		if !info.IsDir() {
			return fmt.Errorf("source %s: component %s is not a directory", toSlash(srcDir), comp)
		}
	}
	return nil
}

// copySkillTree copies a skill directory to dest/<name> via a temp sibling
// directory and a final rename. SKILL.md is written from its canonical form
// (BOM stripped, CRLF→LF) so the manifest hash and the norma parser see
// exactly the same bytes on every platform. When overwrite is set the existing
// directory is removed only AFTER the new copy is complete.
func copySkillTree(srcDir, destDir string, overwrite bool) error {
	parent := filepath.Dir(destDir)
	base := filepath.Base(destDir)
	tmp, err := os.MkdirTemp(parent, ".import-"+base+"-")
	if err != nil {
		return err
	}
	keep := false
	defer func() {
		if !keep {
			os.RemoveAll(tmp)
		}
	}()
	err = walkTree("", srcDir, func(rel, abs string) error {
		target := filepath.Join(tmp, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		if rel == "SKILL.md" {
			raw, err := os.ReadFile(abs)
			if err != nil {
				return err
			}
			return os.WriteFile(target, canonicalSkillMD(raw), 0o644)
		}
		info, err := os.Lstat(abs)
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return nil // never follow or copy symlinks out of the source corpus
		}
		data, err := os.ReadFile(abs)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o644)
	})
	if err != nil {
		return err
	}
	if overwrite {
		if err := os.RemoveAll(destDir); err != nil {
			return err
		}
	}
	if err := os.Rename(tmp, destDir); err != nil {
		return err
	}
	keep = true
	return nil
}

// validateName applies the plan §7 name rules.
func validateName(name string) error {
	if !skillNameRe.MatchString(name) {
		return fmt.Errorf("name %q does not match ^[a-z0-9][a-z0-9-]{1,63}$", name)
	}
	if strings.Contains(name, "..") || windowsReserved[strings.ToLower(name)] {
		return fmt.Errorf("name %q is a reserved name", name)
	}
	return nil
}

// runVerify recomputes every manifest entry's hash and consistency: sha256 vs
// disk, name vs directory, trust and status vocabulary. Returns a non-nil
// error when any entry is modified or missing (exit code 1).
func runVerify(manifestPath, dest string) error {
	m, err := loadManifest(manifestPath)
	if err != nil {
		return err
	}
	if len(m.Skills) == 0 {
		return fmt.Errorf("manifest %s has no entries", manifestPath)
	}
	ok, modified, missing := 0, 0, 0
	for _, e := range m.Skills {
		// The manifest dir is the authority on where the skill lives. A first-party
		// skill sits at <dest>/<name>; a pack skill sits at
		// <dest>/<pack>/<category>/<source-name> and its manifest name is
		// "<category>-<source-name>", so the directory basename is a suffix of the
		// name rather than the whole of it. Comparing the two as if every entry were
		// first-party reported all 67 pack skills as MISSING on a freshly imported,
		// untouched pack - drift that did not exist.
		// The manifest dir is the authority on where the skill lives, and it has two
		// shapes: a first-party entry stores the full path it was imported to, a pack
		// entry stores the relative "<pack>/<category>/<source-name>". A relative dir is
		// joined to dest; an absolute one is used as it is.
		rel := e.Dir
		if rel == "" {
			rel = e.Name
		}
		dir := filepath.FromSlash(rel)
		if !filepath.IsAbs(dir) {
			dir = filepath.Join(dest, dir)
		}
		if !dirExists(dir) {
			fmt.Printf("MISSING  %s (%s)\n", e.Name, rel)
			missing++
			continue
		}
		// A first-party skill's directory is named exactly like the entry. A pack
		// skill's basename is its source name, which is the suffix of
		// "<category>-<source-name>".
		base := filepath.Base(dir)
		if base != e.Name && !strings.HasSuffix(e.Name, "-"+base) {
			fmt.Printf("MODIFIED %s: manifest dir %s does not match name\n", e.Name, rel)
			modified++
			continue
		}
		h, err := hashSkillMD(dir)
		if err != nil {
			fmt.Printf("MISSING  %s: SKILL.md unreadable: %v\n", e.Name, err)
			missing++
			continue
		}
		if h != e.SHA256 {
			fmt.Printf("MODIFIED %s: sha256 %s on disk != manifest %s (locally edited after import?)\n", e.Name, shortHash(h), shortHash(e.SHA256))
			modified++
			continue
		}
		if e.Trust != "first-party" && e.Trust != "reviewed" && e.Trust != "unreviewed" {
			fmt.Printf("MODIFIED %s: trust %q outside the FR-001 vocabulary\n", e.Name, e.Trust)
			modified++
			continue
		}
		fmt.Printf("ok       %s  trust=%s status=%s sha256=%s\n", e.Name, e.Trust, e.Status, shortHash(e.SHA256))
		ok++
	}
	fmt.Printf("verify: %d ok, %d modified, %d missing, %d total\n", ok, modified, missing, len(m.Skills))
	if modified+missing > 0 {
		return errors.New("verify found drift")
	}
	return nil
}

// runRemove deletes one manifest-known skill's directory and entry (FR-008):
// never a hand-written skill that is absent from the manifest.
func runRemove(manifestPath, dest, name string) error {
	m, err := loadManifest(manifestPath)
	if err != nil {
		return err
	}
	i := m.entryIndex(name)
	if i < 0 {
		return fmt.Errorf("refusing to remove %q: no manifest entry (hand-written skills are never removed by the tool)", name)
	}
	e := m.Skills[i]
	dir := filepath.Join(dest, e.Name)
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	m.Skills = append(m.Skills[:i], m.Skills[i+1:]...)
	m.GeneratedAt = nowRFC3339()
	if err := saveManifest(manifestPath, m); err != nil {
		return err
	}
	fmt.Printf("removed %s (dir %s, manifest entry dropped)\n", e.Name, dir)
	return nil
}

// runList prints the manifest as a table.
func runList(manifestPath string) error {
	m, err := loadManifest(manifestPath)
	if err != nil {
		return err
	}
	if len(m.Skills) == 0 {
		fmt.Println("(manifest empty)")
		return nil
	}
	fmt.Printf("%-32s %-12s %-9s %-30s %s\n", "NAME", "TRUST", "STATUS", "ROLES", "REF/SHA")
	for _, e := range m.Skills {
		fmt.Printf("%-32s %-12s %-9s %-30s %s/%s\n", e.Name, e.Trust, e.Status, strings.Join(e.Roles, ","), shortHash(e.SourceRef), shortHash(e.SHA256))
	}
	fmt.Printf("total: %d\n", len(m.Skills))
	return nil
}

// --- small helpers -------------------------------------------------------

// orEmpty turns a nil slice into an empty one so library.json always
// serializes real arrays (the manifest schema types them as arrays).
func orEmpty(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func containsFold(list []string, v string) bool {
	for _, s := range list {
		if strings.EqualFold(s, v) {
			return true
		}
	}
	return false
}

func dirExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func nowRFC3339() string { return time.Now().UTC().Format("2006-01-02T15:04:05Z") }

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

func toSlash(p string) string { return filepath.ToSlash(p) }

func fileDate(path string) string {
	info, err := os.Stat(path)
	if err != nil {
		return time.Now().UTC().Format("2006-01-02")
	}
	return info.ModTime().UTC().Format("2006-01-02")
}

func shortHash(s string) string {
	if len(s) > 10 {
		return s[:10]
	}
	return s
}

// sourceRef pins the import to a commit when the source root is a git repo.
func sourceRef(srcDir string) string {
	cur := srcDir
	for {
		if _, err := os.Stat(filepath.Join(cur, ".git")); err == nil {
			cmd := exec.Command("git", "rev-parse", "--short=8", "HEAD")
			cmd.Dir = cur
			if out, err := cmd.Output(); err == nil {
				return "git:" + strings.TrimSpace(string(out))
			}
			return ""
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return ""
		}
		cur = parent
	}
}

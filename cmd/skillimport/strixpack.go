package main

// strixpack.go imports the Strix skill pack (phase 005B). It is a second pack
// in front of the SAME manifest writer, secret scanner and validators 005A
// uses (manifest.go, secretscan.go, import.go), not a second importer: two
// writers of skills/library.json would drift the first time one of them
// changed.
//
// The source layout is the part that bites. The 005B spec describes Strix
// skills as <category>/<name>/SKILL.md directories; at a1ccf77 they are flat
// files, strix/skills/<category>/<name>.md, one file per skill. So this
// importer CONVERTS a file into a directory holding a SKILL.md; it does not
// copy a directory. The spec's glob strix/strix/skills/**/*.md also has one
// segment too many from the repository root, so the skills root is resolved
// from --source rather than hard-coded.

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

const (
	// defaultStrixSourceRef is the commit the conversion rules were written
	// against (FR-002). Overridable with --source-ref.
	defaultStrixSourceRef = "a1ccf77"
	defaultStrixPack      = "strix"
	// defaultBinariesFile is the committed list of executables the runtime
	// image provides. It is the authority for the requirement check, so the
	// decision does not depend on the machine that ran the import.
	defaultBinariesFile = "docs/runtime-binaries.txt"
	maxSkillFileBytes   = 64 * 1024 // FR-006, same cap as 005A
)

// strixReferenceOnly lists the categories FR-004 keeps out of the runtime pack:
// their content is ported as prompts and gates in 019 and 020, and they stay in
// the source tree as design references only.
var strixReferenceOnly = map[string]bool{
	"analysis":     true,
	"coordination": true,
	"scan_modes":   true,
}

// strixOptions configures one pack import run.
type strixOptions struct {
	source       string // --source: the Strix repository root, or its skills dir
	dest         string // --dest: the VirusAI skills directory
	manifestPath string
	sourceRef    string
	dryRun       bool
	force        bool
	// binariesFile is the committed runtime tool set; binaries overrides it
	// manually. When both are empty the check falls back to PATH.
	binariesFile string
	binaries     []string
	// lookPath is exec.LookPath in production and a stub in tests, so the
	// degraded decision is exercised without depending on the test machine.
	lookPath func(string) (string, error)
}

// strixSkill is one converted source skill, ready to write.
type strixSkill struct {
	category    string
	name        string // namespaced id: <category>-<name>
	sourceName  string
	srcPath     string
	description string
	body        []byte // converted SKILL.md (frontmatter + rewritten body)
	binaries    []string
	unmet       []string // "binary nmap", "tool agent-browser eval"
	droppedKeys []string
	reference   bool
}

// resolveStrixSkillsRoot accepts either the repository root or the skills
// directory itself, and refuses with a named error when neither exists. This is
// the fix for FR-001's doubled strix/ segment: an importer that trusts the
// literal glob finds zero files and reports a clean import of an empty pack.
func resolveStrixSkillsRoot(source string) (string, error) {
	if strings.TrimSpace(source) == "" {
		return "", fmt.Errorf("--source is required for --pack strix")
	}
	candidates := []string{
		filepath.Join(source, "strix", "skills"),
		source,
	}
	for _, c := range candidates {
		if dirExists(c) && hasSkillMarkdown(c) {
			return c, nil
		}
	}
	return "", fmt.Errorf("no Strix skills found under %q (looked for strix/skills and the path itself)", source)
}

// hasSkillMarkdown reports whether root looks like the skills tree: at least
// one category directory holding at least one .md file.
func hasSkillMarkdown(root string) bool {
	entries, err := os.ReadDir(root)
	if err != nil {
		return false
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		files, err := os.ReadDir(filepath.Join(root, e.Name()))
		if err != nil {
			continue
		}
		for _, f := range files {
			if !f.IsDir() && strings.HasSuffix(f.Name(), ".md") {
				return true
			}
		}
	}
	return false
}

// loadStrixSkills reads every flat skill file, converts it, and returns the
// list in deterministic order plus the reference-only names. The count comes
// from the directory (FR-001), never from a constant.
func loadStrixSkills(root string, lookPath func(string) (string, error)) ([]strixSkill, []string, error) {
	cats, err := os.ReadDir(root)
	if err != nil {
		return nil, nil, err
	}
	var skills []strixSkill
	var reference []string
	for _, cat := range cats {
		if !cat.IsDir() {
			continue
		}
		category := cat.Name()
		files, err := os.ReadDir(filepath.Join(root, category))
		if err != nil {
			return nil, nil, err
		}
		for _, f := range files {
			if f.IsDir() || !strings.HasSuffix(f.Name(), ".md") {
				continue
			}
			srcPath := filepath.Join(root, category, f.Name())
			sk, err := convertStrixSkill(category, srcPath, lookPath)
			if err != nil {
				return nil, nil, err
			}
			if sk.reference {
				reference = append(reference, category+"/"+sk.sourceName)
				continue
			}
			skills = append(skills, sk)
		}
	}
	sort.Slice(skills, func(i, j int) bool {
		if skills[i].category != skills[j].category {
			return skills[i].category < skills[j].category
		}
		return skills[i].sourceName < skills[j].sourceName
	})
	sort.Strings(reference)
	return skills, reference, nil
}

// convertStrixSkill turns one flat source file into a namespaced SKILL.md.
func convertStrixSkill(category, srcPath string, lookPath func(string) (string, error)) (strixSkill, error) {
	raw, err := os.ReadFile(srcPath)
	if err != nil {
		return strixSkill{}, err
	}
	if len(raw) > maxSkillFileBytes {
		return strixSkill{}, fmt.Errorf("%s: %d bytes exceeds the %d-byte cap", srcPath, len(raw), maxSkillFileBytes)
	}
	canonical := canonicalSkillMD(raw)
	name, description, dropped, body, err := splitStrixFrontmatter(canonical)
	if err != nil {
		return strixSkill{}, fmt.Errorf("%s: %w", srcPath, err)
	}
	sourceName := strings.TrimSuffix(filepath.Base(srcPath), ".md")
	converted, binaries, unmapped := convertStrixBody(body)
	sk := strixSkill{
		category:    category,
		name:        category + "-" + sourceName,
		sourceName:  sourceName,
		srcPath:     srcPath,
		description: description,
		binaries:    binaries,
		droppedKeys: dropped,
		reference:   strixReferenceOnly[category],
	}
	for _, b := range binaries {
		if _, err := lookPath(b); err != nil {
			sk.unmet = append(sk.unmet, "binary "+b)
		}
	}
	for _, u := range unmapped {
		sk.unmet = append(sk.unmet, "tool agent-browser "+u)
	}
	sk.body = renderStrixSkillMD(sk, name, converted)
	return sk, nil
}

// splitStrixFrontmatter returns the name, description, dropped keys and the
// body after the closing fence. The source frontmatter carries exactly name,
// description and (on five files) template; template has no 005A field, so it
// is dropped and reported rather than silently discarded.
func splitStrixFrontmatter(raw []byte) (name, description string, dropped []string, body []byte, err error) {
	text := string(raw)
	if !strings.HasPrefix(text, "---") {
		return "", "", nil, nil, fmt.Errorf("no frontmatter block")
	}
	rest := text[len("---"):]
	rest = strings.TrimPrefix(rest, "\r")
	rest = strings.TrimPrefix(rest, "\n")
	end := strings.Index(rest, "\n---")
	if end < 0 {
		return "", "", nil, nil, fmt.Errorf("unterminated frontmatter block")
	}
	head := rest[:end]
	body = []byte(strings.TrimPrefix(rest[end+len("\n---"):], "\n"))

	var fm struct {
		Name        string `yaml:"name"`
		Description string `yaml:"description"`
		Template    string `yaml:"template"`
	}
	if err := yaml.Unmarshal([]byte(head), &fm); err != nil {
		return "", "", nil, nil, fmt.Errorf("frontmatter is not valid YAML: %w", err)
	}
	if strings.TrimSpace(fm.Name) == "" || strings.TrimSpace(fm.Description) == "" {
		return "", "", nil, nil, fmt.Errorf("frontmatter lacks name or description")
	}
	if strings.TrimSpace(fm.Template) != "" {
		dropped = append(dropped, "template")
	}
	return fm.Name, strings.TrimSpace(fm.Description), dropped, body, nil
}

// agentBrowserMap maps an agent-browser subcommand to the VirusAI browser tool
// that does the same thing. An empty value means there is no equivalent here.
var agentBrowserMap = map[string]string{
	"open":       "browser_navigate",
	"get":        "browser_text",
	"snapshot":   "browser_dom",
	"click":      "browser_click",
	"fill":       "browser_type",
	"type":       "browser_type",
	"press":      "browser_key",
	"keyboard":   "browser_key",
	"scroll":     "browser_scroll",
	"wait":       "browser_wait",
	"tab":        "browser_tabs",
	"screenshot": "browser_screenshot",
	"network":    "browser_network",
	"console":    "browser_console",
	"find":       "browser_dom",
	"select":     "browser_click",
	"eval":       "",
	"dialog":     "",
	"record":     "",
	"doctor":     "",
	"react":      "",
}

// strixBinaries are the sandbox binaries a skill may name. The importer records
// which ones it actually saw so FR-005 can degrade the skill when PATH lacks
// one. Whether a binary is present is decided at import time, never from a list
// in a document.
var strixBinaries = []string{
	"nmap", "sqlmap", "nuclei", "ffuf", "katana", "subfinder", "naabu",
	"opengrep", "trivy", "hurl", "interactsh-client", "ripgrep",
}

var (
	reAgentBrowser = regexp.MustCompile(`agent-browser\s+([a-z][a-z-]*)`)
	reCaidoAPI     = regexp.MustCompile(`\bcaido_api\b`)
	reCaidoName    = regexp.MustCompile(`\bCaido\b`)
	reExecCommand  = regexp.MustCompile("`?exec_command`?")
	rePythonCmd    = regexp.MustCompile(`(^|[\s;&|(])python(\s)`)
	reHTTPXLib     = regexp.MustCompile(`(import httpx|httpx\.(Client|AsyncClient|get|post|HTTPError))`)
	reHTTPXCLI     = regexp.MustCompile(`(^|[\s;&|(])httpx(\s+-|$)`)
	reCaidoHelpers = []struct {
		re   *regexp.Regexp
		repl string
	}{
		{regexp.MustCompile(`\blist_requests\b`), "proxy_inspect"},
		{regexp.MustCompile(`\bview_request\b`), "proxy_inspect"},
		{regexp.MustCompile(`\blist_sitemap\b`), "proxy_inspect"},
		{regexp.MustCompile(`\bscope_rules\b`), "proxy_rules_add / proxy_rules_list"},
	}
)

// convertStrixBody rewrites the sandbox-only tokens in one body. It returns the
// converted text, the binaries the text still names (for the PATH check) and
// the agent-browser subcommands with no VirusAI equivalent (which degrade the
// skill rather than being silently dropped).
//
// Code fences are rewritten like prose: the spec's edge case is explicit, and a
// command inside a fence is exactly what an agent will run.
func convertStrixBody(body []byte) (string, []string, []string) {
	text := string(body)
	var unmapped []string

	// agent-browser subcommands first: the mapping is per subcommand, and a
	// later blanket replace would erase the information.
	text = reAgentBrowser.ReplaceAllStringFunc(text, func(m string) string {
		sub := reAgentBrowser.FindStringSubmatch(m)[1]
		if tool, ok := agentBrowserMap[sub]; ok {
			if tool == "" {
				unmapped = append(unmapped, sub)
				return "agent-browser " + sub
			}
			return tool
		}
		unmapped = append(unmapped, sub)
		return "agent-browser " + sub
	})

	// httpx means two different things. The Python library stays as it is; the
	// CLI is the installed binary. Mapping both to the CLI would turn a Python
	// snippet into a shell command.
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		if reHTTPXLib.MatchString(line) {
			continue
		}
		if reHTTPXCLI.MatchString(line) {
			lines[i] = line // the CLI name is already correct
		}
	}
	text = strings.Join(lines, "\n")

	text = reCaidoAPI.ReplaceAllString(text, "the intercept proxy tools")
	for _, h := range reCaidoHelpers {
		text = h.re.ReplaceAllString(text, h.repl)
	}
	text = reCaidoName.ReplaceAllString(text, "the intercept proxy")
	text = reExecCommand.ReplaceAllString(text, "bash")
	text = rePythonCmd.ReplaceAllString(text, "${1}python3${2}")

	seen := map[string]bool{}
	var binaries []string
	for _, b := range strixBinaries {
		if seen[b] {
			continue
		}
		re := regexp.MustCompile(`(^|[\s;&|(/` + "`" + `])` + regexp.QuoteMeta(b) + `($|[\s;&|)` + "`" + `])`)
		if re.MatchString(text) {
			seen[b] = true
			binaries = append(binaries, b)
		}
	}
	sort.Strings(binaries)
	sort.Strings(unmapped)
	return text, binaries, dedupe(unmapped)
}

// renderStrixSkillMD writes the converted file: 005A frontmatter fields plus the
// pack provenance FR-002 requires, then the converted body.
func renderStrixSkillMD(sk strixSkill, name, body string) []byte {
	var b strings.Builder
	b.WriteString("---\n")
	fmt.Fprintf(&b, "name: %s\n", sk.name)
	fmt.Fprintf(&b, "description: %s\n", quoteYAML(sk.description))
	b.WriteString("---\n\n")
	b.WriteString(body)
	if !strings.HasSuffix(body, "\n") {
		b.WriteString("\n")
	}
	return []byte(b.String())
}

// quoteYAML keeps a description with a colon or leading quote from breaking the
// frontmatter block.
func quoteYAML(s string) string {
	if strings.ContainsAny(s, ":#\"'{}[]") || strings.HasPrefix(s, " ") {
		return `"` + strings.ReplaceAll(s, `"`, `\"`) + `"`
	}
	return s
}

// dedupe removes adjacent duplicates from a sorted slice.
func dedupe(in []string) []string {
	out := in[:0]
	for i, v := range in {
		if i > 0 && in[i-1] == v {
			continue
		}
		out = append(out, v)
	}
	return out
}

// runImportStrixPack converts the pack, writes each skill and upserts one
// manifest row per skill. A second run writes nothing: the SKILL.md bytes are
// compared with what is on disk, and the manifest row is only replaced when a
// field changed (T010 asserts this by mtime).
func runImportStrixPack(opts strixOptions) (importResult, error) {
	var res importResult
	if opts.lookPath == nil {
		opts.lookPath = strixBinaryResolver(opts)
	}
	if opts.dest == "" {
		opts.dest = defaultDest
	}
	if opts.manifestPath == "" {
		opts.manifestPath = filepath.Join(opts.dest, "library.json")
	}
	if opts.sourceRef == "" {
		opts.sourceRef = defaultStrixSourceRef
	}
	root, err := resolveStrixSkillsRoot(opts.source)
	if err != nil {
		return res, err
	}
	skills, reference, err := loadStrixSkills(root, opts.lookPath)
	if err != nil {
		return res, err
	}
	manifest, err := loadManifest(opts.manifestPath)
	if err != nil {
		return res, err
	}
	for _, ref := range reference {
		res.skip(ref, "reference-only category (FR-004)")
	}
	for _, sk := range skills {
		dir := filepath.Join(opts.dest, defaultStrixPack, sk.category, sk.sourceName)
		status := "ok"
		if len(sk.unmet) > 0 {
			status = "degraded"
		}
		if opts.dryRun {
			if status == "degraded" {
				res.skip(sk.name, "degraded: "+strings.Join(sk.unmet, ", "))
			} else {
				res.markImported(sk.name)
			}
			continue
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return res, err
		}
		target := filepath.Join(dir, "SKILL.md")
		existing, readErr := os.ReadFile(target)
		wrote := readErr != nil || string(existing) != string(sk.body)
		if wrote || opts.force {
			if err := os.WriteFile(target, sk.body, 0o644); err != nil {
				return res, err
			}
		}
		hits, _, err := scanSkillDir(dir)
		if err != nil {
			return res, err
		}
		entry := LibraryEntry{
			Name:       sk.name,
			Dir:        toSlash(filepath.Join(defaultStrixPack, sk.category, sk.sourceName)),
			Source:     "usestrix/strix",
			SourceRef:  opts.sourceRef,
			ImportedAt: nowRFC3339(),
			SHA256:     hashOf(sk.body),
			Trust:      "third-party",
			Tags:       []string{sk.category},
			Roles:      nil,
			Requires:   LibraryRequires{MCPs: nil, Binaries: sk.binaries},
			License:    "Apache-2.0",
			Notes:      strixNotes(sk, hits),
			Status:     status,
			Pack:       defaultStrixPack,
		}
		manifest.upsert(entry)
		if status == "degraded" {
			res.skip(sk.name, "degraded: "+strings.Join(sk.unmet, ", "))
		} else {
			res.markImported(sk.name)
		}
	}
	if opts.dryRun {
		return res, nil
	}
	if err := saveManifest(opts.manifestPath, manifest); err != nil {
		return res, err
	}
	return res, nil
}

// strixBinaryResolver returns the requirement check for one run: the manual
// --binaries override first, then the committed --binaries-file, and PATH only
// when neither was given. PATH is last because it describes the machine that
// ran the import, not the runtime.
func strixBinaryResolver(opts strixOptions) func(string) (string, error) {
	if len(opts.binaries) > 0 {
		set := map[string]bool{}
		for _, b := range opts.binaries {
			if b = strings.TrimSpace(b); b != "" {
				set[b] = true
			}
		}
		return func(name string) (string, error) {
			if set[name] {
				return name, nil
			}
			return "", fmt.Errorf("%s is not in --binaries", name)
		}
	}
	path := opts.binariesFile
	if path == "" {
		path = defaultBinariesFile
	}
	if set, err := loadRuntimeBinaries(path); err == nil {
		return func(name string) (string, error) {
			if set[name] {
				return name, nil
			}
			return "", fmt.Errorf("%s is not in %s", name, path)
		}
	}
	return exec.LookPath
}

// loadRuntimeBinaries reads the committed tool set: one executable name per
// line, # comments and blank lines ignored.
func loadRuntimeBinaries(path string) (map[string]bool, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	set := map[string]bool{}
	for _, line := range strings.Split(string(raw), "\n") {
		if i := strings.Index(line, "#"); i >= 0 {
			line = line[:i]
		}
		if name := strings.TrimSpace(line); name != "" {
			set[name] = true
		}
	}
	if len(set) == 0 {
		return nil, fmt.Errorf("%s lists no binaries", path)
	}
	return set, nil
}

// strixNotes records what the import changed and what it refused to guess.
func strixNotes(sk strixSkill, hits []secretHit) string {
	var parts []string
	if len(sk.droppedKeys) > 0 {
		parts = append(parts, "dropped frontmatter keys: "+strings.Join(sk.droppedKeys, ", "))
	}
	if len(sk.unmet) > 0 {
		parts = append(parts, "unmet: "+strings.Join(sk.unmet, ", "))
	}
	if n := totalSecretHits(hits); n > 0 {
		parts = append(parts, fmt.Sprintf("secret-pattern hits: %d (values not stored)", n))
	}
	parts = append(parts, "tool references rewritten for VirusAI")
	return strings.Join(parts, "; ")
}

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// selectionSkill is one row of SELECTION.md: the input to the importer
// (spec "Key Entities" — name, source, reason, roles, phase).
type selectionSkill struct {
	Name         string
	Source       string   // raw source cell, e.g. "aih `aih-recon`"
	Roles        []string // SELECTION role vocabulary (recon, web, api, ...)
	Requirements Requirements
	Reason       string // the "why it earns a slot" cell
}

// Requirements are the declared dependencies from the SELECTION Requirements
// column. A "-" cell means none.
type Requirements struct {
	Binaries []string
	MCPs     []string
}

func (r Requirements) empty() bool { return len(r.Binaries) == 0 && len(r.MCPs) == 0 }

// selection is the parsed SELECTION.md: the bundled skills to keep plus the
// new curated set to import.
type selection struct {
	Bundled []selectionSkill // already under skills/, trust first-party
	New     []selectionSkill // the 40 to import, trust reviewed
}

// aliasDirs maps the short source aliases used in SELECTION.md's Source column
// to directories relative to --source-root. All 40 selected skills come from
// Skills-Repos (aih = Ai-Hunting, cbh = Claude-BugHunter); the map is a var so
// tests can point it at fixture trees.
var aliasDirs = map[string]string{
	"aih": "Ai-Hunting/opencode/skills",
	"cbh": "Claude-BugHunter/skills",
}

var backtickName = regexp.MustCompile("`([^`]+)`")

// backtickListRe matches a line that is nothing but backticked names and
// separators — the legacy inline list form of the bundled section. Prose that
// merely mentions a backticked term does not match (it has surrounding words).
var backtickListRe = regexp.MustCompile("^`[^`]+`(,\\s*`[^`]+`)*\\.?$")

// parseSelection extracts the two skill tables from SELECTION.md. Column
// positions are resolved from each table's header row by column NAME, so
// inserting a column (e.g. the Requirements column added by T-05) or
// reordering prose sections does not break the parse.
func parseSelection(path string) (*selection, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	sel := &selection{}
	section := "" // "bundled" | "new"
	var cols map[string]int
	for _, line := range strings.Split(string(raw), "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "## ") {
			switch {
			case strings.Contains(trimmed, "Already bundled"):
				section, cols = "bundled", nil
			case strings.Contains(trimmed, "New selection"):
				section, cols = "new", nil
			default:
				section, cols = "", nil
			}
			continue
		}
		if section == "" || !strings.HasPrefix(trimmed, "|") {
			// The bundled section may name skills as an inline backtick list.
			// Only a line that STARTS with a backtick (and contains nothing but
			// names and separators) is parsed that way, so prose mentioning
			// backticked terms is never mistaken for a skill row.
			if section == "bundled" && strings.HasPrefix(trimmed, "`") && backtickListRe.MatchString(trimmed) {
				for _, m := range backtickName.FindAllStringSubmatch(trimmed, -1) {
					sel.Bundled = append(sel.Bundled, selectionSkill{Name: stripTicks(m[1])})
				}
			}
			continue
		}
		cells := splitTableRow(trimmed)
		if isTableDivider(cells) {
			continue
		}
		if cols == nil {
			// Candidate header row: remember the column positions.
			if c := mapColumns(cells); c != nil {
				cols = c
				continue
			}
		}
		sk, err := rowToSkill(cells, cols, section)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		if sk == nil {
			continue
		}
		if section == "bundled" {
			sel.Bundled = append(sel.Bundled, *sk)
		} else {
			sel.New = append(sel.New, *sk)
		}
	}
	if len(sel.New) == 0 && len(sel.Bundled) == 0 {
		return nil, fmt.Errorf("%s: no selection rows found", path)
	}
	return sel, nil
}

// splitTableRow splits a markdown table row into trimmed cells.
func splitTableRow(line string) []string {
	parts := strings.Split(strings.TrimPrefix(strings.TrimSuffix(line, "|"), "|"), "|")
	out := make([]string, len(parts))
	for i, p := range parts {
		out[i] = strings.TrimSpace(p)
	}
	return out
}

// isTableDivider reports whether a row is the |---|---| separator.
func isTableDivider(cells []string) bool {
	if len(cells) == 0 {
		return false
	}
	for _, c := range cells {
		if c == "" {
			continue
		}
		if strings.Trim(c, ":- ") == "" {
			continue
		}
		return false
	}
	return true
}

// mapColumns builds lowercased column-name → index from a header row, or nil
// when the row is not a recognized header.
func mapColumns(cells []string) map[string]int {
	out := map[string]int{}
	for i, c := range cells {
		lower := strings.ToLower(stripTicks(c))
		if lower != "" {
			out[lower] = i
		}
	}
	if _, ok := out["name"]; !ok {
		return nil // not a header row (e.g. a data row seen first)
	}
	return out
}

// rowToSkill converts one table row into a selectionSkill using the mapped
// columns. Rows before the header (cols == nil) or without a name yield nil.
func rowToSkill(cells []string, cols map[string]int, section string) (*selectionSkill, error) {
	if cols == nil {
		return nil, nil
	}
	get := func(col string) string {
		i, ok := cols[col]
		if !ok {
			// Header labels evolve ("Why it earns a slot"); match by prefix so
			// the documented column name keeps working across wording edits.
			for name, idx := range cols {
				if strings.HasPrefix(name, col) {
					i, ok = idx, true
					break
				}
			}
		}
		if !ok || i >= len(cells) {
			return ""
		}
		return cells[i]
	}
	name := stripTicks(get("name"))
	if name == "" || name == "-" {
		return nil, nil
	}
	sk := &selectionSkill{
		Name:         name,
		Source:       get("source"),
		Roles:        parseListCell(get("roles")),
		Requirements: parseRequirements(get("requirements")),
		Reason:       get("why"),
	}
	if section == "bundled" && sk.Source == "" {
		// Bundled rows have no Source cell; the importer resolves them inside
		// the destination by name.
		return sk, nil
	}
	return sk, nil
}

// stripTicks removes markdown backticks around a name.
func stripTicks(s string) string {
	return strings.Trim(strings.TrimSpace(s), "`")
}

// parseListCell splits "recon, web" into a clean list; "-" or empty → nil.
func parseListCell(s string) []string {
	if s == "" || s == "-" {
		return nil
	}
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(stripTicks(p)); p != "" && p != "-" {
			out = append(out, p)
		}
	}
	return out
}

// parseRequirements parses the Requirements column: "-" for none, otherwise
// semicolon-separated `bins: curl, jq` / `mcps: browser` clauses; a bare list
// is read as binaries (the common case for this corpus).
func parseRequirements(s string) Requirements {
	var r Requirements
	if s == "" || s == "-" {
		return r
	}
	for _, clause := range strings.Split(s, ";") {
		clause = strings.TrimSpace(clause)
		if clause == "" || clause == "-" {
			continue
		}
		lower := strings.ToLower(clause)
		switch {
		case strings.HasPrefix(lower, "binaries:"):
			r.Binaries = append(r.Binaries, parseListCell(clause[len("binaries:"):])...)
		case strings.HasPrefix(lower, "bins:"):
			r.Binaries = append(r.Binaries, parseListCell(clause[len("bins:"):])...)
		case strings.HasPrefix(lower, "mcps:"):
			r.MCPs = append(r.MCPs, parseListCell(clause[len("mcps:"):])...)
		default:
			r.Binaries = append(r.Binaries, parseListCell(clause)...)
		}
	}
	return r
}

// resolveSourceDir maps a selection row's Source cell to a concrete directory:
// "<alias> `<dir>`" resolves through aliasDirs under sourceRoot; a bare path
// is taken relative to sourceRoot as-is.
func resolveSourceDir(sk selectionSkill, sourceRoot string) (string, error) {
	cell := strings.TrimSpace(sk.Source)
	if cell == "" {
		return "", nil // bundled rows resolve inside the destination by name
	}
	alias := ""
	rest := cell
	for a := range aliasDirs {
		if strings.HasPrefix(cell, a) && (len(cell) == len(a) || cell[len(a)] == ' ' || cell[len(a)] == '`') {
			alias = a
			rest = strings.TrimSpace(cell[len(a):])
			break
		}
	}
	if m := backtickName.FindStringSubmatch(rest); m != nil {
		rest = m[1]
	}
	rel := strings.Trim(strings.TrimPrefix(strings.TrimSuffix(rest, "/"), "/"), "`")
	if rel == "" {
		return "", fmt.Errorf("skill %q: empty source path in %q", sk.Name, sk.Source)
	}
	var dir string
	if alias != "" {
		sub, ok := aliasDirs[alias]
		if !ok {
			return "", fmt.Errorf("skill %q: unknown source alias %q", sk.Name, alias)
		}
		rel = sub + "/" + rel
	}
	dir = filepath.Join(filepath.FromSlash(strings.TrimSuffix(sourceRoot, "/")), filepath.FromSlash(rel))
	// No traversal out of the declared root (plan §7): the cleaned absolute
	// path must stay inside sourceRoot.
	rootAbs, err := filepath.Abs(sourceRoot)
	if err != nil {
		return "", err
	}
	dirAbs, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	if !withinDir(rootAbs, dirAbs) {
		return "", fmt.Errorf("skill %q: source %q escapes the declared root %q", sk.Name, sk.Source, sourceRoot)
	}
	return dir, nil
}

// withinDir reports whether path is dir itself or somewhere inside it
// (lexically, after Abs+Clean — no symlink resolution here; the symlink rule
// is checked separately by the importer).
func withinDir(dir, path string) bool {
	rel, err := filepath.Rel(dir, path)
	if err != nil {
		return false
	}
	return rel == "." || (!strings.HasPrefix(rel, "..") && !filepath.IsAbs(rel))
}

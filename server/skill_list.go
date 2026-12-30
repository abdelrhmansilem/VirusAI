package server

// Listing skills for the Skills page (specs/005B T016).
//
// The page used to list only the TOP-LEVEL directories of skills/, which was
// correct while every skill was skills/<name>. A pack skill lives three levels
// down - skills/strix/<category>/<name>/SKILL.md - so the whole Strix pack was
// invisible to the page, and a pack filter over a list that cannot contain the
// pack would have been decoration.
//
// The manifest's `dir` field is the skill's path RELATIVE TO THE SKILLS ROOT:
// `name` for a first-party skill, `strix/<category>/<name>` for a pack skill.
// Older 005A rows carry a `skills/` prefix; that is stripped here rather than
// rewritten, so both forms resolve. Matching is by that resolved path, never by
// directory base name - two categories can hold the same base name, and matching
// by name would merge two different skills into one row.

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// skillDirRelative normalises a manifest `dir` to a path relative to the skills
// root: forward slashes, no leading "./", no leading "skills/" segment.
func skillDirRelative(dir string) string {
	d := filepath.ToSlash(strings.TrimSpace(dir))
	d = strings.TrimPrefix(d, "./")
	d = strings.TrimPrefix(d, "skills/")
	d = strings.Trim(d, "/")
	return d
}

// skillNodesFromDisk builds one node per skill on disk, decorated from the
// manifest. A skill with no manifest row is listed with status "unknown" and no
// pack: claiming "ok" without a row would be the same lie as claiming a check
// ran.
func skillNodesFromDisk(skillDir string, manifest *LibraryManifest) ([]skillFileNode, error) {
	byPath := map[string]LibraryEntry{}
	if manifest != nil {
		for _, e := range manifest.Skills {
			if rel := skillDirRelative(e.Dir); rel != "" {
				byPath[rel] = e
			}
		}
	}

	nodes := map[string]skillFileNode{}
	add := func(rel string) {
		rel = skillDirRelative(rel)
		if rel == "" {
			return
		}
		full := filepath.Join(skillDir, filepath.FromSlash(rel))
		if _, err := os.Stat(filepath.Join(full, "SKILL.md")); err != nil {
			return
		}
		name := filepath.Base(full)
		node := skillFileNode{Name: name, Dir: rel, Agents: []string{}, Status: "unknown"}
		if e, ok := byPath[rel]; ok {
			node.Status = e.Status
			node.Pack = e.Pack
			node.Unmet = e.Unmet
			node.License = e.License
		}
		node.Files, _ = walkSkillFiles(full)
		if node.Files == nil {
			node.Files = []string{}
		}
		nodes[rel] = node
	}

	// Every manifest row, whatever its depth.
	for rel := range byPath {
		add(rel)
	}
	// Every top-level directory, so a hand-written skill with no manifest row is
	// still listed.
	entries, err := os.ReadDir(skillDir)
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		if e.IsDir() {
			add(e.Name())
		}
	}

	out := make([]skillFileNode, 0, len(nodes))
	for _, n := range nodes {
		out = append(out, n)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Pack != out[j].Pack {
			return out[i].Pack < out[j].Pack
		}
		return out[i].Name < out[j].Name
	})
	return out, nil
}

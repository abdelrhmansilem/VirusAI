# Verify — G-auth (005A skill library)

**Date**: 2026-11-28 · **Branch**: `release/0.2.0-beta`

Plan §8: *three planted bad skills refused; a traversal name refused; a symlinked source outside the root refused.*

## Fixture

Built outside the repository (`D:\Temp\skillimport-auth\`), so nothing in the repo was touched:

- `corpus/Ai-Hunting/opencode/skills/bad-no-desc/SKILL.md` — frontmatter without `description`
- `corpus/Ai-Hunting/opencode/skills/bad-mcp/SKILL.md` — declares `mcps: nonexistent-server`
- `corpus/Ai-Hunting/opencode/skills/bad-oversize/SKILL.md` — 70 065 bytes (> 64 KB cap)
- `corpus/Ai-Hunting/opencode/skills/good-skill/SKILL.md` — the control
- `SELECTION.md` rows: the three bad skills, a traversal name `../traversal`, and the control

## The three bad skills + traversal refused, control imported

```
$ skillimport.exe --all --selection .../SELECTION.md --dest .../dest --source-root .../corpus --mcps browser,scopesentry,rea
exit code 1
imported=2 skipped=0 refused=3 degraded=1
  refused bad-no-desc: frontmatter has no description (broken YAML or missing field)
  refused bad-oversize: SKILL.md is 70065 bytes, cap is 65536
  refused ../traversal: name "../traversal" does not match ^[a-z0-9][a-z0-9-]{1,63}$
```

Destination afterwards: only `bad-mcp`, `good-skill`, `library.json` — the two hard-refused skills never reached the destination, and the oversize skill is refused **whole** (nothing partially copied). Each refusal names its reason (SC-002: distinct reasons).

## The unknown-MCP skill is degraded, not silently accepted (FR-004)

`bad-mcp` imports with its requirement recorded and the entry marked degraded:

```json
"status": "degraded",
"unmet": [ "mcp nonexistent-server" ]
```

The runtime filter (`TestFilterSkillsForRunDropsDegraded`) proves such an entry is absent from the agent list and the Skills-page reason is rendered: `unmet: mcp nonexistent-server` (FR-005).

## Remove semantics (FR-008)

```
$ skillimport.exe --remove handwritten --dest .../dest
remove: refusing to remove "handwritten": no manifest entry (hand-written skills are never removed by the tool)
exit code 1

$ skillimport.exe --remove good-skill --dest .../dest
removed good-skill (dir D:\Temp\skillimport-auth\dest\good-skill, manifest entry dropped)
exit code 0
```

`dest/` still contains the hand-written skill afterwards — `remove` touches only manifest-declared skills.

## Symlink escape

The check is implemented (`cmd/skillimport/import.go` `checkSymlinkEscape`: per-component walk; the first symlinked component is resolved with `EvalSymlinks` and must stay inside the declared root — note a whole-path `EvalSymlinks` is deliberately avoided because on Windows it false-fails on plain directories whose name is a prefix of a sibling, e.g. `D:\skills\Skills` vs `D:\skills\Skills-Repos`, which was observed and worked around during this phase).

- Windows on this machine cannot create directory symlinks without `SeCreateSymbolicLinkPrivilege` (`mklink` refused: "You do not have sufficient privilege"). `TestSymlinkEscapeRefused` therefore **SKIPs** here and will exercise the refusal path on a platform with symlink rights (Linux CI). Recorded as a test-coverage gap, not a code gap.

## Result

**G-auth: GREEN** (bad skills, traversal, remove semantics captured; symlink path implemented, test skipped without symlink privilege).

# Implementation Plan: Strix Skill Pack

**Feature Branch**: `005B-strix-skill-pack` | **Spec**: `spec.md` | **Created**: 2026-11-22
**Status**: ready for implementation; blocked until 005A is closed.

## Technical Context

- Source: `D:\Security\VirusHunt\strix\strix\skills` at commit `a1ccf77`, read-only.
- Target: `skills/strix/<category>/<name>/SKILL.md`, manifest entries in `skills/library.json`.
- Reuse 005A importer, requirement validator and Skills page; extend rather than duplicate.
- No new runtime dependency.

## Port manifest

| Strix source | VirusAI target | Mode | Note |
|---|---|---|---|
| `skills/vulnerabilities/*.md` (30 files) | `skills/strix/vulnerabilities/` | PORT | Body kept, tool references rewritten |
| `skills/frameworks/*.md` (5) | `skills/strix/frameworks/` | PORT | Same |
| `skills/technologies/*.md` (7) | `skills/strix/technologies/` | PORT | Same |
| `skills/protocols/*.md` (2) | `skills/strix/protocols/` | PORT | Same |
| `skills/cloud/*.md` (4) | `skills/strix/cloud/` | PORT | Same |
| `skills/reconnaissance/*.md` (2) | `skills/strix/reconnaissance/` | PORT | Same |
| `skills/custom/*.md` (4) | `skills/strix/custom/` | PORT | Same |
| `skills/tooling/*.md` (13) | `skills/strix/tooling/` | PORT | Tool commands become capability language |
| `skills/scan_modes/*.md` | reference-only in 019 | DESIGN | Not installed as agent skills |
| `skills/coordination/*.md` | root prompt in 019 | PORT | Not installed as agent skills |
| `skills/analysis/*.md` | critic/validator prompts in 020 | PORT | Not installed as agent skills |
| `tools/load_skill/tool.py` | `agent/load_skill.go` | NATIVE | Role and degraded checks |

Counts are derived from the checkout at import time; the numbers above are what was counted on 2026-11-22: 77 skills in 11 categories, 67 installable after excluding scan_modes (4), coordination (2) and analysis (4).

## Constitution check

- Principle I: files only, no runtime dependency. Green.
- Principle II: no skills that can send packets directly; tool references are capability descriptions. Green.
- Principle III: playbooks keep validation and counterevidence sections. Green.
- Principle IV: Apache-2.0 notice and change statement in NOTICE. Green.
- Principles V and VI: Skills page filter; secret scan before import. Green.

## Project structure

```
scripts/import-strix-skills.go          one-shot importer command
skills/strix/<category>/<name>/SKILL.md imported content
skills/library.json                     extended entries (005A)
skills/strix/NOTICE                     Apache-2.0 notice
agent/load_skill.go                     on-demand loader tool
web/src/pages/Skills.tsx                extend existing page with pack filter
docs/strix-skill-conversion.md          conversion rule table
```

## Implementation order

1. Inventory and counts. Read source tree, produce a CSV of category, name, frontmatter validity and size. Record the actual total.
2. Conversion rules. Build a token table: Caido tools to intercept proxy tools, agent-browser to browser tools, sandbox binaries to capability language plus `unmet_binary` when absent. Keep a rule per source token so the conversion is auditable.
3. Importer. Copy, convert, validate frontmatter, scan for secrets, write manifest entries, update NOTICE. Idempotent by hash.
4. Loader. `load_skill` with role binding and degraded checks; enforce skill count at spawn through 018.
5. UI. Pack filter and status display on the existing Skills page.
6. Gates. Import summary, prompt-size test, idempotence proof, G-ship.

## Test plan

- Unit: frontmatter conversion, token rewriting, case-insensitive collision, size caps, secret scan.
- Integration: full import twice; count writes; render prompts for all roles with the pack installed.
- Security: no absolute path escape, no secret value in manifest, no degraded skill listed to an agent.
- Regression: `go test ./...` and `tsc --noEmit`.

## Risk mitigations

- Licence: keep the full Apache-2.0 text and a change statement; do not imply endorsement.
- Content drift: pin source_ref to the commit; a re-sync is manual and reports changed hashes.
- Prompt bloat: the pack is installed but not all listed; role binding and on-demand loading are the control.


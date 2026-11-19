# Feature Specification: Skill Library - curated, sourced, role-bound

**Feature Branch**: `005A-skill-library`

**Created**: 2026-11-19

**Status**: Approved 2026-11-19 as a planning baseline - implementation not started, no code written

**Input**: bring the useful skills from `D:\skills` into VirusAI, with a proper system, not a folder copy.

## Why this phase exists

Phase 005 is complete: providers, MCP servers, the skill loader, per-agent skill visibility and the platform CRUD tools all exist, and ten skills ship under `skills/`. The request is now about content and control.

Measured on this machine:

| Source | SKILL.md count |
|---|---|
| `D:\skills\Skills-Repos` | 1429 |
| `D:\skills\SecuritySkills` | 50 |
| `D:\skills\BugBountySkills` | 10 |
| `VirusAI\skills` (bundled) | 10 |

Dropping 1429 directories into `skills/` would make the `Skill` tool unusable: the description list alone would dominate the prompt, duplicates would shadow each other, and skills that reference an unregistered MCP server or a missing CLI would fail mid-test.

This phase builds a library, not a dump: a manifest with provenance and trust, an importer that validates before it copies, and a binding from skill to role.

## Scope

**In scope**

- A curated selection of 40 new skills, plus the 10 already bundled, documented in `SELECTION.md`.

- `skills/library.json`: source, source commit or date, trust level, tags, roles, required MCP servers, required binaries, license.

- An importer that copies a selected skill, validates its frontmatter, checks its declared requirements, dedupes by name and refuses on any failure.

- Per-role skill preference, consumed by phase 016 role manifests.

- A Skills page that shows source, trust, size, roles and requirement status.

- Uninstall and re-sync of one skill without touching the others.

**Out of scope**

- Writing new skills from scratch.

- Converting skill formats; the existing format is already accepted by `skill.LoadDir`.

- Auto-updating from upstream on a schedule (a manual re-sync command is enough).

- Importing all 1429. The number is a corpus, not a target.

## User Scenarios and Testing

### User Story 1 - Import the curated set once (Priority: P1)

**Independent Test**: run the importer against `SELECTION.md`; count 50 directories under `skills/`; every `SKILL.md` parses; the `Skill` tool lists 50 descriptions.

**Acceptance Scenarios**

1. **Given** a clean checkout, **When** the importer runs, **Then** it writes 50 skill directories and one manifest entry each, and prints a summary with skipped and failed counts.

2. **Given** a skill that already exists with the same name, **When** it is imported again, **Then** it is skipped unless `--force`, and the manifest records the previous source.

3. **Given** a skill whose frontmatter lacks `description`, **When** it is imported, **Then** it is refused and the summary names the file.

### User Story 2 - A broken skill cannot reach a run (Priority: P1)

**Independent Test**: plant three bad skills (missing description, unknown MCP, missing binary); all three are refused and none appears in the `Skill` tool.

**Acceptance Scenarios**

1. **Given** a skill declaring `mcps: [foo]` and no such MCP registered, **When** the server starts, **Then** the skill is hidden and the Skills page shows it as `unmet: mcp foo`.

2. **Given** a skill declaring a binary that is absent, **When** it is imported, **Then** the manifest records `unmet_binary` and the skill is marked degraded, not silently accepted.

3. **Given** a skill whose `SKILL.md` exceeds the size cap, **When** it is imported, **Then** it is refused with the measured size.

### User Story 3 - Provenance is visible and honest (Priority: P2)

**Independent Test**: open the Skills page; every entry shows its source path, date or commit, trust level and size; no entry says "unknown".

**Acceptance Scenarios**

1. **Given** a skill from a local repo, **When** the page renders, **Then** it shows the repo name and commit.

2. **Given** a skill edited after import, **When** the page renders, **Then** it shows `locally modified` with the hash difference.

### Edge Cases

- Two sources with the same skill name but different content: refused, operator picks.

- A skill directory with a nested `scripts/` larger than the cap: refused as a whole, nothing partially copied.

- A skill edited by hand after import: kept, marked modified, not overwritten by a re-sync unless forced.

- Case-insensitive filesystem: names compared case-insensitively to avoid a silent overwrite on Windows.

## Requirements

### Functional Requirements

- **FR-001**: `skills/library.json` MUST hold, per skill: `name`, `source`, `source_ref`, `imported_at`, `sha256`, `trust` (`first-party`, `reviewed`, `unreviewed`), `tags`, `roles`, `requires.mcps`, `requires.binaries`, `license`, `notes`.

- **FR-002**: The importer MUST accept a name list or `--all` from `SELECTION.md`, and MUST be idempotent: a second run with no changes writes nothing.

- **FR-003**: The importer MUST validate the frontmatter the loader needs (`name`, `description`, length limits) and MUST refuse a skill whose `name` differs from its directory.

- **FR-004**: The importer MUST resolve every `requires.mcps` entry against the registered MCP servers and every `requires.binaries` entry against `PATH`; unresolved requirements are recorded and the skill is marked `degraded`.

- **FR-005**: A `degraded` skill MUST NOT be listed to an agent whose run needs the missing requirement; the Skills page MUST show why.

- **FR-006**: Size caps: `SKILL.md` at 64 KB, whole skill directory at 2 MB, and a hard cap of 200 skills loaded, so the description list stays bounded.

- **FR-007**: Duplicate `name` across sources MUST be refused unless the operator picks one; the importer MUST NOT let the later one shadow the earlier.

- **FR-008**: `remove` MUST delete the directory and the manifest entry only, never a hand-written skill that is absent from the manifest.

- **FR-009**: A role skill preference MUST be data, not prompt text.

- **FR-010**: The Skills page MUST show name, source, trust, size, roles, requirement status and modification state, and MUST offer remove and re-sync.

- **FR-011**: No imported skill may contain a secret. The importer MUST run a pattern scan and report hits for review without printing the value.

### Key Entities

- **Library entry**: one manifest row per imported skill.

- **Selection entry**: name, source, reason, roles, phase. The input to the importer.

- **Requirement status**: `met`, `degraded` or `unmet`, with a reason.

## Success Criteria

- **SC-001**: 50 skills load, every description parses, and the `Skill` tool list stays under the prompt budget.

- **SC-002**: Three planted bad skills are all refused with distinct reasons.

- **SC-003**: A second import run produces zero file writes (idempotence proven by mtime).

- **SC-004**: Every library entry shows a real source and a real date; zero `unknown`.

- **SC-005**: No secret pattern match is stored in the manifest; hits are reported as counts and paths only.

## Assumptions

- `D:\skills` stays available as the source of truth for provenance; the import is a copy, not a link, so the app works on a machine without that folder.

- Licenses permit local use; anything unclear is marked `unreviewed` and excluded from the default set.

- The ten bundled skills are first-party and stay.

## Dependencies and gates

- **Depends on**: 005 (loader, MCP registry, visibility), 016 S1 (roles).

- **Gates**: G-build, G-run, G-auth (no path escape from the skills dir), G-evidence (import summary and idempotence), G-ship.

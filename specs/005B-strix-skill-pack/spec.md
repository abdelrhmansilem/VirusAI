# Feature Specification: Strix Skill Pack - sourced, tool-agnostic, bounded

**Feature Branch**: `005B-strix-skill-pack`
**Created**: 2026-11-22
**Status**: Implemented (2026-12-31). 18 of 18 tasks ticked: the inventory (`docs/strix-skill-inventory.md`), the importer (`cmd/skillimport/strixpack.go`, `strix_tokens.go`) and the imported packs under `skills/`. The pack is imported as data; the Strix engine itself is 021 and is not built.
**Input**: Import the Strix internal skill library into VirusAI with provenance and a hard per-agent cap.

## Why this phase exists

Phase 005A selects 40 skills from the local corpus and stops. Strix ships a second, complementary library inside its own repo: vulnerability playbooks, framework and technology guides, cloud guides, recon guides and tool playbooks. These are the concrete knowledge that makes its agents hunt in a structured way. The earlier analysis identified these as the largest immediate gain.

The checkout at `a1ccf77` contains 77 skill markdown files in 11 categories (78 markdown files including the category README); 67 are installable after exclusions. The importer MUST count what is actually on disk at import time, not a hard-coded number.

Copying them as-is would break two rules: Strix skills name sandbox-only tools (Caido, agent-browser, Kali binaries) that VirusAI does not have, and a flat import would blow the prompt budget. This phase namespaces the pack, rewrites tool references to tool-agnostic language, and binds a small subset to roles.

## Scope

In scope:

- A namespaced pack `skills/strix/<category>/<name>/SKILL.md` with 005A's `library.json` extended by `pack: "strix"`.
- A conversion tool: Strix frontmatter to VirusAI frontmatter, preserving name, description and source.
- Tool-agnostic rewriting: sandbox tool names become capability descriptions mapped to VirusAI tools where one exists.
- Provenance: source repo, commit `a1ccf77`, license Apache-2.0, import date, sha256 per skill, `NOTICE` update.
- Requirement validation: a skill that references an unavailable tool is marked `degraded` and hidden from agents, per 005A FR-004/FR-005.
- A skill budget: 1-3 preferred, 5 maximum per agent, 200 maximum loaded overall, shared with 019 FR-013.
- An on-demand `load_skill` tool.
- A Skills page filter for the Strix pack.

Out of scope:

- Importing the Strix CLI skills in the repo root (`npx skills add usestrix/strix`); those are for coding agents, not the product.
- The `scan_modes`, `coordination` and `analysis` categories as runtime skills: their content is ported as prompts and gates in 019 and 020. They stay in the source tree as design references only.
- Rewriting the playbooks' technical content beyond tool references.
- Automatic upstream sync.

## User Scenarios and Testing

### User Story 1 - Import once, with provenance (Priority: P1)

Running the importer against the local Strix clone writes one directory per selected skill and one manifest entry each. A second run writes nothing. Every entry shows a real source and commit.

Why: untracked content is how a plugin ecosystem becomes unauditable.

Independent test: run the importer twice on a clean tree; count entries, assert idempotence by mtime, and assert every entry has source, commit, license and sha256.

Acceptance scenarios:

1. Given the Strix clone at a1ccf77, when the importer runs with `--pack strix`, then one library entry is written per selected skill with source_ref containing the commit.
2. Given a second identical run, then zero files are written and zero manifest rows change.
3. Given a skill whose frontmatter lacks name or description, then it is refused and the summary names the file.
4. Given a skill name that collides with an existing 005A skill, then it is namespaced and the original is untouched.

### User Story 2 - No phantom tools (Priority: P1)

A Strix skill that says "use Caido list_requests" must be rewritten to describe the capability and point to the VirusAI tool, or be marked degraded. No agent may be told to call a tool that does not exist.

Why: 005A FR-005 forbids advertising an unmet requirement to an agent.

Independent test: plant one skill referencing Caido, one referencing nmap, one clean; assert the first is rewritten or degraded, the second is degraded if nmap is absent, the third is available.

Acceptance scenarios:

1. Given a skill with `Caido` or `caido_api`, when converted, then the text names the VirusAI intercept proxy tools instead.
2. Given a skill with `agent-browser`, when converted, then the text names the existing browser tool.
3. Given a skill naming a binary absent from PATH, when imported, then the manifest records `unmet_binary` and the skill is not listed to agents.
4. Given a skill with a secret-looking literal, when imported, then the value is not stored and only a path and count are reported.

### User Story 3 - The pack stays small at runtime (Priority: P1)

Skills are loaded on demand. The root selects 1-3 for a child, at most 5. The description list in the system prompt stays under the configured budget even with the full pack installed.

Why: 50 skills from 005A plus up to 67 from this pack would otherwise consume most of the prompt.

Acceptance scenarios:

1. Given a spawned agent with 6 requested skills, when `createAgent` is called, then it is refused with the maximum.
2. Given a reporting agent, when its prompt is rendered, then only its bound skills' descriptions appear.
3. Given `load_skill` with a skill outside the agent's role, then the call is refused and the reason is named.
4. Given the full pack installed, then total loaded skills are at most 200 and a prompt-size test passes.

### User Story 4 - Provenance is visible (Priority: P2)

The Skills page can filter to the Strix pack and shows commit, license, category and requirement status for each entry.

Acceptance scenarios:

1. Given the page, when filtering by pack `strix`, then only imported Strix entries are shown.
2. Given an entry edited locally after import, then it is shown as `locally modified` with the hash difference.
3. Given `NOTICE`, when a shipped build is produced, then it contains the Apache-2.0 attribution and states that changes were made to tool references.

### Edge Cases

- Two source skills with the same name in different categories: namespaced by category, no shadowing.
- A skill directory larger than 2 MB: refused as a whole.
- Case-insensitive filesystem comparison on Windows: collisions refused.
- A tool reference in a code fence: rewritten the same as prose; no exception for examples.
- A skill that references `finish_scan` or `agent_finish`: left as-is because 018 provides those names.

## Requirements

### Functional Requirements

- FR-001: The importer MUST read `strix/strix/skills/**/*.md` and MUST derive the expected count from the directory at import time.
- FR-002: Frontmatter MUST be converted to the fields 005A FR-001 requires, with `pack: strix`, `source: usestrix/strix`, `source_ref: a1ccf77`, `license: Apache-2.0`.
- FR-003: Conversion MUST preserve the body's technical content and MUST rewrite tool references to capability language plus the VirusAI equivalent where one exists.
- FR-004: Categories `scan_modes`, `coordination` and `analysis` MUST be excluded from the runtime pack and listed in a `reference-only` section of the import summary.
- FR-005: A skill referencing an unavailable MCP or binary MUST be marked `degraded` and MUST NOT be listed to an agent, per 005A FR-004/FR-005.
- FR-006: The pack MUST obey 005A size caps: 64 KB per SKILL.md, 2 MB per directory, 200 skills loaded maximum.
- FR-007: Names MUST be case-insensitively unique after namespacing; a collision is refused.
- FR-008: A secret-pattern scan MUST run before import; hits are reported as path and count only, never the value.
- FR-009: `load_skill` MUST be available to agents and MUST check the role binding and degraded state before returning content.
- FR-010: Agent spawn MUST enforce 1-3 preferred and 5 maximum skills, shared with 018 FR-003 and 019 FR-013.
- FR-011: `NOTICE` MUST be updated with the Apache-2.0 attribution and a statement that tool references were changed.
- FR-012: The Skills page MUST filter by pack and show source, commit, license, category, requirement status and modification state.

### Key Entities

- Pack entry: skill, category, source commit, license, sha256, requirement status.
- Conversion rule: source token, replacement text or `degraded` marker.
- Skill budget: per-agent count and total loaded count.

## Success Criteria

- SC-001: All on-disk skills in the selected categories import; zero unparsed frontmatter.
- SC-002: A second import produces zero writes, proven by mtime.
- SC-003: Zero skills in the installed pack reference Caido, agent-browser or a missing binary as an available tool.
- SC-004: Agent prompt size with the full pack installed stays under the configured budget.
- SC-005: A 6-skill spawn is refused; a 5-skill spawn succeeds.
- SC-006: NOTICE contains the attribution and the change statement.

## Assumptions

- The Strix clone stays available at import time; the import is a copy, so the shipped app does not need the clone.
- Apache-2.0 text and notices are retained in the pack directory.
- 005A's importer and manifest are implemented before this phase starts.

## Dependencies and gates

- Depends on: 005A (importer, manifest, Skills page), 016 (role bindings), 018 (spawn skill cap).
- Depended on by: 019 (skill selection in prompts).
- Gates: G-build, G-run, G-auth (no path escape from skills dir), G-evidence (import summary), G-ship (packaged skill list).



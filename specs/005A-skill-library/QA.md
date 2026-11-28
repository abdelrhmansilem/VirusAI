# QA — phase 005A: skill library

**Date**: 2026-11-28 · **Branch**: `release/0.2.0-beta` · **Owner**: chief + qa

Every FR and SC is either evidenced with captured output (see `verify/*.md`) or explicitly gap-listed below. No ship claim is made while a gate is red.

## Gates

| Gate | State | Evidence |
|---|---|---|
| G-build | GREEN | `verify/g-build.md` — `go build ./...` clean; `go test ./server -run ShippedSkills`, `go test ./server -run 'SkillLibrary|CapSkills|FilterSkillsForRun|SkillDescriptions|ShippedSkills'`, `go test ./cmd/skillimport -count=1` all pass |
| G-run | GREEN with residual | `verify/g-run.md` — 50 directories imported, all parse via `skill.LoadDir` with non-empty descriptions, description budget 20 526 / 24 576 bytes; server-boot `Skill` listing is the runtime slice's residual (loader-side filtering/cap/budget functions are in and tested) |
| G-auth | GREEN with noted skip | `verify/g-auth.md` — three planted bad skills refused with distinct reasons, traversal name refused, remove semantics correct; symlink-escape refusal implemented, its unit test SKIPs on Windows without symlink privilege (will exercise on Linux CI) |
| G-evidence | GREEN | `verify/g-evidence.md` — dry-run summary, idempotence by byte-hash + mtime test, `--verify` 50 ok/0 modified/0 missing, secret-scan counts-only report |
| G-ship | OPEN | UI slice pending (`UI-HANDOFF.md` written; `web/**` untouched by 005A builder per OOB) |

## Functional Requirements

- **FR-001** (manifest fields) — **EVIDENCED**. `skills/library.json` holds all 50 entries with `name`, `dir`, `source`, `source_ref`, `imported_at`, `sha256`, `trust`, `tags`, `roles`, `requires.mcps`, `requires.binaries`, `license`, `notes` (+ `status`/`unmet` for the FR-004 record). `TestShippedSkillLibraryManifestMatchesDisk` asserts the required fields are non-empty on every row.
- **FR-002** (selection-driven, idempotent) — **EVIDENCED**. Importer reads `SELECTION.md` (`--all` / `--name`); second run: `imported=0 skipped=50 refused=0` with byte-identical `library.json`; mtime no-op proven by `TestImportThenIdempotent`; a real change always rewrites (`TestManifestRewrittenWhenEntryChanges`).
- **FR-003** (frontmatter validation, name == dirname) — **EVIDENCED**. `bad-no-desc` refused (`frontmatter has no description`); `name-mismatch` refused (`frontmatter name ... differs from directory name ...` in `TestPlantedBadSkillsRefused`).
- **FR-004** (requirement resolution, degraded marking) — **EVIDENCED**. `bad-mcp` (unknown MCP) imported `degraded` with `unmet: ["mcp nonexistent-server"]`; `cloud-iam-deep` shipped `degraded` with `unmet: ["binary aws", "binary az"]` (binaries resolved against PATH at import; `--mcps` resolves against the shipped server set).
- **FR-005** (degraded hidden from agents; page shows why) — **PARTIAL**. Filtering implemented and tested as pure functions (`TestFilterSkillsForRunDropsDegraded`: degraded entry absent from the available list; `SkillUnavailableReason` renders `unmet: binary aws; binary az`). **Gap**: the assembly.go call-site wiring + Skills page rendering belong to the runtime/UI slices (T-03/T-04 notes).
- **FR-006** (size caps + 200 cap) — **EVIDENCED**. SKILL.md cap: `bad-oversize` refused (`SKILL.md is 70065 bytes, cap is 65536`, measured size in the refusal); directory cap enforced by `skillDirSize` (nothing partially copied); 200-skill cap deterministic in manifest order (`TestCapSkillsIsDeterministic`); shipped library well under it.
- **FR-007** (duplicate names refused) — **EVIDENCED**. `TestDuplicateNameRefused`: the later source is refused, never shadowed; manifest holds exactly one entry. Names compare case-insensitively throughout.
- **FR-008** (remove manifest-only) — **EVIDENCED**. Captured in `verify/g-auth.md`: hand-written skill removal refused (exit 1, directory untouched), manifest-known skill removed (dir + entry).
- **FR-009** (role preference as data) — **EVIDENCED** as data: `roles[]` + `tags[]` are manifest columns per entry (FR-001), ready for the 016 `roles.skill_tags` consumer. The role-preference prompt ordering itself is the 016/assembly concern, not 005A content.
- **FR-010** (Skills page) — **HANDOFF, NOT SHIPPED**. `UI-HANDOFF.md` specifies widgets, fields, endpoints, remove + re-sync flows; `web/**` intentionally untouched.
- **FR-011** (secret scan, value never printed) — **EVIDENCED**. Scan runs on every file at import; report = count + path only (`verify/g-evidence.md` §4); `TestHitStructNeverCarriesValue` proves the serialized hits cannot contain the value; the two real hits were manually reviewed as documentation placeholders (`-----BEGIN PRIVATE KEY-----...` template, `Bearer ATTACKER_TOKEN_HERE`), no real secret, none stored in the manifest.

## Success Criteria

- **SC-001** (50 skills load, descriptions parse, listing under budget) — **EVIDENCED**: 50 skills, `TestShippedSkillsParseCleanly` + `TestSkillDescriptionsUnderBudget` (20 526 rendered bytes < 24 576 budget).
- **SC-002** (three bad skills refused with distinct reasons) — **EVIDENCED**: `verify/g-auth.md` — missing description / size cap with measured bytes / traversal regex; unknown-MCP degrades per FR-004.
- **SC-003** (second import zero writes, mtime proof) — **EVIDENCED**: byte-identical manifest + `TestImportThenIdempotent` mtime assertion.
- **SC-004** (real source and date, zero unknown) — **EVIDENCED**: every entry carries `git:<sha>` (Claude-BugHunter pinned `git:7c368cb7`, 2026-10-25; bundled per-skill commits) or `local-snapshot:<date>` (Ai-Hunting, 2026-10-21); asserted by the provenance check in `TestShippedSkillLibraryManifestMatchesDisk`.
- **SC-005** (no secret value stored; counts and paths only) — **EVIDENCED**: scan report shape captured; `unmet`/`status` are the only scan-adjacent manifest fields; no match values anywhere.

## Known gaps / residuals

1. **Assembly wiring** — `FilterSkillsForRun`/`CapSkills` are implemented and tested but not yet called from `server/assembly.go` (kept out of 005A builder scope to avoid touching the loader under parallel work; see tasks.md T-03 note).
2. **Symlink-escape test** — skipped on this Windows host (no symlink privilege); the refusal path is implemented and per-component (designed against a real `EvalSymlinks` false-failure on `D:\skills\Skills` vs `Skills-Repos`).
3. **Server-boot `Skill` listing screenshot** — needs the DB stack; the loader-side equivalents (parse/cap/filter/budget) are pinned by tests.
4. **G-ship** — opens with the UI slice.
5. **Schema path deviation** — tasks.md T-01 named `specs/005A-skill-library/manifest.schema.json`; delivered at `skills/manifest.schema.json` (next to the file it validates) per the 005A implementation baseline.

## Schema validation (T-01 criterion "schema validates the file")

```
$ node -e "new (require('ajv').default)() ... compile(skills/manifest.schema.json) ... validate(skills/library.json)"
SCHEMA VALIDATION: PASS (50 entries)

# negative control (out-of-vocabulary trust + short sha256 injected)
NEGATIVE CONTROL: schema rejects out-of-vocabulary trust and short sha256
  /skills/0/trust must be equal to one of the allowed values
  /skills/1/sha256 must match pattern "^[a-f0-9]{64}$"
```

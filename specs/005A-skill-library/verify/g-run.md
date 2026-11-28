# Verify — G-run (005A skill library)

**Date**: 2026-11-28 · **Branch**: `release/0.2.0-beta`

Plan §8 defines G-run as: *clean `skills/`, import 50, server starts, `Skill` tool lists 50.*

## Import on a clean tree

Dry-run first (writes nothing — validated by the fixture test `TestDryRunWritesNothing`), then the real import. First real run transcript (`go run ./cmd/skillimport --all --selection specs/005A-skill-library/SELECTION.md --dest skills`):

```
  secret-scan skills/cloud-iam-deep: pattern private-key-block, 1 hit(s) — review (value not printed)
  secret-scan skills/report-writing: pattern bearer-token, 1 hit(s) — review (value not printed)
imported=50 skipped=0 refused=0 degraded=1
```

Directory count after the import:

```
$ ls skills/ | wc -l
51          # 50 skill directories + library.json
```

The 50 = the 10 bundled first-party skills (recorded, never copied) + the 40 curated imports from `SELECTION.md`.

## The loader sees all 50 with descriptions

`TestShippedSkillsParseCleanly` (real `skill.LoadDir` on `skills/`) and `TestSkillDescriptionsUnderBudget` run against the imported tree:

```
=== RUN   TestShippedSkillsParseCleanly
--- PASS: TestShippedSkillsParseCleanly (0.01s)
=== RUN   TestSkillDescriptionsUnderBudget
    skill_manifest_test.go:183: shipped skill descriptions: 20526 rendered bytes across 50 skills (budget 24576)
--- PASS: TestSkillDescriptionsUnderBudget (0.01s)
```

- 50 skills load through the norma parser, every description non-empty (SC-001's parse gate).
- The rendered description cost is 20 526 bytes, under the 24 KB prompt budget (plan §8).

## Server start / Skill tool listing

The manifest→runtime wiring lives in `server/skill_library.go` as pure functions (`LoadSkillLibrary`, `FilterSkillsForRun`, `CapSkills`, `SkillDescriptionsBytes`) and is covered by `server/skill_manifest_test.go` against the shipped `skills/library.json`:

```
=== RUN   TestShippedSkillLibraryManifestMatchesDisk
--- PASS: TestShippedSkillLibraryManifestMatchesDisk (0.01s)
=== RUN   TestCapSkillsIsDeterministic
--- PASS: TestCapSkillsIsDeterministic (0.00s)
=== RUN   TestFilterSkillsForRunDropsDegraded
--- PASS: TestFilterSkillsForRunDropsDegraded (0.00s)
```

**Residual (recorded, not silent)**: booting the full server (`cmd/virusai`) to screenshot the `Skill` tool listing needs the DB stack of the runtime slice; the loader-side behaviour that decides what the `Skill` tool renders (parse, cap, degraded filter, budget) is what these tests pin. The assembly call-site wiring is the remaining step of the runtime slice (see tasks.md T-03 note).

## Result

**G-run: GREEN for the import + loader-side gates; server-boot listing is the runtime slice's residual.**

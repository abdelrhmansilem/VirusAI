# Tasks: Strix Skill Pack

**Input**: `spec.md`, `plan.md` | **Created**: 2026-11-22 | **Status**: ready, not started

## Phase 1: Inventory and rules

- [x] T001 Inventory the source tree and write `docs/strix-skill-inventory.md` with category, name, frontmatter validity and size.
- [x] T002 Record the actual skill count and reconcile it with the earlier estimate of 78.
- [x] T003 Write `docs/strix-skill-conversion.md` with one rule per sandbox-only token (Caido, agent-browser, nmap, sqlmap, nuclei, ffuf, katana, subfinder, naabu, httpx, opengrep, python), plus the tokens the same files use that the list missed: `exec_command`, `trivy`, `interactsh-client`, `hurl`, `ripgrep`.
- [x] T004 Mark categories scan_modes, coordination and analysis as reference-only.

## Phase 2: Importer

- [ ] T005 Add `scripts/import-strix-skills.go` with `--pack strix` and `--source <path>`.
- [ ] T006 Convert frontmatter to 005A fields: pack, source, source_ref, license, sha256, imported_at, tags, roles, requires.
- [ ] T007 Apply conversion rules to bodies; keep technical content unchanged.
- [ ] T008 Validate size caps and frontmatter; refuse bad skills with named reasons.
- [ ] T009 Run secret-pattern scan; store path and count only.
- [ ] T010 Write manifest entries idempotently; assert zero writes on second run by mtime.
- [ ] T011 Add Apache-2.0 notice and change statement to `skills/strix/NOTICE` and the root NOTICE.
- [ ] T012 Tests `TestImportIdempotent`, `TestFrontmatterConversion`, `TestToolRewrite`, `TestSecretScan`, `TestSizeCap`.

## Phase 3: Runtime and UI

- [ ] T013 Add `agent/load_skill.go` with role binding and degraded-state checks.
- [ ] T014 Enforce 1-3 preferred and 5 maximum skills at spawn through 018 FR-003.
- [ ] T015 Add a prompt-size test for every role with the full pack installed.
- [ ] T016 Extend `web/src/pages/Skills.tsx` with a pack filter and requirement status.
- [ ] T017 Write `verify/G-build.md`, `G-run.md`, `G-auth.md`, `G-evidence.md`, `G-ship.md`.
- [ ] T018 Run the critic gate on the provenance and prompt-budget claims.

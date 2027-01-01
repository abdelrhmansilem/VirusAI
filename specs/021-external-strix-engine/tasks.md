# Tasks: External Strix Engine

**Input**: `spec.md`, `plan.md` | **Created**: 2026-11-22 | **Status**: ready, not started

## Phase 1: Preflight (US1)

- [x] T001 Add `server/strix_preflight.go` with independent Docker, Strix binary and version checks. `preflightStrix` runs each probe on its own (`docker version --format {{.Server.Version}}`, `strix --version`), 3 s timeout each, and reports `StrixCheck{Name, OK, Detail}` per check - a missing Docker does not hide a present binary. `StrixPreflight.Guard()` is the FR-006 seam: a scan start must call it before anything else and gets the reason instead of a subprocess. Nothing calls it yet - there is no scan-start route and no `StartScan` in the tree - so it is the rule the first scan path has to honour, and the tests are its only callers today. Read through `GET /api/settings/strix` (`server/router.go:281`, handler `server/strix_preflight.go`), which is read-only: enabling is a settings write, never a page load. Verified live against a running engine: both probes fail on this machine and the response names each one with its own detail (`exec: "docker": executable file not found in $PATH`).
- [x] T002 Add config keys: enabled, policy, docker path, strix path, provider profile, max concurrent. Default enabled=false, policy=lab-only. Keys are `strix.enabled`, `strix.policy`, `strix.docker_path`, `strix.strix_path`, `strix.provider_profile`, `strix.max_concurrent` (`server/strix_preflight.go`); defaults live in `defaultStrixConfig` so a fresh install reads them without a write, and `loadStrixConfig` reads the store over them. An unknown policy is refused rather than coerced, and a zero or negative `max_concurrent` becomes 1 (FR-007). `TestStrixConfigDefaultsAndPolicy` covers the defaults, all three policies, the refusal and the concurrency floor.
- [x] T003 Add `web/src/pages/ExternalEngines.tsx` showing disabled reason and policy. **Path corrected:** the app is Next.js App Router and has no `src/pages`, and this is a system capability rather than a function page, so it is `web/src/app/(main)/system/external-engines/page.tsx` with a sidebar entry in `web/src/navigation/sidebar/sidebar-items.ts`. It reads `GET /api/settings/strix` through `strixApi.strixPreflight` (`web/src/lib/api/strix.ts`) and shows the state badge, the policy, the max concurrency, the disabled reason in the engine's own words, and each check with its own detail - a missing Docker next to a present binary, not one merged verdict. Read-only by design: the page never enables the engine, because FR-001 makes that an explicit operator write and a page that did it on load would be the opposite. Verified against a running engine with neither Docker nor Strix installed: the page shows `Off`, `policy: lab-only`, the FR-001 reason, and `exec: "docker": executable file not found in $PATH` / `exec: "strix": executable file not found in $PATH` under their own names.
- [ ] T004 Test `TestNoDockerStartsEngine`, `TestDisabledReasonNamed`, `TestToolsNotRegisteredWhenDisabled`. **Two of the three exist (2027-01-01); the third cannot yet.** `TestDisabledReasonNamed` (`server/strix_preflight_test.go`) drives all three reasons: off, Docker missing with its own words, and the binary missing - and asserts a missing Docker does not hide a present binary. `TestNoDockerStartsEngine` asserts the guard refuses and counts the probes, so "no subprocess started" is observed: the runner is the only exec path and its call count does not move across the refusal, and no probe is scan-shaped. `TestToolsNotRegisteredWhenDisabled` waits for phase 4: there is no `strix-bridge` and no `mcp__strix__*` tool to find or fail to find, so a test named for it would assert nothing. The line stays unticked for that one.

## Phase 2: Scope fence (US2) - decisive gate

- [x] T005 Add `db/migrations/0013_external_scans.sql` for scans, import results and lab allowlist. **Number corrected:** 0013 is the threat models from 019, and migrations are numbered by what exists, so this is `db/migrations/0033_external_scans.sql` - the next number after 0032, nothing renumbered. Three tables: `external_scans` (status closed to queued/running/done/failed/cancelled, the policy stored as it was in force rather than derived), `external_scan_imports` (one row per finding the importer looked at, `imported` or `refused` with the reason, unique per `(scan_id, external_key)` so a second import of the same run updates instead of duplicating, `finding_id` ON DELETE SET NULL so the import record survives the finding), and `external_scan_allowlist` (unique entry). One live scan per task is a partial unique index (`uniq_external_scans_live_per_task`), so the concurrency rule holds even if a caller bypasses the bridge. Applied to a fresh database: `schema_migrations` records 33, the three tables exist. `TestExternalScansSchema` (`db/external_scans_test.go`) asserts the constraints - second live scan refused, unknown status refused, duplicate allowlist entry refused, duplicate import key refused - and passes against a live postgres.
- [x] T006 Implement lab allowlist parsing and target normalisation; RFC1918 must still be on the allowlist. `server/strix_allowlist.go`: `ParseLabAllowlist` takes exact hosts (through `db.NormalizeHost`) and CIDRs, and refuses the entries a matcher could never honour - a wildcard, a port, a URL, a malformed prefix - because an entry that silently never matches is worse than a refused one. `Allows` matches a name against exact entries and an address against exact entries or a CIDR, and **a private or reserved address is not implicitly local**: RFC1918, loopback, link-local, IPv6 ULA and the metadata address are refused unless they are on the list, and `RefusalReason` says which kind of address it was (it reuses `intercept.IsBlockedOrPrivate` rather than re-deriving the list). `NormalizeStrixTarget` turns a URL, `host:port` or bare host into the host the list is matched against. Tests (`server/strix_allowlist_test.go`): an empty list authorizes nothing; seven private/reserved forms refused and each refusal names the kind; exact hosts and CIDRs; a lookalike host refused; a CIDR does not authorize a name; unhonourable entries refused; target normalisation for URL, port, bracket-IPv6 and path; and the two halves composed. Checked by mutation: allowing private addresses implicitly, or letting an empty list allow everything, fails them. **The stored list is read by T007**, not here: this slice has no caller yet, so the parser is the rule the scan path has to apply, not a gate already in the way.
- [ ] T007 Implement `scan_start` refusal with zero subprocess start and a violation event.
- [ ] T008 Implement `blocked` policy refusing every tool call.
- [ ] T009 Test control vs attack matrix: in-scope start, public target refusal, off-allowlist private target refusal.
- [ ] T010 Write `verify/G-scope.md` with the commands and the traffic evidence. A red gate stops the phase.

## Phase 3: Proxy routing (US2)

- [ ] T011 Implement proxy env and CA injection for the Strix container.
- [ ] T012 Add the relay from the Docker bridge network to the 003 proxy; review under 017 SSRF rules.
- [ ] T013 Prove that all scan traffic appears in traffic.db and that a direct request is blocked.
- [ ] T014 If proof fails, remove `proxied` from shipped options and record the limitation in verify/G-scope.md.

## Phase 4: Bridge lifecycle (US4)

- [ ] T015 Add `bridge/strix/server.py` with exactly five MCP tools.
- [ ] T016 Implement `scan_status` reading run.json and agents.json read-only.
- [ ] T017 Implement `cancel` with descendant stop and audit row.
- [ ] T018 Implement process ownership and orphan detection on engine restart.
- [ ] T019 Implement exit-code mapping: 0 clean, 1 error with stderr tail, 2 imported findings.
- [ ] T020 Tests `TestStatus`, `TestCancelNoOrphan`, `TestExitCodeMapping`.

## Phase 5: Importer (US3)

- [ ] T021 Add `bridge/strix/import_map.py` and `server/strix_importer.go`.
- [ ] T022 Recompute CVSS via 020; never copy a score.
- [ ] T023 Create candidates with actor tool and task id; attach run artifacts with sha256 and size.
- [ ] T024 Mark incomplete reports; mark Caido exchange ids as a different evidence source.
- [ ] T025 Run 020 dedupe on import.
- [ ] T026 Tests `TestCandidateActor`, `TestCvssRecomputed`, `TestIncompleteNotFiled`, `TestEvidenceAttached`.

## Phase 6: Gates

- [ ] T027 Add UI view for policy, active scans and imported candidates.
- [ ] T028 Write `verify/G-build.md`, `G-run.md`, `G-auth.md`, `G-evidence.md`, `G-ship.md`.
- [ ] T029 Run critic then validator on the scope-fence claim; require a different-provider verdict before QA ships.

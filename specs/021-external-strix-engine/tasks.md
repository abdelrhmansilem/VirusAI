# Tasks: External Strix Engine

**Input**: `spec.md`, `plan.md` | **Created**: 2026-11-22 | **Status**: ready, not started

## Phase 1: Preflight (US1)

- [ ] T001 Add `server/strix_preflight.go` with independent Docker, Strix binary and version checks.
- [ ] T002 Add config keys: enabled, policy, docker path, strix path, provider profile, max concurrent. Default enabled=false, policy=lab-only.
- [ ] T003 Add `web/src/pages/ExternalEngines.tsx` showing disabled reason and policy.
- [ ] T004 Test `TestNoDockerStartsEngine`, `TestDisabledReasonNamed`, `TestToolsNotRegisteredWhenDisabled`.

## Phase 2: Scope fence (US2) - decisive gate

- [ ] T005 Add `db/migrations/0013_external_scans.sql` for scans, import results and lab allowlist.
- [ ] T006 Implement lab allowlist parsing and target normalisation; RFC1918 must still be on the allowlist.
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

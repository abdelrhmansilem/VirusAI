# Tasks: Finding Integrity and Export

**Input**: `spec.md`, `plan.md` | **Created**: 2026-11-22 | **Status**: ready, not started

## Phase 1: Data and CVSS

- [ ] T001 Create `db/migrations/0012_finding_integrity.sql`: cvss_vector, cvss_score, cwe_id, confidence, proof_basis, feature_snapshot, updated_at, finding_triage_events, finding_update_history.
- [ ] T002 Implement `report/cvss.go`: metric validation, vector build, base score and severity thresholds.
- [ ] T003 Test `report/cvss_test.go` with at least 5 published vectors including scope changed.
- [ ] T004 Test that a model-supplied cvss_score is ignored and logged.

## Phase 2: Strict report tool (US1, US2)

- [ ] T005 Define the 15 required fields and 9 optional fields in `agent/report_tool.go`.
- [ ] T006 Port exact validation error messages for PoC, counterevidence, severity condition, confidence rationale and fix effort.
- [ ] T007 Validate and compute cvss_breakdown server-side; store vector, score, severity.
- [ ] T008 Bind http_exchange_ids to task traffic rows; max 10, 128 chars, distinct, named errors.
- [ ] T009 Validate code_locations paths against workspaceRootFor; require fix_verification when fix_after is present.
- [ ] T010 Tests `TestBlankPocRefused`, `TestBlankCounterevidenceRefused`, `TestFakeExchangeRefused`, `TestAbsolutePathRefused`, `TestFixVerificationRequired`.

## Phase 3: FP gate (US3)

- [ ] T011 Add mode config key with off, shadow, enforce; default off.
- [ ] T012 Move `assessFindingVerification` before the finding write in the orchestration path.
- [ ] T013 Return a decisive error in enforce mode; write a shadow verdict row in shadow mode.
- [ ] T014 Write verification_status, poe_level and verification_note from the verdict.
- [ ] T015 Tests `TestEnforceRefusesBeforeWrite`, `TestShadowRecordsOnly`, `TestNotAssessedPolicy`, `TestValidQuoteWrites`.

## Phase 4: History, dedupe, export (US4, US5)

- [ ] T016 Append triage events on every status change; keep findings.status unchanged in value space.
- [ ] T017 Append update history on revision; recompute CVSS when the vector changes.
- [ ] T018 Implement LLM dedupe judge with separate profile and deterministic fallback; record model and reason.
- [ ] T019 Implement exporter for the seven artifacts with atomic writes and redaction.
- [x] T020 `report/sarif.go` emits SARIF 2.1.0: one rule per finding class, one result per finding, level from the finding's severity, `partialFingerprints["virusaiFindingId/v1"]` from the finding id, deterministic ordering, and a valid empty run. Conformance is checked against the **published** SARIF 2.1.0 document fetched at a pinned commit (`ffa72eb4…`, the Approved Errata) with its SHA-256 verified before use (`report/sarif_schema_test.go`), not against a copy in the repository: the schema belongs to the OASIS SARIF TC and their `LICENSE.md` is the OASIS IPR notice (RF on RAND), which is not a redistribution licence. The check is behind `VIRUSAI_SARIF_SCHEMA_CHECK=1`: the test exists, the CI step that sets the flag is pending (it needs a `workflow`-scoped change to `ci.yml`, which lands separately), so conformance is **not** enforced in CI yet. The structural tests stay unconditional, so the suite still means something offline. Failure modes are reported separately: `schema fetch failed` versus `artifact does not conform`.
- [ ] T021 Render unresolved coverage gaps into the executive report.
- [ ] T022 Add `web/src/pages/Exports.tsx` with artifact list and download.
- [ ] T023 Tests `TestDedupeCanonical`, `TestExportSetComplete`, `TestSarifValid`, `TestGapNamed`, `TestRedaction`.

## Phase 5: Gates

- [ ] T024 Write `verify/G-build.md`, `G-run.md`, `G-auth.md`, `G-scope.md`, `G-evidence.md`, `G-ship.md`.
- [ ] T025 Run critic then validator on the enforce-mode and proof-binding claims; record verdicts before calling the phase done.

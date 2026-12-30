# Tasks: Finding Integrity and Export

**Input**: `spec.md`, `plan.md` | **Created**: 2026-11-22 | **Status**: ready, not started

## Phase 1: Data and CVSS

- [ ] T001 Create `db/migrations/0012_finding_integrity.sql`: cvss_vector, cvss_score, cwe_id, confidence, proof_basis, feature_snapshot, updated_at, finding_triage_events, finding_update_history.
- [ ] T002 Implement `report/cvss.go`: metric validation, vector build, base score and severity thresholds.
- [ ] T003 Test `report/cvss_test.go` with at least 5 published vectors including scope changed.
- [x] T004 Test that a model-supplied cvss_score is ignored and logged. `report/model_score.go` detects the values a caller can send (`cvss_score`, `cvss_base_score`, `cvss_vector`, `cvss`, and the `score`/`base_score`/`base`/`vector` keys inside a `cvss` object; a bare `score` is deliberately not treated as an override, and `null`/`""` are not attempts). `report_finding` strips them from the call, passes them to `db.RecordFindingInput.ScoreOverrides`, and `RecordFindingTx` writes one row per value to `finding_score_overrides` (migration `0018`) in the same transaction as the finding; the result tells the model its score was ignored. Nothing reads the table back into a finding, so the stored score stays NULL until the engine computes one. Tests: `TestDetectSuppliedScores*` (report), `TestModelScoreOverrideIsRecordedNotApplied` (db: rows recorded, `cvss_score`/`cvss_vector` untouched, rows cascade with the finding), `TestReportFindingIgnoresModelSuppliedScore` + `TestReportFindingWithoutScoreRecordsNothing` (agent: the wiring, and that a clean payload records nothing). Migration is `0018`, not `0014`, because 019c-019e occupy 0014-0017.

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
- [ ] T020 Implement `report/sarif.go` and validate output against SARIF 2.1.0.
- [ ] T021 Render unresolved coverage gaps into the executive report.
- [ ] T022 Add `web/src/pages/Exports.tsx` with artifact list and download.
- [ ] T023 Tests `TestDedupeCanonical`, `TestExportSetComplete`, `TestSarifValid`, `TestGapNamed`, `TestRedaction`.

## Phase 5: Gates

- [ ] T024 Write `verify/G-build.md`, `G-run.md`, `G-auth.md`, `G-scope.md`, `G-evidence.md`, `G-ship.md`.
- [ ] T025 Run critic then validator on the enforce-mode and proof-binding claims; record verdicts before calling the phase done.

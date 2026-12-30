# Tasks: Finding Integrity and Export

**Input**: `spec.md`, `plan.md` | **Created**: 2026-11-22 | **Status**: ready, not started

## Phase 1: Data and CVSS

- [ ] T001 Create `db/migrations/0012_finding_integrity.sql`: cvss_vector, cvss_score, cwe_id, confidence, proof_basis, feature_snapshot, updated_at, finding_triage_events, finding_update_history.
- [ ] T002 Implement `report/cvss.go`: metric validation, vector build, base score and severity thresholds.
- [ ] T003 Test `report/cvss_test.go` with at least 5 published vectors including scope changed.
- [x] T004 Test that a model-supplied cvss_score is ignored and logged. `report/model_score.go` detects the values a caller can send (`cvss_score`, `cvss_base_score`, `cvss_vector`, `cvss`, and the `score`/`base_score`/`base`/`vector` keys inside a `cvss` object; a bare `score` is deliberately not treated as an override, and `null`/`""` are not attempts). `report_finding` strips them from the call, passes them to `db.RecordFindingInput.ScoreOverrides`, and `RecordFindingTx` writes one row per value to `finding_score_overrides` (migration `0018`) in the same transaction as the finding; the result tells the model its score was ignored. Nothing reads the table back into a finding, so the stored score stays NULL until the engine computes one. Tests: `TestDetectSuppliedScores*` (report), `TestModelScoreOverrideIsRecordedNotApplied` (db: rows recorded, `cvss_score`/`cvss_vector` untouched, rows cascade with the finding), `TestReportFindingIgnoresModelSuppliedScore` + `TestReportFindingWithoutScoreRecordsNothing` (agent: the wiring, and that a clean payload records nothing). Migration is `0018`, not `0014`, because 019c-019e occupy 0014-0017.

## Phase 2: Strict report tool (US1, US2)

- [x] T005 Define the 15 required fields and 9 optional fields. The tool is `report_finding` in `agent/tools.go` (there is no `agent/report_tool.go`; 019d put the tool in `finding_workflow.go` and the tool body lives in `tools.go`), and the contract itself is `report/payload.go` - the tool schema is generated from the same list the validator enforces, so a field cannot be advertised and unvalidated.
- [x] T006 Validation messages for PoC, counterevidence, severity-change conditions, confidence rationale and fix effort - **written for VirusAI, not ported**. Strix's `tool.py` is not in this repository, so the messages are ours: each names the field, says what it needs and what the value must be, and every refusal is returned in one error listing all of them. Recorded as a deliberate equivalent in `report/payload.go` rather than a port.
- [x] T007 `report.ParsePayload` maps the eight metrics onto the existing scorer (unknown metric names are refused rather than ignored), and `db.RecordFindingInput.Scoring` writes `cvss_vector`, `cvss_score` and the severity **label derived from the score** - so a finding cannot store "critical" at 7.5, and a caller-supplied severity is ignored. `TestReportStoresComputedCVSS`.
- [x] T008 `http_exchange_ids` bounds and existence: at most 10, 128 characters each, distinct after trimming, each named in the error. Existence is checked through `agent.ReportValidation.ExchangeExists`, wired by the server to `traffic.ReadEvidence` (`server/reportValidationFor`); an id the store cannot answer for is a refusal, not a pass (`TestFakeExchangeRefused`). The traffic store is indexed by exchange id across the engine rather than per task, so "exists" is the check this layer can make - a fabricated id has nothing behind it.
- [x] T009 `code_locations` are refused when absolute, when they contain `..`, when they resolve outside `agent.ReportValidation.WorkspaceRoot` (wired to `s.workspaceRootFor`), and when the line range is inverted; `fix_after` requires `fix_verification`, which has to be long enough to be one and to address closure, bypass review, preserved behaviour and how each was checked. `TestAbsolutePathRefused`, `TestFixVerificationRequired`.
- [x] T010 `TestBlankPocRefused`, `TestBlankCounterevidenceRefused`, `TestFakeExchangeRefused`, `TestAbsolutePathRefused`, `TestFixVerificationRequired` in `agent/report_contract_test.go`, plus `report/payload_test.go` for the contract itself and the report_finding prompt guidance updated in `agent/promptcatalog.go` and `agent/worker.go` (it told agents counterevidence was optional, which is no longer true).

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

- [x] T024 `verify/G-build.md`, `G-run.md`, `G-auth.md`, `G-scope.md`, `G-evidence.md` and `G-ship.md`, each with the command it runs, the output from this machine on 2026-12-30, and the environment variables named - a missing `VIRUSAI_PG_HOME` changes what runs, so the files say which variable each claim used. G-ship records its own limit: SARIF schema conformance is a test behind a flag whose CI step is pending, so the gate proves structure, not conformance, today.
- [ ] T025 Run critic then validator on the enforce-mode and proof-binding claims; record verdicts before calling the phase done.

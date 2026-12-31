# Feature Specification: Finding Integrity and Export - strict reports, CVSS, SARIF

**Feature Branch**: `020-finding-integrity`
**Created**: 2026-11-22
**Status**: Implemented (2026-12-31), with its gates recorded. All 25 tasks are done: the CVSS/report layer (`report/cvss.go`, migration `0012_finding_integrity.sql`), the false-positive gate in front of the write (`server/finding_gate.go`), the duplicate judge (`db/finding_dedupe.go`), the export set with a manifest measured from disk (`server/finding_exports.go`), and the critic and validator passes in `verify/G-critic.md`. The T025 record carries one honest limit: the verdicts rest on two passes, and the second one signed before the three fixes it raised were applied, so those fixes rest on their tests. The gate now defaults to `shadow` (023, decided 2026-12-31): every finding is judged and the verdict stored, nothing is refused, and `enforce` is an opt-in decision made on that data - the reason is written in the header of `server/finding_gate.go`.
**Input**: Port Strix v1.7.1 finding schema, server-side CVSS, dedupe and artifact writers into VirusAI.

## Why this phase exists

Today `report_finding` accepts almost anything: every quality field is optional, verification is assessed after the finding is already written, and the report generator ignores `verification_status`, `poe_level` and `verification_note` (`FUTURE-PLANS.md:33-38`). Strix does the opposite: a report cannot be filed without a working PoC, remediation, counterevidence and a severity-change condition, and CVSS is computed from eight metrics in code, never supplied by the model (`strix/tools/reporting/tool.py:155-170,303-332,982-`).

016 owns who may move a finding to `reported`. This phase owns what a report must contain and how it is exported. It also implements the false-positive gate described in `FUTURE-PLANS.md:48-81`, moving the decisive check before the write.

## Scope

In scope:

- A strict `file_finding` report schema with 15 required fields and validated optional fields.
- Server-side CVSS 3.1 computation from eight metrics, with vector and score stored; the model cannot supply a score.
- Counterevidence, confidence, severity-change conditions and fix-effort validation.
- Binding `http_exchange_ids` to real rows in the 003 traffic store; binding `code_locations.file` to the workspace root.
- The FP gate with `off` / `shadow` / `enforce` modes, using the existing `server/finding_verification.go:140-197` algorithm at write time.
- LLM dedupe with a separate model profile, based on root cause, with a deterministic fallback.
- Exports: `penetration_test_report.md`, `vulnerabilities/<id>.md`, `vulnerabilities.json`, `vulnerabilities.csv`, `findings.sarif` (SARIF 2.1.0), `coverage.json`, `run.json`.
- Atomic writes and a documented authoritative artifact.

Out of scope:

- The finding lifecycle state machine and separation of roles (016).
- New target-side testing tools (014) or scope changes (017).
- PDF/DOCX and email reports.
- Strix's dependency-CVE report type in v1; it needs its own PoC policy.

## User Scenarios and Testing

### User Story 1 - A report cannot be filed without proof (Priority: P1)

The reporter calls `file_finding` with an incomplete payload and gets a structured validation error listing every missing field. With a complete payload, the report is written and CVSS is computed by the server.

Why: the current optional-field schema is the root cause of weak reports and Informative closures.

Independent test: submit three bad payloads (blank PoC, blank counterevidence, missing severity condition) and one good payload; assert three refusals with distinct error lists and one stored finding with a server-computed score.

Acceptance scenarios:

1. Given a blank `poc_script_code`, when `file_finding` is called, then it is refused with "PoC script/code is REQUIRED".
2. Given blank `counterevidence`, when called, then it is refused with the counterevidence rule.
3. Given `confidence=medium` and no rationale, then it is refused.
4. Given a valid 8-metric breakdown, when stored, then `cvss_score` and `cvss_vector` are computed by the engine and ignore any score field the model sent.
5. Given a CVSS metric outside its allowed set, when called, then it is refused with the metric name and allowed values.

### User Story 2 - Evidence must exist (Priority: P1)

`http_exchange_ids` are checked against the task's traffic rows. `code_locations.file` must be relative and stay inside the workspace root. A report with a fix suggestion must include a fix verification statement.

Why: an evidence pointer to a non-existent exchange is worse than no pointer; it makes the report unauditable.

Acceptance scenarios:

1. Given a made-up exchange id, when filing, then it is refused and the id is named.
2. Given more than 10 exchange ids, when filing, then it is refused with the maximum.
3. Given `file: ../../etc/passwd`, when filing, then it is refused with the path rule.
4. Given `code_locations` with `fix_after` and no `fix_verification`, when filing, then it is refused.

### User Story 3 - The FP gate runs before the write (Priority: P1)

With mode `enforce`, a finding whose proof quote does not bind to a stored proof body is refused before any row is written. In `shadow`, the decision is recorded but the write proceeds. In `off`, no check runs.

Why: `FUTURE-PLANS.md:48-57` identifies the current insertion point as wrong; the finding is already in every report by the time verification complains.

Acceptance scenarios:

1. Given mode `enforce` and POE 2, when filing, then it is refused with `verification_blocked` and no finding row exists.
2. Given mode `shadow` and the same payload, when filing, then the finding is written and a shadow verdict row records what enforce would have done.
3. Given mode `enforce` and a valid quote binding, when filing, then the finding is written with `verification_status=verified`.
4. Given a non-text proof body, when filing, then the state is `not_assessed` and the configured policy decides refusal.

### User Story 4 - Duplicates collapse on root cause (Priority: P2)

Two agents file the same root cause with different titles. The dedupe step keeps one canonical finding and links the other as duplicate with the judge's reason and the model used.

Why: parallel hunters in 018 will produce overlapping reports by design.

Acceptance scenarios:

1. Given two reports with the same root cause, when dedupe runs, then one is canonical and the other is marked duplicate with a reason.
2. Given no dedupe model is configured, when dedupe runs, then the deterministic key fallback is used and the method is recorded.
3. Given a dependency finding, then package name, version and manifest path participate in the identity check.

### User Story 5 - One export set, machine and human readable (Priority: P2)

At finish, the engine writes the full artifact set to the run directory. The Markdown report states named gaps from coverage. The SARIF file is valid 2.1.0. A re-run does not duplicate per-finding files.

Acceptance scenarios:

1. Given a finished run, when export runs, then all seven artifacts exist with non-zero size.
2. Given a finding with CVSS and CWE, when SARIF is written, then rule id, level mapping and location are present.
3. Given an open coverage gap, when the executive report is rendered, then the gap is named.
4. Given export run twice, then per-finding Markdown files are not duplicated and writes are atomic.

### Edge Cases

- A severity change condition is an empty string of spaces: refused after trimming.
- `http_exchange_ids` contains duplicates: deduplicated in order, not refused.
- A finding is revised after filing: `update_finding_report` keeps an immutable update history; a new CVSS vector recomputes score and severity.
- `code_locations` with an absolute path: refused.
- A model supplies `cvss_score`: ignored and recorded as an attempted override.
- Two validators disagree: 016 rule applies; stricter wins until QA resolves.

## Requirements

### Functional Requirements

- FR-001: `file_finding` MUST require: title, description, impact, target, technical_analysis, poc_description, poc_script_code, remediation_steps, evidence, assumptions, counterevidence, confidence, severity_change_conditions, fix_effort, cvss_breakdown.
- FR-002: It MUST accept optional: endpoint, method, cve, cwe, code_locations, http_exchange_ids, confidence_rationale, fix_verification, fix_pr_body.
- FR-003: `confidence` MUST be one of `high`, `medium`, `low`; `fix_effort` one of `trivial`, `low`, `medium`, `high`.
- FR-004: `confidence_rationale` MUST be non-empty when confidence is not `high`.
- FR-005: `counterevidence` and `severity_change_conditions` MUST be non-empty after trimming, with the exact error messages from `strix/tools/reporting/tool.py:303-332`.
- FR-006: `cvss_breakdown` MUST contain all eight metrics: attack_vector N/A/L/P, attack_complexity L/H, privileges_required N/L/H, user_interaction N/R, scope U/C, confidentiality N/L/H, integrity N/L/H, availability N/L/H.
- FR-007: The engine MUST build `CVSS:3.1/...` from those metrics, compute the base score and severity label, and store vector, score and severity. Any model-supplied score field MUST be ignored and logged.
- FR-008: `http_exchange_ids` MUST be at most 10, each at most 128 characters, distinct after trimming, and MUST exist in the task's traffic rows. Strix's error strings are the baseline.
- FR-009: `code_locations.file` MUST be relative, MUST NOT contain `..`, and MUST resolve inside the workspace root. Each location allows file, start_line, end_line, snippet, label, fix_before, fix_after.
- FR-010: If any location carries `fix_after`, `fix_verification` MUST be non-empty and MUST state closure, bypass review, preserved behaviour and how each was checked.
- FR-011: The FP gate MUST run before the finding write. Modes: `off`, `shadow`, `enforce`, configured like the existing lessons mode. The existing POE and quote-binding algorithm is reused unchanged.
- FR-012: `finding_triage_events` MUST be append-only with finding id, from status, to status, actor, reason, created_at. The 016 lifecycle is stored there; the human `findings.status` column is not repurposed.
- FR-013: A revision MUST append to an immutable update history and recompute CVSS when the vector changes.
- FR-014: Dedupe MUST use a separate LLM profile when configured, judge on technical root cause, return JSON with canonical id and reason, and record the model name. Without a profile, a deterministic key of target plus root-cause signature is used.
- FR-015: Exports MUST be written to the run directory: `penetration_test_report.md`, `vulnerabilities/<id>.md`, `vulnerabilities.json`, `vulnerabilities.csv`, `findings.sarif`, `coverage.json`, `run.json`.
- FR-016: SARIF MUST be version 2.1.0, map CVSS severity to SARIF level, emit one rule per finding class and include `partialFingerprints` from the finding id.
- FR-017: `coverage.json` MUST include every ledger row and every gap; the executive report MUST name unresolved gaps.
- FR-018: `run.json` MUST record status, mode, targets, model, token usage, cost, budget and finish reason.
- FR-019: Every export write MUST be temp-file plus sha256 plus length check plus `fsync` plus atomic rename, following the pattern in `evidence/store.go:62`.
- FR-020: All report text MUST be redacted for provider keys and session tokens before it is written.

### Key Entities

- Finding report: the 15 required fields plus optional fields, vector, score, severity, verification state.
- CVSS breakdown: eight metrics, computed vector, score and severity.
- Verification verdict: mode, POE, quote binding, state, checked_at.
- Dedupe verdict: canonical id, reason, model, method.
- Export artifact: path, sha256, size, generated_at.

## Success Criteria

- SC-001: Three planted malformed reports are refused with three distinct error lists; zero rows written.
- SC-002: 100 percent of stored findings have a server-computed CVSS vector and score; zero model-supplied scores accepted.
- SC-003: In enforce mode, a bad proof produces zero finding rows; in shadow mode, one row and one shadow verdict.
- SC-004: Duplicate reports collapse to one canonical finding in a two-agent scripted run.
- SC-005: `findings.sarif` validates against SARIF 2.1.0 and all seven artifacts exist after a finished run.
- SC-006: A report containing a session token in free text is redacted before export.

## Assumptions

- CVSS library available in Go, or a small in-repo implementation of CVSS 3.1 base scoring with tests against known vectors.
- 003 traffic store exposes exchange ids for a task.
- 016 state machine exists; this phase adds content and export only.

## Dependencies and gates

- Depends on: 016 (lifecycle), 019 (chain), 014 (scope-gated traffic), FUTURE-PLANS section 1.4/1.5 data columns.
- Depended on by: 021 (importer), 022 (headless export).
- Gates: G-build, G-run, G-auth (only reporter role can file), G-scope (traffic id binding), G-evidence (proof gate and replay), G-ship.

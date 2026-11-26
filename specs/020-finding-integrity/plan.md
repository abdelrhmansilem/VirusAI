# Implementation Plan: Finding Integrity and Export

**Feature Branch**: `020-finding-integrity` | **Spec**: `spec.md` | **Created**: 2026-11-22
**Status**: ready for implementation; blocked until 016 and 019 are closed.

## Technical Context

- Go engine, PostgreSQL, existing `report/` package (`report/report.go`, `report/findings.go`).
- New migration `db/migrations/0012_finding_integrity.sql`.
- CVSS 3.1 base scoring: prefer a maintained Go library; otherwise implement with a vector table and test against published vectors. No network call at report time.
- FP gate: reuse `server/finding_verification.go:140-197` and the mode switch pattern from `server/lessons.go:25-34`.
- Exports: existing atomic write pattern in `evidence/store.go:62`.

## Port manifest (Strix @ a1ccf77)

| Strix source | VirusAI target | Mode | Note |
|---|---|---|---|
| `tools/reporting/tool.py:155-170` required fields | `agent/report_tool.go` schema | PORT | Exact error messages kept |
| `tools/reporting/tool.py:303-332` analysis validation | same | PORT | Counterevidence, confidence, severity condition |
| `tools/reporting/tool.py:30-60` CVSS metrics | `report/cvss.go` | PORT | Eight metrics and allowed values |
| `tools/reporting/tool.py:135-150` CVSS calc | `report/cvss.go` | PORT | Use Go library, same vector string |
| `tools/reporting/tool.py:41-60,335-355` locations | `agent/report_tool.go` | PORT | Relative path rule, fix verification |
| `tools/reporting/tool.py:http_exchange_ids` | `agent/report_tool.go` | NATIVE | Bind to 003 traffic table |
| `report/dedupe.py:68-136` judge prompt | `report/dedupe.go` | PORT | Root-cause focus, JSON response |
| `report/dedupe.py:347-416` flow | `report/dedupe.go` | NATIVE | Use `llmpool` profile selection |
| `report/writer.py:139-198` outputs | `report/exporter.go` | NATIVE | Same filenames, Go implementation |
| `report/sarif.py` | `report/sarif.go` | NATIVE | SARIF 2.1.0 |
| `report/coverage.py` | `report/exporter.go` | NATIVE | Read existing ledger |

## Constitution check

- Principle I: no new runtime dependency at install. A Go library is compiled in. Green.
- Principle II: exchange ids must exist in gated traffic rows; no evidence from ungated traffic. Green.
- Principle III: PoC, counterevidence and proof binding are mandatory in enforce mode. Green.
- Principle IV: Apache-2.0 text and notice retained for ported messages and tables. Green.
- Principles V and VI: exports reachable from the UI; redaction before write. Green.

## Project structure

```
db/migrations/0012_finding_integrity.sql   new columns and triage events
report/cvss.go                             metric validation and base score
report/cvss_test.go                        known vectors
report/dedupe.go                           LLM and deterministic dedupe
report/sarif.go                            SARIF 2.1.0 writer
report/exporter.go                         seven artifacts, atomic writes
agent/report_tool.go                       strict file_finding tool
agent/report_tool_test.go                  field validation tests
server/fp_gate.go                          off/shadow/enforce at write time
server/fp_gate_test.go                     gate tests
web/src/pages/Exports.tsx                  artifact list and download
```

## Implementation order

1. Migration and CVSS. Add columns: cvss_vector, cvss_score, cwe_id, confidence, proof_basis, feature_snapshot, updated_at, triage events table. Implement and test CVSS against published vectors.
2. Strict report tool. Replace the optional-field path with the required schema; exact error messages; exchange id and code location binding.
3. FP gate. Move `assessFindingVerification` before the write; add off/shadow/enforce with a config key and audit rows. Test all three.
4. Revision and triage events. Append-only history, recompute CVSS on vector change.
5. Dedupe. LLM judge with separate profile, deterministic fallback, canonical/duplicate links.
6. Exporters. Seven artifacts, atomic writes, redaction, SARIF validation. Add the UI artifact list.
7. Gates. Write `verify/G-*.md` and run critic and validator on the proof-binding claims.

## Test plan

- Unit: required fields, metric sets, vector generation, score for known vectors, path validation, exchange id limits.
- DB: triage event append-only, revision history, duplicate link.
- Security: model-supplied score ignored, enforce mode refuses before write, token redacted in export.
- Integration: full run, export set, SARIF parsed by a validator.
- Regression: `go test ./...` and `tsc --noEmit`.

## Risk mitigations

- Status vocabulary: 016 lifecycle lives in `finding_triage_events`; `findings.status` keeps its human values. No silent conversion.
- Shadow first: ship `off` and `shadow` before `enforce`; compare verdicts for one release window before enforcement is default.
- CVSS licence: verify the chosen Go library licence is compatible with AGPL-3.0 and add its notice.
- Dedupe cost: cap the number of judge calls per run and reuse the existing profile rate limits.

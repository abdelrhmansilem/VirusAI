# FR-D verify — rejected candidates recorded as hardening notes, not a gate

---
owner: builder (P008-FRD)
created: 2026-11-17
updated: 2026-11-17
status: done
---

Spec: [spec.md](../spec.md) (FR-D, US4, SC-005/006). Plan: [plan.md](../plan.md) §10
(pre-populated register), §2 coverage rows 7/8. Task: T-10. Source dispositions: engagement
`virusai-backend-review-2026-11-17` `STATE.json`, `06-validation/<id>.json` verdicts and
`07-report/QA.md`. This is a documentation-only task: no code, no gate, no new finding.

## Outcome

Every item in [plan.md](../plan.md) §10 is reproduced below with the exact marker. Each is a
non-goal hardening note only — none is a finding, none carries a severity, CVSS vector, score or
any other rating value, and none is promoted to an acceptance gate (SC-005). The four
`needs_validation` verdicts are handled outside this register: three are closed by FR-A/FR-B/FR-C
and one (JWT revocation) is already fixed at HEAD; only the residual JWT-logout observation is
retained here.

## §10 hardening-notes register (T-10 finalised)

Each row states the exact marker verbatim.

| # | §10 note (plan/spec FR-D) | Source ID(s) | Disposition marker |
|---|---|---|---|
| 1 | JWT logout residual — revocation **fixed at HEAD** via key rotation; no in-app logout endpoint remains | VAI-SRV-02 | rejected as finding / retained as hardening note, not a gate |
| 2 | Egress cache-key transport fingerprint | R5-02 | rejected as finding / retained as hardening note, not a gate |
| 3 | SSE client read deadline | VAI-R6-02 | rejected as finding / retained as hardening note, not a gate |
| 4 | Keyword-DSN password redaction | VAI-R6-03 | rejected as finding / retained as hardening note, not a gate |
| 5 | Bind-failure cluster cleanup | VAI-R6-04 | rejected as finding / retained as hardening note, not a gate |
| 6 | Adopt-vs-stop family — VAI-R6-04; VAI-DB-01 source-task composition; VAI-DB-02 downgrade hard-fail; R4-01 AI/proxy scope-source drift; R4-02 intercept rule-cache cold-load fail-open; R5-01 CONNECT/non-HTTP-tunnel disclosure | VAI-R6-04, VAI-DB-01, VAI-DB-02, R4-01, R4-02, R5-01 | rejected as finding / retained as hardening note, not a gate |

All six §10 notes carry the marker. No item in this register has a severity, CVSS vector/score,
payout estimate or any rating value attached (SC-005). `VAI-R6-04` legitimately appears in two
notes (bind-failure cleanup and the adopt-vs-stop family), matching plan.md §10 verbatim; this is
not a second finding.

## Explicit confirmations (T-10 done-criteria)

1. **VAI-SRV-02 JWT revocation is FIXED at HEAD.** Password change rotates the signing key via
   `rotateJWTKey()` (first landed in `02366ee`, present in the current tree), so old tokens fail
   immediately. It is not a work item in this phase. Only the residual "no in-app logout endpoint"
   observation is retained — as the row-1 hardening note above. (Corroborated by `07-report/QA.md`
   §1a, spec.md "Why this phase exists", plan.md §1.)
2. **VAI-DB-03 is closed in FR-B and is NOT double-counted with VAI-R6-04.** VAI-DB-03 (adopted PG
   cluster lifecycle) is the work item closed by [FR-B.md](FR-B.md) and
   [FR-B-decision.md](FR-B-decision.md) under outcome B1 (stop the adopted cluster on exit). It is
   explicitly excluded from the §10 register ("VAI-DB-03 is closed in FR-B and is not counted
   here"). VAI-R6-04 (bind-failure orphaned cluster) is a distinct, rejected candidate in the same
   orphaned-postmaster resource family; it stays rejected and is retained only as a hardening note.
   The two keep distinct root causes and are never merged or counted together.
3. **The 9 rejected candidates stay rejected.** The nine distinct IDs in the register —
   R5-02, VAI-R6-02, VAI-R6-03, VAI-R6-04, VAI-DB-01, VAI-DB-02, R4-01, R4-02, R5-01 — are exactly
   the nine `rejected` rows in the engagement's disposition ledger. None is reopened, promoted or
   re-scored here.
4. **No item was promoted to an acceptance gate, and no work item asserts a confirmed finding
   (SC-006).** FR-D attaches no gate to any note. Every task T-01…T-10 traces either to one of the
   three still-open `needs_validation` IDs (VAI-SRV-01 → FR-A, VAI-DB-03 → FR-B, VAI-R6-01 → FR-C)
   or to a retained hardening note; none claims a confirmed finding.

## Cross-check against engagement validation verdicts

`STATE.json`: `total=13, confirmed=0, needs_validation=4, rejected=9, replay_failures=0`, stage
`closed`. Every §10 source ID was checked against its `06-validation/<id>.json` verdict:

| ID | Verdict in `<id>.json` | Occurs in §10 note(s) |
|---|---|---|
| R5-02 | rejected | 2 (cache-key fingerprint) |
| VAI-R6-02 | rejected | 3 (SSE read deadline) |
| VAI-R6-03 | rejected | 4 (keyword-DSN redaction) |
| VAI-R6-04 | rejected | 5 and 6 (bind-failure; adopt-vs-stop family) |
| VAI-DB-01 | rejected | 6 (source-task composition) |
| VAI-DB-02 | rejected | 6 (downgrade hard-fail) |
| R4-01 | rejected | 6 (AI/proxy scope-source drift) |
| R4-02 | rejected | 6 (intercept rule-cache cold-load fail-open) |
| R5-01 | rejected | 6 (CONNECT/non-HTTP-tunnel disclosure) |

All nine verdicts read `rejected` with `severity: null`; the disposition matches `07-report/QA.md`
§1b and the register above. Zero discrepancies. The four `needs_validation` IDs are intentionally
absent from the rejected register: VAI-SRV-01 → [FR-A.md](FR-A.md), VAI-DB-03 → [FR-B.md](FR-B.md),
VAI-R6-01 → [FR-C.md](FR-C.md), and VAI-SRV-02 fixed at HEAD (row 1 note only). The FR-A/B/C
verification notes are referenced here for that closure and are not modified by this task.

## Scope / out of bounds

Documentation only. No code edit, no other file, no commit; earlier phases, `web/**`, `desktop/**`
and the FR-A/B/C files were read only and left untouched. The live instance on
`8790/8791/8792` was not touched.

## One assumption most likely to break

Source IDs/dispositions are taken as recorded in the engagement `STATE.json`, `06-validation/<id>.json`
and `07-report/QA.md`, and in plan.md §10; if any of those ledgers is later amended, this register
must be re-synced. HEAD drift (brief `3440e73`; spec/plan pin `6af8c52`; FR-A/B were run at later
child commits) does not affect the rejected dispositions, which were pinned at `a68d271` and stated
to be insensitive to that drift; JWT revocation is confirmed present at HEAD via `rotateJWTKey()`.

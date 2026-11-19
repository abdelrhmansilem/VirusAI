# QA - final delivery gate: 016 Agent Squad (re-gate)

Role: delivery gate (read-only). Worktree `D:\Temp\opencode\virusai-016`, branch `virusai-016`, base `9cca74e`, all work uncommitted. No code edited, no commit made.

verdict: ship
blocking:
  - (none)
notes:
  - FR-010 residual - `db/findings.go::AddToolFinding` now registers a deterministic tool finding directly at `candidate` with `found_by='tool'` and one evidence artifact in one tx, but the helper is UNBOUND: no production scanner calls it yet, so deterministic hits still enter via `report_finding` at `draft`. No bypass flag exists; the helper adds no lifecycle_state UPDATE (candidate is the INSERT value). Residual, not a red gate.
  - SC-005 residual - `server/squad_manifest_test.go::TestCriticToolListHasNoExploitationTools` is an honest MANIFEST-LEVEL proof (critic tool list excludes `report_finding`, `WebFetch`, `Bash`); the literal acceptance criterion (proven by the tool-call log of that task) is still not captured. Residual, not a red gate.
  - G-ship residual - GREEN at the tool/DB layer only; the live engine run (spawned worker + real LLM + authorized target) is still owed and is not claimed.
  - targeted3 note - the broad regex run `targeted3` pulled two unrelated tests by substring (`TestDeliveryStateTransitions` notification claim in db, `TestDecodeEvidenceBodyGzipQuoteFound` gzip fixture in server); both environmental, neither a 016 test. The exact-anchored `db3`/`server3` suites are the correct signal and are green.
  - D-009 parallel drift: main branch moved to `84074a1` during QA; all 016 evidence is from `9cca74e`. Re-merge reconciliation is a separate owner decision, out of 016 scope.
metrics:
  confirmed: 15   # FR PASS 11 (001-009,011,012) + SC PASS 4 (001,002,003,004)
  rejected: 2     # FR PARTIAL 1 (010 unbound helper) + SC PARTIAL 1 (005 manifest-level)
  replay_failures: 0
  false_positive_rate: 0%

## 1. FR / SC coverage map

Each line: requirement - verdict - concrete evidence (named test + result, or code location + reasoning). All named tests passed in the captured targeted suites and in the fresh verification (`db3`/`server3`), plus my earlier independent fresh-DB re-run.

### Functional requirements

| FR | Verdict | Evidence |
|---|---|---|
| 001 roles table | PASS | `db/migrations/0009_agent_squad.sql:4-11` + `db/roles.go:37-48` (10 seeds, `prompt_key == name`, no prompt text in Go). `db TestRolesSeededExactly`, `TestSeedRolesIdempotentAndEditable`. |
| 002 delegate child task | PASS | `server/delegate.go:290-402` creates child with `role` + `delegated_by`, copies/subsets scope, returns task id; manifest applied at run start via role header (`server/assembly.go:241,354`). `server TestDelegateStructuredResultComesFromRows`, `TestDelegateUnknownRoleRefusedWithKnownRoles`. |
| 003 explicit/event-sourced state | PASS | `finding_events` table + `transitionInTx` appends event and updates denormalized column in one tx (`db/finding_state.go:282-326`). `db TestCanTransitionMatrix` (full 36 pairs), `TestTransitionEventAndColumnAtomic`. |
| 004 separation of duties | PASS | `decide()` self-check before matrix/capability (`db/finding_state.go:124-132`), violation written, tool + HTTP + runtime paths. `db TestTransitionSelfValidationWritesViolationEvent`, `server TestReviewToolSelfValidationWritesViolation`, `TestFindingReviewHTTPSelfValidationViolation`, `TestRuntimeSelfValidationFromRunIdentity`. R1 fixed. |
| 005 critique gating | PASS | `doCritique` requires validate capability, >=1 kill condition, verdict survives/broken (`server/review_tools.go:63-98`). `server TestReviewToolRejectsBadInput`, `TestReviewToolCritiqueValidateFlow`, `db TestReviewCritiqueAtomic`. |
| 006 validation gating | PASS | `doValidate` requires validate capability, replay artifact, replay+impact gates, records control_diff when supplied (`server/review_tools.go:105-146`); `HasValidationProof` requires evidence array + >=2 gates (`db/finding_state.go:227-230`). `db TestPrerequisiteValidationRequiresProof`, `server TestReviewValidationAtomic`. |
| 007 no reported without validation | PASS | report guard requires `lifecycle_state=validated` + `review:<id>` citation shared by Go and SQL (`server/orchestration.go:499-531`, `db/finding_state.go:41-70,231-235`). `server TestReportGuardRequiresValidatedAndCitation`, `db TestPrerequisiteReportRequiresReviewRef`, `TestReviewRefCitationBoundary`. R2 fixed. |
| 008 finding carries fields | PASS (was GAP, fixed) | `found_by` written (`db/findings.go:102-105`); project via `tasks.project_id`; evidence via events/bindings; `validated_by` now written in the same tx as the validation review (`db/finding_reviews.go:111-119`, `UPDATE findings SET validated_by=NULLIF($1,'')` when Target==validated), threaded from `doValidate` (`server/review_tools.go:136`, `ValidatedBy: actor`). `db TestReviewWritesValidatedBy` asserts NULL after critique-only and actor after validation. |
| 009 coverage matrix | PASS | `coverage` table `(task_id,asset,class,state,reason)`, 4 states, `UpsertCoverage`/`SeedCoverageMatrix`/`CoverageSummary` (`db/coverage.go`). `server TestReviewToolRecordCoverageGates`, `TestRecordCoverageManifestGate`, `TestFindingReviewHTTPCoverageGaps`. |
| 010 deterministic tool finding | PARTIAL (improved) | No bypass flag (grep confirms none); same review path. `db/findings.go::AddToolFinding` inserts a `candidate` finding with `found_by='tool'` + evidence artifact in one tx (no lifecycle_state UPDATE), tested by `db/finding_tool_test.go`. Helper is UNBOUND in production (see notes); deterministic hits still enter at draft via `report_finding`. |
| 011 violation events surfaced | PASS | `transitionInTx` writes `event_type='violation'` (`db/finding_state.go:293-307`); exposed by `db.ListFindingEvents` and `GET /api/findings/{id}/events`. `db TestTransitionSelfValidationWritesViolationEvent` asserts exactly one violation event + no state change. |
| 012 structured delegation result | PASS (was GAP, fixed) | `server/delegate.go:485-507` now parses the production evidence schema `[{"kind","ref"}]` with a legacy bare-string-array fallback; empty/null tolerated. `server TestDelegateResultIncludesAttachedEvidence` attaches evidence via the exact production writer and asserts the ref appears in `buildDelegateResult`. |

### Success criteria

| SC | Verdict | Evidence |
|---|---|---|
| 001 >=3-role squad, manifests match | PASS (upgraded) | `server/squad_manifest_test.go::TestSquadThreeRolesManifestMatch` delegates recon+webapp+critic in one run, asserts three role-bearing children, DB role headers resolved, and per-role allow/deny tool gates. |
| 002 self-validation refused + second agent succeeds | PASS | `TestRuntimeSelfValidationFromRunIdentity` (refusal + violation + state unchanged) + `db TestReviewValidationAtomic` / `server TestFindingReviewHTTPReviewFlow` (peer validation succeeds). |
| 003 100% reported have validation + artifact | PASS (by enforcement) | `evaluate()` requires `HasValidationProof && HasReportRef` for `reported` (`db/finding_state.go:185-188`); single writer; report guard. No global reconciliation query test, but structurally enforced. |
| 004 coverage sums = assets x classes, no unattributed | PASS (upgraded) | `db/coverage_test.go::TestCoverageSummaryExactTotals` seeds 3 assets x 4 classes, asserts 12 rows, exact 12/5/3/2/2 buckets, and class/asset totals of 12/12 with no unattributed bucket. |
| 005 critic evaluates without re-running exploitation | PARTIAL (strengthened) | `server/squad_manifest_test.go::TestCriticToolListHasNoExploitationTools` proves at MANIFEST level that a critic run header drops `report_finding`, `WebFetch`, `Bash`; the literal tool-call-log proof remains a G-ship residual (see notes). |

## 2. Gate verdicts

| Gate | Verdict | Basis |
|---|---|---|
| G-build | GREEN | `build3.exit` BUILD3_EXIT=0; `build3.out` absent (go build emits no stdout on success), independently confirmed with a fresh `go build ./...` = 0. |
| G-run | GREEN | `db3.exit/out` DB3_EXIT=0 (10.365s), `server3.exit/out` SERVER3_EXIT=0 (19.182s), exact-anchored suites; earlier `targeted`/`targeted2` green on fresh DBs; independent re-run green. |
| G-auth | GREEN | 36-pair matrix; self-validation refused on tool, HTTP and runtime identity paths; manifest absence proof; context-only identity (`TestDelegateParentFromContextNotModel`, `TestDelegateRoleFromDBNotModel`). |
| G-scope | GREEN | `TestDelegateScopeWideningRefusedNarrowerRuns`, `TestDelegateNonHostScopeWideningRefused`; both paths use the single `db.ScopeAllowsHost` gate; parent id from context only. |
| G-evidence | GREEN | Atomic review+transition, four prerequisite tests, report guard, single writer (grep: only `transitionInTx` and the flagged D-003 backfill UPDATE `lifecycle_state`), R2 boundary match shared by Go guard and SQL; `validated_by` written in the same review tx. |
| G-ship | GREEN (tool/DB layer) | Chained delegate -> candidate -> critique -> validate -> report on clean DB; live engine run explicitly listed as residual, not claimed. |
## 3. PLAN invariants

1. **One root** - PASS. No second workspace/path resolver added; the only new resolver is the single `agent.SetRoleResolver(roleResolverFromDB(pg))` installed in `server/assembly.go:241`.
2. **One gate** - PASS. Delegated scope validated through the existing `db.ScopeAllowsHost`; no new host check (`server/delegate.go:208-253`).
3. **One auditor** - PASS. New review/delegate/coverage tools registered through the existing `wrTool` path (activity rows); no parallel audit store or table introduced.
4. **Finder is not validator** - PASS. One `transitionInTx` decides and writes; both tool and HTTP paths call it; no bypass flag; R1 identity fix makes the check live on real runs.

Single-writer re-check: repo-wide grep for `UPDATE findings SET lifecycle_state` returns exactly two sites - `db/finding_state.go:319` (inside `transitionInTx`) and `:354` (the settings-flagged D-003 legacy backfill). The new `UPDATE findings SET validated_by=...` in `db/finding_reviews.go:115` is a different field and does not breach this invariant. `AddToolFinding` uses `lifecycle_state` as an INSERT value, not an UPDATE, and is unbound.

## 4. R1 / R2 disposition

- **R1 - genuinely fixed.** `agent/tools.go:1411-1417` `findingWorker` derives `found_by` from `intercept.TaskActorFromContext` - the same label `reviewActor` reads in `server/review_tools.go:23-39`. `TestRuntimeSelfValidationFromRunIdentity` drives `report_finding` and `critique_finding` in ONE context labelled `"work#1 · #42"`, with the ToolSet pool worker deliberately set to `"work#1"`. It asserts `found_by == label`, the critique is refused as self-validation, state stays `candidate`, exactly one violation event, and zero planted review rows. If the two identity schemes diverged, the guard would not fire and the test would fail - it cannot pass by coincidence. Non-vacuous.
- **R2 - genuinely fixed.** `db.ReviewRefMarker = "review:"` is shared by the Go guard (`db.HasReviewRef`, digit-boundary check) and the SQL predicate (`(^|[^0-9])review:<id>([^0-9]|$)`). `TestReviewRefCitationBoundary` is green: `CVE-2021-1234` no longer satisfies id 1234 and a longer id cannot satisfy a shorter one.
- R3 accepted under single-operator scope (per REVIEW.md); not re-litigated.

## 5. D-008 baseline-failure accounting (unchanged)

`fullsuite.exit = 1`. Failures are `agent` (Windows symlink privilege; WebFetch target-gate `TARGET_APPROVAL_PENDING`), `evidence` (temp-dir "Access is denied"), `guard` (target-gate hook waiting), `server` (nil `loginLimiter` panic at `auth.go:416`). All failing test files and their production code exist at base `9cca74e` and appear nowhere in the 016 diff; 016's only agent change is the `findingWorker` identity fix, unrelated to WebFetch or scan ingest. No full-suite failure is attributable to 016. The exact-anchored targeted suites are the correct signal and are green.

## 6. Scope check (unchanged)

- No out-of-tree changes: `git status --porcelain` shows only `db/`, `server/`, `agent/`, `intercept/`, `specs/016-agent-squad/`. No `web/`, `desktop/`, other worktree, or main-tree paths touched.
- No finding-state bypass flag; violations are first-class `violation` events.
- No role prompt text in Go: `db/roles.go` stores `prompt_key` only; `agent/promptcatalog.go` unchanged.
- Single lifecycle writer confirmed (section 3).

## 7. Re-gate record

Timestamp: 2026-11-19 20:03:54 +02:00. Read-only re-gate; no code edited, no commit.

Fresh evidence consumed:
- `verify/build3.exit` (BUILD3_EXIT=0); `build3.out` not present (go build is silent on success), independently confirmed via `go build ./...` = 0.
- `verify/db3.out` + `verify/db3.exit` (DB3_EXIT=0, 10.365s): exact-name db suite, incl. `TestReviewWritesValidatedBy`, `TestCoverageSummaryExactTotals`, `TestDelegateResultIncludesAttachedEvidence` is server-side (below).
- `verify/server3.out` + `verify/server3.exit` (SERVER3_EXIT=0, 19.182s): exact-name server suite, incl. `TestDelegateResultIncludesAttachedEvidence`, `TestSquadThreeRolesManifestMatch`, `TestCriticToolListHasNoExploitationTools`.
- `verify/targeted3.out` (broad regex) is NOT used as the signal: it pulled two unrelated environmental tests by substring; the exact-anchored db3/server3 runs supersede it.
- Independent narrow confirmation (this gate): on fresh DB `virusai_qa5`, the five fix tests were re-run with -v and all reported --- PASS (db: TestReviewWritesValidatedBy, TestCoverageSummaryExactTotals, 2.749s; server: TestDelegateResultIncludesAttachedEvidence, TestSquadThreeRolesManifestMatch, TestCriticToolListHasNoExploitationTools, 4.865s; both exit 0).

Blocker close-out:
- FR-012: previously the delegate `evidence` field was always empty (schema mismatch). Fixed at `server/delegate.go:485-507` and covered by `TestDelegateResultIncludesAttachedEvidence`. Verified in code and green in server3.
- FR-008: previously `validated_by` was never written. Fixed at `db/finding_reviews.go:111-119` + `server/review_tools.go:136` and covered by `TestReviewWritesValidatedBy`. Verified in code and green in db3.

## 8. Final decision

**SHIP.** Both NO-SHIP blockers are genuinely fixed in code and covered by new green tests; every named gate (G-build, G-run, G-auth, G-scope, G-evidence, G-ship) is green, all four invariants hold, and R1/R2 remain non-coincidentally verified. All FRs are PASS except FR-010 (PARTIAL), and all SCs are PASS except SC-005 (PARTIAL); both partials are honest residuals with no red gate: FR-010's `AddToolFinding` helper is provided but unbound in production, and SC-005 is proven at manifest level rather than by a captured tool-call log. G-ship remains tool/DB-layer only with the live engine run still owed. None of these is a named-gate failure; shipping with these residuals documented is appropriate.

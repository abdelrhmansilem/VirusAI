# QA - phase 014 Platform Control Plane

---
owner: qa
created: 2026-11-19
date: 2026-11-19
updated: 2026-11-19
status: signed
verdict: HOLD
decision: DO NOT SHIP - G-ship blocked (no packaged-desktop / SC-002 proof)
baseline: 1a31098 (HEAD observed 84074a1+; deltas recorded in RUN-LOG)
canonical_output: specs/014-platform-control-plane/QA.md (signed by qa reviewer; chief cannot edit target source)
source_draft: D:/skills/agency/engagements/014-platform-control-plane/QA.md
---

## Verdict

Phase 014 is **implemented and unit/PG-verified**, but **not shippable**. Five gates are green or partial with captured output; `G-ship` is blocked because no packaged Electron run, scripted login (SC-002), or live CDP/screenshot proof exists. Full-suite `go test ./...` is red for reasons outside 014 (see Coverage limits). Per agency G5, a red gate blocks the line: **no ship claim is made while G-ship is red**.

## Independent re-run (qa, this review)

Re-run fresh with the exact env supplied by chief. Password was read from the local git-ignored file into `$env:VIRUSAI_PG_DSN` and was **never printed**.

| # | Command | Exit code |
|---|---|---|
| 1 | `& $go build ./...` | `BUILD_EXIT=0` |
| 2 | `& $go test ./server/... -run 'TestBrowser\|TestIDE\|TestProxy\|TestToolAudit\|TestBridge\|TestTerm\|TestFSTools' -count=1` | `TARGETED_EXIT=0` (ok server 5.165s; ok tools_proxy 0.158s; all other 014 subpackages `[no test files]`) |
| 3 | `& $go test ./server/ -run 'TestActivityCoverage100PercentPG\|TestProxyOutOfScopeZeroRowsPG' -count=1` (DB-backed) | `DB_EXIT=0` (ok server 4.738s) |

These three exit codes independently corroborate G-build (Go half), G-run (targeted half) and the two live-PG assertions behind G-evidence and G-scope. Desktop `tsc --noEmit` was **not** re-run by qa; its exit 0 is taken from the captured output in `verify/G-build.md` and five family reports (T04, T05, T08, TINT, T09), all of which recorded `TSC_EXIT=0`.

## Gate status

| Gate | Status | Evidence |
|---|---|---|
| G-build | green | `go build ./...` exit 0 (re-run: `BUILD_EXIT=0`); desktop `tsc --noEmit -p tsconfig.json` exit 0 (captured) - `verify/G-build.md` |
| G-run | partial | targeted suites green (re-run: `TARGETED_EXIT=0`); full suite red out-of-scope - `verify/G-run.md`, `verify/full-suite-2026-11-19.txt` |
| G-auth | green | 4 reject cases + second socket + token mode/deletion + token-never-logged, Go to TS E2E - `verify/G-auth.md` |
| G-scope | green | `TestProxyOutOfScopeZeroRowsPG` PASS on live PG, 0 sends / 0 capture rows; same code for browser - `verify/G-scope.md` (re-run: `DB_EXIT=0`) |
| G-evidence | green | `TestActivityCoverage100PercentPG`: 100.0% (5 rows / 5 calls), actor=model on live PG - `verify/G-evidence.md` (re-run: `DB_EXIT=0`) |
| G-ship | blocked | no packaged desktop, no SC-002, no live CDP/screenshot - `verify/G-ship.md` |

## FR coverage

| FR | Status | Evidence / gap |
|---|---|---|
| FR-001 root via workspaceRootFor | partial | `workspace_root.go` + SC-001 test. **Gap GAP-ROOT-1:** `server/workspace.go` still uses old `wsResolve` for existing `/api/workspace/*`; owner 015. |
| FR-002 fs_* escape refusal | green | 6 tools x 9 escape payloads refused (`work/P01-T01-T07-report.md`) |
| FR-003 Bash cwd | green | `TestBashCwdDecorator` + sentinel test |
| FR-004 browser_* live WebContentsView via bridge | partial | 12 ops implemented + headless dispatch tests; **no live CDP run** (G-ship) |
| FR-005 navigate gated + activity | partial | unit proof: 0 ops on block, same code as proxy; **no live target run** |
| FR-006 term_* | green | 5 tools, shared PTY manager, pane byte-compatible (`work/T02-report.md`) |
| FR-007 proxy_* reuses one gate | green | `intercept.GateRenderedURL` + `PinnedDialer`, zero-row PG proof |
| FR-008 attribution | green | `X-VirusAI-Actor/Tool/Task` on stored exchange + activity row |
| FR-009 ide_* | partial | code + 5 unit tests; **no live renderer consumption** |
| FR-010 one activity row per call | green | 100% PG coverage test + per-family audit tests |
| FR-011 per-agent bindings | green | `TestPlatform014` manifest, denied family absent (SC-006) |
| FR-012 typed desktop_unavailable | green | all 12 browser tools + IDE headless error path |
| FR-013 per-tool call budget | green | `DefaultPerToolBudget=32` active in all five families, 7 tests. Step-failure is satisfied by existing design: a step is an `activity` row, and the budget trip writes exactly one row with `is_error=true` and `error_code=TOOL_BUDGET_EXCEEDED` (verified in `server/toolaudit/toolaudit.go` and `server/tool_budget_test.go`); no new host hook is needed (`work/FR013-step-status.md`). `OnBudgetExceeded` remains an optional extra-logging seam. |
| FR-014 headless/e2e seam | green | `server/tools_browser/headless.go` provides a concrete `HeadlessCaller` over a local CDP page websocket; `server/browser_headless_test.go` has 6 tests against an in-process fake CDP server (no GUI/Chrome binary). All 12 tools run via `CallerFunc(hl.Call)` and real CDP methods were observed (`work/FR014-report.md`). **Limit:** `tabs` create/close/select return typed `unsupported_op` (adapter is bound to one page target); `tabs list` is supported. Re-run: `BUILD_EXIT=0`, `HEADLESS_EXIT=0`. |

## SC coverage

| SC | Status | Evidence / gap |
|---|---|---|
| SC-001 sentinel same absolute path | green | `TestFSToolsSentinelSamePath` |
| SC-002 scripted login via browser_* + screenshot | **blocked** | needs packaged desktop; `verify/G-ship.md` lists manual steps |
| SC-003 replay one-field diff | green | `TestProxyReplayOneHeaderDiff` |
| SC-004 100% activity coverage | green | `TestActivityCoverage100PercentPG` (scripted 5-call sequence) |
| SC-005 same out-of-scope code + zero rows | green | browser + proxy + PG rule-block proofs |
| SC-006 denied family absent from manifest | green | `agent/toolcatalog_binding_test.go` |

## Four invariants (PLAN-2026-11-19 section 4)

| Invariant | Status for 014 | Basis |
|---|---|---|
| 1. One root | **OPEN - owned by 015 (GAP-ROOT-1)** | New fs_*/term_*/ide_* resolve via `workspaceRootFor`, but legacy `/api/workspace/*` still uses old `wsResolve` in `server/workspace.go`. No second resolver was introduced by 014; the invariant is not fully satisfied at the phase boundary and is handed to 015. Coverage limit, not a 014 regression. |
| 2. One gate | Satisfied for 014 | proxy/browser share `intercept.GateRenderedURL`; `PinnedDialer`/`RedirectCheck` re-gate at dial. `term_run`, `proxy_send`, `proxy_replay`, `browser_navigate` classified as gate-scanned and proven armed (`work/GAP-BUILD-1-report.md`); zero-row PG proof (`verify/G-scope.md`). |
| 3. One auditor | Satisfied with stated limit | All five families wrapped via `toolaudit.Wrap`; live-PG `TestActivityCoverage100PercentPG` reports 100.0% over a scripted `fs_*` sequence (`verify/G-evidence.md`). Limit: scripted sequence, `fs_*` family only. |
| 4. Finder is not validator | **N/A to a code phase** | This invariant is enforced by the finding state machine (phase 016), not by 014 tool code. Recorded as not-applicable / not tested here - not claimed as passed. |

## P1 scenarios

- **US1 (agent works in project folder):** passes on a clean data dir at unit level (SC-001, escape matrix). Live agent-loop not run.
- **US2 (agent drives browser):** implemented; **not proven on a packaged desktop** - blocker for ship.
- **US3 (agent controls proxy):** passes at unit + live-PG level (SC-003, SC-005).

## Coverage limits (explicit)

1. No packaged Electron run, no live CDP `debugger.attach('1.3')` round-trip, no real ring buffer or screenshot bytes, no SC-002 login.
2. Full `go test ./...` RED (exit 1) with live PG. Failing packages: `agent` (Windows symlink privilege in scan tests; WebFetch dialer/redirect approvals), `db` (migration tests expect versions 1 to 4 but `0009_context_system.sql` exists), `evidence` (Access is denied on blob sync), `guard` (approval-hook timeouts), `server` (`TestAuthInitFailsClosedWhenDataSourceUnavailable` nil `loginLimiter`). **Zero `--- FAIL:` lines name a 014 tool.** None of these files are owned by phase 014.
3. Activity coverage is measured on a scripted wrapped-call sequence, not a full planner/worker LLM run; the PG count test exercises the `fs_*` family only.
4. `GAP-ROOT-1` (old `wsResolve`) and step-level budget failure marking are open integration items owned outside this phase.
5. `-race` cannot build on this host (`cc1.exe: 64-bit mode not compiled in`); the budget counter is mutex-protected and its concurrency test passed without `-race`.

## Reviewer note (qa)

**HOLD is justified.** G-ship is a red gate - SC-002 and the packaged-desktop/CDP proof simply do not exist in the evidence set (`verify/G-ship.md` records no captured output). Per G5 a red gate blocks the line regardless of the other five gates; shipping on the current evidence would be a false claim.

I verified the claim that no `--- FAIL:` line names a 014 tool myself by grepping `verify/full-suite-2026-11-19.txt`: 27 FAIL lines, all in `agent`, `db`, `evidence`, `guard` and `server` packages, none naming a 014 tool or family (`fs_`, `term_`, `proxy_`, `browser_`, `ide_`, `Bridge`, `ToolAudit`, `Workspace`, `Sentinel`, `TargetGate014`). Precision note: two guard-package test names contain the substrings `Proxy` (`TestProxySetAfterApprovalNeitherBlocksNorAsks`) and `TargetGate` (`TestTargetGateThroughHook`); both are approval-hook timeout tests in `guard/target_gate_test.go` (the hook is still waiting), not 014 tool families, so the claim holds under exact tool-name reading. This remains an out-of-scope coverage limit, **not** a 014 pass.

Every green/partial claim is backed by captured output in the cited `verify/` note or family report; no evidence gap makes a partial claim false, so no gate is downgraded below the draft status. No finding was rewritten - this is a code phase, not a vulnerability report. No secrets, tokens or third-party PII appear in this QA; the PG password was used only in-memory and never printed. Internal paths are confined to the agency evidence files, not customer-facing text.

Follow-up (qa, 2026-11-19): re-verified the two evidence updates - FR-014 is now green via the concrete local CDP headless adapter (tabs create/close/select remain typed `unsupported_op`) and FR-013 step-failure is satisfied by the existing `is_error` activity row (no new hook); re-ran `go build ./...` and `go test ./server/... -run 'TestBrowser|TestHeadless' -count=1` with `BUILD_EXIT=0` / `HEADLESS_EXIT=0`. The step-level-budget clause in coverage limit 4 is superseded by this FR-013 resolution (GAP-ROOT-1 remains open). Verdict unchanged: HOLD, because G-ship is still blocked.

## Steps required to lift HOLD to ship

1. Package the desktop build with the 014 wiring (`connectDesktopBridge` + `registerBrowserOps` in `index.ts`).
2. Run SC-002 on a local test page: agent logs in using only `browser_*`; screenshot proves the post-login page; the request appears in the proxy.
3. Confirm the operator sees the same browser tab and PTY session; capture the screenshot and session ids.
4. Re-run `go build ./...`, desktop `tsc --noEmit`, and the targeted 014 suites on the packaged tree; append output to `verify/G-ship.md`.
5. Re-pin evidence to the final HEAD and update `RUN-LOG.md` / `DECISIONS.md`.

## Sign-off

QA reviewer: qa (signed)   Date: 2026-11-19   Verdict: **HOLD**

Reviewer statement: HOLD is justified given G-ship is blocked. SHIP requires G-ship green first (steps 1 to 5 above) plus closure of GAP-ROOT-1 by 015 and re-pinned evidence; no ship claim is made on the current evidence.

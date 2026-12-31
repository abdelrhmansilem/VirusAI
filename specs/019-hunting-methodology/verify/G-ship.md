# G-ship — 019 hunting methodology

Date: 2026-12-31 | Base: `main` at `f0e0ad6`

What this file proves, and what it deliberately does not.

| Claim | Where it lives | What verifies it | Verdict |
|---|---|---|---|
| The methodology's gates are in the shipped tree, not on a branch | `agent/hunting_workflow.go`, `agent/scan_modes.go`, `server/threat_model_tools.go`, `traffic/scope_matrix_test.go` | all four are on `main` at the base above, and `G-chain.md` / `G-scope.md` run them | PASS |
| The threat model is readable by an operator, not only by a hunter | `server/threat_model_api.go`, `web/src/app/(main)/function/tasks/detail/_tabs/threat-model-tab.tsx` | PR #218 and #219, both merged; the tab was rendered and inspected | PASS |
| The coverage ledger is visible as a list, not only as a graph | `web/src/app/(main)/function/tasks/detail/_tabs/coverage-tab.tsx` | PR #232; rendered and inspected in demo mode | PASS (visual, demo data) |
| A packaged build ships this | — | **not proven**: no installer was built or run for this spec | NOT VERIFIED (open question 1) |
| The browser pane attributes its own traffic | `traffic/attribution.go` (engine half, #226) | engine: `TestAttributionChallengeEndToEnd`; desktop: **still only in PR #42** | NOT VERIFIED (open question 2) |

## Open questions

1. **Nothing here was exercised on a packaged build.** Every claim above is a source-tree claim, checked by tests or by a rendered page. The 023 checklist is the place where an issue closes only after a packaged run, and none of these have had one.
2. **The desktop half of the 407 challenge is not on main.** `traffic/attribution.go` asks; `desktop/src/main/proxy-auth.ts` (in #42) is what answers. Until that lands, a browser pane that does not answer the challenge ends un-attributed and denied, quietly.
3. **The two pages were inspected against demo data, not a live engine.** Both were rendered from the production build in mock mode; neither has been driven by a real run with real findings and real ledger rows.

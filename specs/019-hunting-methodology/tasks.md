# Tasks: Hunting Methodology

**Input**: `spec.md`, `plan.md` | **Created**: 2026-11-22 | **Status**: ready, not started

## Phase 1: Data and modes

- [ ] T001 Create `db/migrations/0011_threat_models.sql` with threat_models, threat_model_amendments, run_notes, run_todos.
- [ ] T002 Add `db/threat_model.go` with model/amendment/note/todo store methods.
- [ ] T003 Add `agent/scan_modes.go` with quick, standard, deep, diff definitions: phases, time box, classes, skip list.
- [ ] T004 Test `TestModeValidation`, `TestDiffRequiresHistory`, `TestModelStoreRoundTrip`.

## Phase 2: Threat model tools (US1)

- [ ] T005 Implement `get_threat_model` returning body plus amendments and a named not_found result.
- [ ] T006 Implement `save_threat_model` with required sections and target-key normalisation through workspaceRootFor.
- [ ] T007 Implement `amend_threat_model` append-only with agent attribution.
- [ ] T008 Implement `hunterPrompt` interpolation of model body, amendments, mode and single job.
- [ ] T009 Implement `finish_scan` model check: refuse while amendments are unfolded, allow explicit acceptance reason.
- [ ] T010 Tests `TestAmendDoesNotOverwrite`, `TestHunterSpawnRequiresModel`, `TestFoldAmendments`.

## Phase 3: Chain enforcement (US3)

- [x] T011 Implement `agent/hunting_workflow.go` with discovery -> validation -> reporting capability checks. Three stages, one capability each: `StageDiscovery`->`db.CapabilityFind`, `StageValidation`->`db.CapabilityValidate`, `StageReporting`->`db.CapabilityReport` (`agent/hunting_workflow.go`, `stageCapability`). The call-time gate is `RequireStageForTool`, wired at the two write paths that file a finding: `agent/tools.go:1491` (`report_finding`) and `agent/tools.go:2433` (`add_finding`); every other chain tool is decided by the role manifest's tool list (`server/role_manifest.go`, `capabilityGatedTools` and `findGatedTools`), which is the first line. Tests: `TestStageCapabilities`, `TestFinderCannotFile`, `TestRecordCoverageIsOpenToFinderOrReviewer`, `TestStageMapExcludesToolsWithOtherRules` and `TestStageGateAgreesWithSeedRoles` in `agent/hunting_workflow_test.go`; `TestStageMapMatchesManifest` in `server/hunting_stage_manifest_test.go`.
  **Corrected 2026-12-31 (this PR).** The tool-to-stage map claimed a rule for four tools the manifest does not have, so the second line contradicted the first: `attach_evidence` was a validation step while `doAttachEvidence` opens it to any role that can see the finding (`server/review_tools.go`), `list_coverage`/`update_coverage` were discovery steps while the manifest grants them through the hunting family (a manager carries them), and `record_coverage` was a finder's step while `manifestAllows` opens it to a finder or a reviewer (plan.md section 6). Nothing had broken only because the gate is wired to two tools. The map now holds the six tools whose access the manifest states as a capability rule, `record_coverage` carries the find-or-validate rule, and the four others are named in the comment with their real rule. `TestStageMapMatchesManifest` fails the build if the two maps disagree again - checked by running it against the previous map, which fails.
- [x] T012 Refuse `report_finding` from any agent without `report` capability; write a violation event. `RequireStageForTool` is called from the tool at `agent/tools.go:1489`, refuses by stage capability (`agent/hunting_workflow.go:112`) and records the attempt (`agent/hunting_workflow.go:122`); `TestFinderCannotFile` and `TestRecordHuntViolation`. Verified in `verify/G-chain.md`.
- [x] T013 Require validation row with PoC artifact and clean-session replay before reporter can file. `TestReporterNeedsReplay` (`db/finding_artifacts_test.go`) drives the lifecycle and refuses a replay without a PoC. Verified in `verify/G-chain.md`.
- [ ] T014 Bind deterministic tool findings to the same candidate path (shared with 016 FR-010 and 021 importer). **Not built (2026-12-31): no test and no function.** A deterministic tool finding has no code path that puts it on the candidate ledger: there is no `TestToolFindingEntersCandidate` and no function to point at, which is why this stays unticked and why the claim is absent from `verify/G-chain.md` rather than assumed. The ledger itself exists (`db/ledger.go`), so what is missing is the join from a tool-produced finding to it.
- [x] T015 Tests `TestFinderCannotFile`, `TestReporterNeedsReplay`, `TestToolFindingEntersCandidate`. The first two exist and pass (`agent/hunting_workflow_test.go`, `db/finding_artifacts_test.go`); `TestToolFindingEntersCandidate` does not exist because T014 is not built - recorded as open question 2 in `verify/G-chain.md`.

## Phase 4: Coverage and small tools (US4, US5)

- [ ] T016 Implement `list_coverage`, `update_coverage` over the existing ledger with update-in-place semantics.
- [ ] T017 Implement finish reconciliation of `needs_follow_up` rows with explicit acceptance reasons.
- [ ] T018 Implement notes tools with attributed edits and run scope.
- [ ] T019 Implement todo tools with owner, state and target surface.
- [ ] T020 Implement private `think` tool.
- [ ] T021 Implement web search through the existing egress controller with an audit row.
  **Deliberately not built (2026-12-30).** The plumbing exists and the tool does
  not: `egress.New`/`egress.Do` give a governed request path, `db.Config` carries a
  per-agent `web_search` flag and a global master switch, and the comment on
  `SetAgentWebSearch` refers to a backend/key configuration that has no fields
  behind it. There is no `web_search` tool in `server/` or `agent/`, and the
  browser package (`server/tools_browser`) registers browser tools only.
  Building it needs a search backend and a key, which is a paid subscription the
  owner is not carrying right now. Scraping a public results page was considered
  and rejected: it puts his account behind someone else's terms for a feature he
  is not paying for. Until a backend is chosen, the flag and the switch read as a
  capability the product does not have - treat them as plumbing, not a feature.
- [ ] T022 Tests `TestNoDuplicateCoverage`, `TestFinishBlockedByFollowUp`, `TestNoteAttribution`, `TestWebSearchAudited`.

## Phase 5: Prompt port and gates

- [x] T023 Root directive, vulnerability focus, multi-agent rules and scan-mode text - written as an **equivalent, not a port**. Strix's prompt text is not in this repository, and copying another product's prompt into it would be a licensing question on top of an availability question, so `agent/root_directive.go` states the same four things against our own mechanism: the authorization boundary, what counts as a finding here (a demonstrated outcome, with the count and the denominator), how root shares work with the hunters it spawns (one job each, amendments instead of repetition, check the coverage ledger before assigning), and the mode's phases, box and skips generated from `scanPlans` so the text cannot drift from the engine. `RootSystemPrompt` appends it after the editable body, the same way the hunter and traffic blocks are appended, so a prompt edit cannot drop it. No NOTICE line is owed for prompts, because no Strix prompt text was copied; if the Strix engine is ever bundled (021), the attribution belongs there.
- [x] T024 Remove Strix's "2000+ steps / never give up" wording; replace with budget-bounded persistence and pivot guidance. No built-in prompt carried that wording, so this is a guard rather than a rewrite: `agent/prompt_persistence_test.go` fails the build if any prompt gains "never give up", "2000+ steps", "until you succeed" or their variants, and pins the other half of FR-020 - the hunter block states its time box from the scan-mode data and bounds the work to a single job.
- [x] T024b Assert rendered prompt size stays under the configured prompt budget for every role and mode. The budget is `agent.DefaultPromptBudgetTokens = 16000`, overridable at runtime with `VIRUSAI_PROMPT_BUDGET_TOKENS`; `EstimateTokens` is four characters per token, deliberately not a tokenizer so the budget does not depend on which model is configured. Measured on 2026-12-30: the heaviest role is the pentest agent at about 9,370 tokens (body plus a worker-sized tool set plus the hunter block), the worker and mainagent about 8,200, the planner about 7,900 - so 16,000 leaves roughly 6,700 tokens of room for legitimate growth and still trips on a prompt that doubles. `TestPromptBudgetHoldsForEveryRole` fails with the offending role and its measured size; the override is covered by `TestPromptBudgetIsOverridable`.
- [x] T025 Both halves. Threat model: `web/src/app/(main)/function/tasks/detail/_tabs/threat-model-tab.tsx` (#219), reading `GET /api/tasks/{id}/threat-models`. Coverage: `web/src/app/(main)/function/tasks/detail/_tabs/coverage-tab.tsx`, the Coverage ledger tab, a list of the rows the ledger holds with their outcomes, the open items, and the completeness caveat. Path note: this line named `web/src/pages/*.tsx`; the app is Next.js App Router with no `src/pages`, and both views belong to a task, so they are tabs where the task is. The coverage view takes the ledger as the source of truth: it shows the rows and the counts the endpoint returns, computes no coverage of its own, and an entry with no outcome is shown as a dash, not as a verdict. The store cannot produce such a row - `normalizeCoverageEntry` refuses anything that is not one of the five outcomes, empty included (`db/coverage_ledger.go`, `ValidCoverageOutcome`), and the column is NOT NULL with a CHECK over the same five (`db/schema.sql:1602-1603`) - so that branch covers a malformed payload only, and it does not invent a state the ledger does not have.
- [ ] T026 Write `verify/G-*.md` and run the critic gate on the chain-enforcement claims.

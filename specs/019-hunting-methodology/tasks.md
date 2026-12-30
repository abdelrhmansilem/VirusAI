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

- [ ] T011 Implement `agent/hunting_workflow.go` with discovery -> validation -> reporting capability checks.
- [ ] T012 Refuse `report_finding` from any agent without `report` capability; write a violation event.
- [ ] T013 Require validation row with PoC artifact and clean-session replay before reporter can file.
- [ ] T014 Bind deterministic tool findings to the same candidate path (shared with 016 FR-010 and 021 importer).
- [ ] T015 Tests `TestFinderCannotFile`, `TestReporterNeedsReplay`, `TestToolFindingEntersCandidate`.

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

- [ ] T023 Port root directive, vulnerability focus, multi-agent rules and scan-mode text; add Apache-2.0 notice to NOTICE.
- [x] T024 Remove Strix's "2000+ steps / never give up" wording; replace with budget-bounded persistence and pivot guidance. No built-in prompt carried that wording, so this is a guard rather than a rewrite: `agent/prompt_persistence_test.go` fails the build if any prompt gains "never give up", "2000+ steps", "until you succeed" or their variants, and pins the other half of FR-020 - the hunter block states its time box from the scan-mode data and bounds the work to a single job.
- [ ] T024b Assert rendered prompt size stays under the configured prompt budget for every role and mode.
- [ ] T025 Add `web/src/pages/ThreatModel.tsx` and `web/src/pages/Coverage.tsx` plus routes.
- [ ] T026 Write `verify/G-*.md` and run the critic gate on the chain-enforcement claims.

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
- [ ] T022 Tests `TestNoDuplicateCoverage`, `TestFinishBlockedByFollowUp`, `TestNoteAttribution`, `TestWebSearchAudited`.

## Phase 5: Prompt port and gates

- [x] T023 Root directive, vulnerability focus, multi-agent rules and scan-mode text - written as an **equivalent, not a port**. Strix's prompt text is not in this repository, and copying another product's prompt into it would be a licensing question on top of an availability question, so `agent/root_directive.go` states the same four things against our own mechanism: the authorization boundary, what counts as a finding here (a demonstrated outcome, with the count and the denominator), how root shares work with the hunters it spawns (one job each, amendments instead of repetition, check the coverage ledger before assigning), and the mode's phases, box and skips generated from `scanPlans` so the text cannot drift from the engine. `RootSystemPrompt` appends it after the editable body, the same way the hunter and traffic blocks are appended, so a prompt edit cannot drop it. No NOTICE line is owed for prompts, because no Strix prompt text was copied; if the Strix engine is ever bundled (021), the attribution belongs there.
- [ ] T024 Remove Strix's "2000+ steps / never give up" wording; replace with budget-bounded persistence and pivot guidance.
- [ ] T024b Assert rendered prompt size stays under the configured prompt budget for every role and mode.
- [ ] T025 Add `web/src/pages/ThreatModel.tsx` and `web/src/pages/Coverage.tsx` plus routes.
- [ ] T026 Write `verify/G-*.md` and run the critic gate on the chain-enforcement claims.

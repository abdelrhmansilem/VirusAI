# Tasks: Headless Runs and CI

**Input**: `spec.md`, `plan.md` | **Created**: 2026-11-22 | **Status**: ready, not started

## Phase 1: Scope and runner (US1, US3)

- [x] T001 Add `internal/headless/scope.go` with scope file parser and exclusions.
- [x] T002 Add refusal path for missing or malformed scope with exit code 3.
- [x] T003 Add `internal/headless/runner.go` calling the existing engine entry point only.
- [x] T004 Add required budget, timeout and provider preflight; reject text-only profiles.
- [x] T005 Test `TestMissingScope`, `TestOutOfScopeRefused`, `TestNoBypassFlag`, `TestTextOnlyProfileRejected`.

## Phase 2: Output and artifacts (US1)

- [x] T006 Add `internal/headless/output.go` with JSON lines for non-TTY and human summary on stderr.
- [x] T007 Implement exit codes 0, 1, 2 and the incomplete-coverage check.
- [x] T008 Call 020 exporter with a caller-supplied run directory.
- [x] T009 Write run.json status, budget and analysed targets.
- [x] T010 Test `TestExitClean`, `TestExitFindings`, `TestExitError`, `TestExitIncomplete`, `TestArtifactSet`.

## Phase 3: CI (US2)

- [ ] T011 Add `.github/workflows/virusai-scan.yml` with full checkout, budget and artifact upload. Blocked: `.github/workflows/virusai-scan.yml` is not in the tree. The token used here cannot push workflow files (missing `workflow` scope). Unticked 31 Dec 2026 so the list reflects the tree.
- [ ] T012 Add diff mode invocation using 019. Blocked: `.github/workflows/virusai-scan.yml` is not in the tree. The token used here cannot push workflow files (missing `workflow` scope). Unticked 31 Dec 2026 so the list reflects the tree.
- [x] T013 Add shallow-clone refusal path and fixture test.
- [x] T014 Add `docs/headless-ci.md` with exit codes and the meaning of exit 0.
- [x] T015 Write `verify/G-*.md` and run the critic gate on the no-bypass-flag claim.

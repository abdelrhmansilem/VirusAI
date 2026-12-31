# Feature Specification: Headless Runs and CI Scanning

**Feature Branch**: `022-headless-ci`
**Created**: 2026-11-22
**Status**: In progress (2026-12-31). 13 of 15 tasks ticked: the scope parser and its refusal path, the runner over the existing engine entry point, diff mode, the shallow-clone refusal and the exit-code contract in `docs/headless-ci.md` (`internal/headless/`). T011 and T012 are unticked: `.github/workflows/virusai-scan.yml` is not in the tree and the token here cannot push workflow files, so no workflow job runs the runner - it is exercised by its tests, not by CI.
**Input**: Port Strix's non-interactive run contract and PR gating to VirusAI.

## Why this phase exists

Strix's headless mode is one flag and three exit codes: 0 clean, 1 fatal error, 2 findings found. That makes it usable in CI. VirusAI has no one-shot path: a run is an interactive task in the desktop app. Adding a headless entry point at the end of the integration makes the whole suite usable from a pipeline without changing the product surface.

This phase depends on 020's exporters and 019's diff mode. It must not create a second way to run a hunt; it selects the same engine with a non-interactive front end.

## Scope

In scope:

- A CLI subcommand or engine flag for one-shot runs against a declared scope file.
- A non-interactive provider selection and budget/timeout requirement.
- Deterministic artifact output using 020's exporters.
- Exit codes 0, 1, 2 plus a distinct refusal code for missing scope.
- JSON status to stdout when not attached to a terminal.
- A GitHub Action that runs the CLI on pull requests using diff mode.
- An explicit statement that exit 0 means "no findings in what was analyzed", with run.json budget check.

Out of scope:

- Scheduling, remote runners, multi-machine operation.
- A new report format.
- Auto-submission to any bug bounty platform.
- Using the external Strix engine from 021 in CI by default.

## User Scenarios and Testing

### User Story 1 - One command, one run (Priority: P1)

An operator runs the CLI with a scope file, a target and a budget. The engine starts, runs the same native squad, writes artifacts and exits with a code that a pipeline can use.

Why: without this, every CI integration is a wrapper around the desktop UI.

Independent test: run against a local lab target with a stub provider; assert artifacts exist, stdout is valid JSON, and the exit code matches the outcome.

Acceptance scenarios:

1. Given no scope file, when the command runs, then it exits with the scope-refusal code and names the requirement.
2. Given a scope file and target, when the run completes with no findings, then exit code is 0 and run.json records what was analyzed.
3. Given at least one validated finding, when the run completes, then exit code is 2.
4. Given a provider error, when the run aborts, then exit code is 1 and the error is in run.json.
5. Given stdout is not a terminal, when the run progresses, then output is JSON lines and no prompt is emitted.

### User Story 2 - CI gates on pull requests (Priority: P2)

A GitHub Action checks out full history, runs the CLI in diff mode with a budget, and uploads the artifacts. The job fails when findings exist or when the run did not complete within budget.

Why: a green job that actually ran out of budget is a false clean result.

Independent test: run the action against a fixture repo with one known finding and assert the job fails with exit 2; run against a clean fixture and assert exit 0 with run.json showing budget remaining.

Acceptance scenarios:

1. Given a pull request with full history, when the action runs, then diff mode restricts white-box work to changed files.
2. Given shallow history, when diff mode starts, then it refuses rather than scanning everything.
3. Given a run that exhausted its budget, when it completes, then the CLI exits 3 and the action fails with an `incomplete_coverage` reason.
4. Given exit 2, when the action completes, then artifacts are uploaded and the finding count is in the job summary.

### User Story 3 - No new authority (Priority: P1)

The headless run uses the same scope gate, role capabilities, finding gates and evidence rules as an interactive run. A CLI flag cannot widen scope or skip validation.

Why: a second execution path is the classic way to bypass a product invariant.

Acceptance scenarios:

1. Given an out-of-scope target, when the CLI starts, then it refuses before any request.
2. Given a CLI flag `--skip-validation`, then the flag is rejected as unknown.
3. Given a finding from the headless run, then it has the same triage events and proof rows as an interactive finding.

## Edge Cases

- Provider profile is text-only and cannot run tools: refuse before starting, with the profile name.
- Timeout mid-run: write partial artifacts, mark run.json `status=timeout`, exit 1.
- Stub provider in tests: deterministic output, no external network.
- An empty coverage ledger is not a clean run: a run that recorded nothing has not shown it examined anything, so it exits 3 and the report says so rather than reading as a clean scan. This is the case a provider that never answered leaves behind.
- Two concurrent CLI runs on the same data directory: refuse with a lock error.

## Requirements

### Functional Requirements

- FR-001: The CLI MUST require a scope file and a target list; missing scope returns a distinct refusal code.
- FR-002: The CLI MUST require a provider profile, a maximum budget and a timeout. No unlimited default.
- FR-003: Non-TTY output MUST be JSON lines with fields type, timestamp, run_id and data.
- FR-004: Exit codes MUST be 0 only for a run that finished, closed its coverage and found nothing; 1 for a run that did not finish (timeout or fatal error); 2 for a finished run with at least one validated finding; 3 for a finished run with no findings that did not close its coverage (gaps left open, or a budget that ran out); and a distinct code above these, 4, for a missing or unusable scope. No other condition may produce 0. Codes 1 and 2 keep the meaning they have in Strix's contract, so a wrapper written against it reads the same thing; 3 is the state that contract had no number for, and it exists because a run that analyzed half its scope is not a pass and a gate that reads only 0 must never be handed one.
- FR-005: Exit 0 MUST be reported as "no findings in what was analyzed" in the human summary and MUST include a budget check in run.json.
- FR-006: The CLI MUST call the same engine entry point as the desktop app; a separate hunt loop is a defect.
- FR-007: All 016/019/020 gates apply unchanged. No flag may disable scope, review or proof checks.
- FR-008: Artifacts MUST be exactly 020's export set, written to a caller-supplied run directory.
- FR-009: Diff mode MUST require full git history and MUST refuse on shallow clones.
- FR-010: A GitHub Action MUST be shipped with the repository, using full checkout, explicit budget and artifact upload.
- FR-011: The action MUST fail on any non-zero exit, and MUST upload artifacts whether or not the run passed.
- FR-012: Provider keys MUST come from the environment or the existing encrypted profile store and MUST NOT appear in logs.

### Key Entities

- Headless run: scope file, targets, profile, budget, timeout, status, exit reason.
- CI result: exit code, artifact path, finding count, coverage completeness.

## Success Criteria

- SC-001: A scripted lab run produces artifacts and the expected exit code for clean, findings and error cases.
- SC-002: Missing scope is refused before any engine work.
- SC-003: A finding from a headless run passes the same gates as an interactive finding.
- SC-004: The GitHub Action fails on findings and on incomplete coverage.
- SC-005: No flag exists that widens scope or skips validation.

## Assumptions

- 020 export set exists.
- 019 diff mode exists.
- The engine can run without the desktop shell, using the same data directory contract.

## Dependencies and gates

- Depends on: 019 (diff mode), 020 (exports and proof gates), 016 (roles).
- Gates: G-build, G-run (clean data dir), G-auth (scope refusal), G-scope (out-of-target matrix), G-evidence (artifacts), G-ship (action in a fixture repo).

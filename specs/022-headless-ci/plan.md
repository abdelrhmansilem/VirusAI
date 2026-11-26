# Implementation Plan: Headless Runs and CI

**Feature Branch**: `022-headless-ci` | **Spec**: `spec.md` | **Created**: 2026-11-22
**Status**: ready for implementation; blocked until 019 and 020 are closed.

## Technical Context

- Go CLI under `cmd/`; reuse the engine entry point used by the desktop shell.
- Scope file: YAML or JSON with in-scope roots and exclusions; parsed before the engine starts.
- Output: JSON lines to stdout in non-TTY; human summary to stderr.
- Exit codes: 0 clean, 1 error/incomplete, 2 findings, 3 missing scope.
- Artifacts: 020 exporter, caller-supplied directory.

## Port manifest

| Strix source | VirusAI target | Mode | Note |
|---|---|---|---|
| `interface/cli.py` -n behaviour | `cmd/virusai scan` | NATIVE | Same exit code contract |
| `interface/cli.py` scope handling | scope file parser | DESIGN | VirusAI's one-gate invariant is stricter |
| Strix README CI example | `.github/workflows/virusai-scan.yml` | PORT | Adapted to the CLI |
| `skills/scan_modes/diff.md` | 019 diff mode | PORT | Already done in 019 |

## Constitution check

- Principle I: no new install dependency for the desktop user. Green.
- Principle II: FR-006 and FR-007 keep one gate and no bypass flags. Green.
- Principle III: same evidence path. Green.
- Principles IV to VI: no new notices; keys from environment or encrypted store; no keys in logs. Green.

## Project structure

```
cmd/virusai/scan.go                      subcommand
internal/headless/scope.go               scope file parser
internal/headless/runner.go              engine selection and lifecycle
internal/headless/output.go              JSON lines and human summary
internal/headless/runner_test.go         exit code and artifact tests
.github/workflows/virusai-scan.yml       PR action
docs/headless-ci.md                      usage and exit code reference
```

## Implementation order

1. Scope file parser and refusal path. Test missing and malformed scope before any engine code.
2. Runner that selects the existing engine entry point with a non-interactive context. Assert no second hunt loop.
3. Budget, timeout and provider preflight; reject text-only profiles before starting.
4. Output: JSON lines and human summary; exit codes including incomplete coverage.
5. Artifacts through 020; run.json status and budget check.
6. GitHub Action with full checkout and diff mode; fixture tests.
7. Gates and evidence.

## Test plan

- Unit: scope parsing, exit mapping, JSON line schema, budget check.
- Integration: clean lab run, run with a known finding, provider error, timeout, shallow clone.
- Security: out-of-scope refusal, unknown bypass flag rejected, no key in logs.
- Regression: `go test ./...`.

## Risk mitigations

- False clean result: exit 0 includes a budget and coverage check in run.json; the action fails if either is incomplete.
- Duplicate loop: FR-006 forces reuse of the engine entry point; review this specifically in code review.
- Cost: budget and timeout are required, never optional.

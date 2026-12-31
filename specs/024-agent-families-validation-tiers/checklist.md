# Checklist - Agent Families & Validation Tiers

**Spec**: [spec.md](spec.md) | **Plan**: [plan.md](plan.md) | **Tasks**: [tasks.md](tasks.md)
**Rule**: a task is done only when its acceptance check ran and the result is linked here with an
evidence path. A test that did not run is not a pass.

## Baseline (T001)

Recorded on `main` at `7466d3c`, 2026-12-30 14:44 EET. Full record:
[evidence/024-T001-baseline.md](../../evidence/024-T001-baseline.md)

| Command | Exit | Result |
|---|---|---|
| `go build ./...` | 0 | every package builds |
| `go vet ./...` | 0 | no findings |
| `go test ./...` | 1 | 21 packages `ok`, `./db` fails: no PostgreSQL server binary here, `VIRUSAI_PG_DSN` unset |
| `tsc --noEmit` | not run | `web/node_modules` absent here; CI runs it |

DB-backed tests are CI's to run: the `go` job starts `postgres:16-alpine` and sets
`VIRUSAI_PG_DSN`. Locally those tests fail before any assertion, so they are reported as failed
or skipped, never as green.

## Gates (M7)

| Gate | Command | Evidence | State |
|---|---|---|---|
| G-build | `go build ./...`, `go vet ./...`, `go test ./...`, web `npm ci && npm run check && npm run build` | [024-T070-g-build.md](../../evidence/024-T070-g-build.md) | Done |
| G-run | isolated instance 8890/8891/8892 smoke, health 200 | [024-T071-g-run.md](../../evidence/024-T071-g-run.md) | Done |
| G-auth | role header cannot be widened by a model at run start | [024-g-auth.md](../../evidence/024-g-auth.md) | Done |
| G-scope | 4-case matrix + exact-endpoint + mutating opt-in | [024-T072-g-scope.md](../../evidence/024-T072-g-scope.md) | Done |
| G-evidence | evidence files for T010-T061 committed | [024-T073-g-evidence.md](../../evidence/024-T073-g-evidence.md) | Done |
| G-ship | critic + validator review, qa sign-off, scribe knowledge update | [024-g-ship.md](../../evidence/024-g-ship.md) | Done |

### G-ship claims

Six of six signed by the critic's independent review on `main` at `6440244`, with the
qa sign-off. One row per claim, with what proves it.

| # | Claim | Verdict | Evidence |
|---|---|---|---|
| 1 | No automated path to `approved` | signed | [024-T035-report-gate.md](../../evidence/024-T035-report-gate.md), [024-T030-tier-machine.md](../../evidence/024-T030-tier-machine.md) |
| 2 | Reporting requires the latest positive review | signed | [024-T035-report-gate.md](../../evidence/024-T035-report-gate.md), and the empty-tier hole closed in #215 |
| 3 | A negative tier does not move the lifecycle | signed | [024-T034-negative-paths.md](../../evidence/024-T034-negative-paths.md) |
| 4 | per-host 1, global 2, browser on the same counter | signed **as a default, not an invariant** - a stored `budgets.execution` row changes it at startup | [024-T042-parallelism.md](../../evidence/024-T042-parallelism.md), [024-T060-budget-settings.md](../../evidence/024-T060-budget-settings.md) |
| 5 | Batch 25 / 240s / 15s and two refusal reasons | signed | [024-T043-batch-budgets.md](../../evidence/024-T043-batch-budgets.md) |
| 6 | The order of the scope layers | signed **on the written trade-off** in [024-scope-before-resolve.md](../../evidence/024-scope-before-resolve.md) | [024-T072-g-scope.md](../../evidence/024-T072-g-scope.md), [024-scope-before-resolve.md](../../evidence/024-scope-before-resolve.md) |

Three claims broke in the path after their task was signed off: the **empty tier**
reaching `reported` (fixed in #215), the **laundering**, and the **auto row** (a review
row written automatically). The last two are recorded as the critic named them and
nothing more - this lane cannot point at their fix in the tree, and a line that cannot
be checked is worse than a missing one. The scope-asked-after-resolution and
guard-guidance fixes (#216) are recorded separately, not as part of those three. All of
it is in [024-g-ship.md](../../evidence/024-g-ship.md), as part of the record.

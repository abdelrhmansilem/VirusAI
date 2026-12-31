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
| G-build | `go build ./...`, `go vet ./...`, `go test ./...`, web `npm ci && npm run check && npm run build` | [024-T070-g-build.md](../../evidence/024-T070-g-build.md) - Open until its PR merges | Open |
| G-run | isolated instance 8890/8891/8892 smoke, health 200 | [024-T071-g-run.md](../../evidence/024-T071-g-run.md) - Open until its PR merges | Open |
| G-auth | role header cannot be widened by a model at run start | [024-g-auth.md](../../evidence/024-g-auth.md) - Open until its PR merges | Open |
| G-scope | 4-case matrix + exact-endpoint + mutating opt-in | [024-T072-g-scope.md](../../evidence/024-T072-g-scope.md) - Open until its PR merges | Open |
| G-evidence | evidence files for T010-T061 committed | [024-T073-g-evidence.md](../../evidence/024-T073-g-evidence.md) | Done |
| G-ship | critic + validator review, qa sign-off, scribe knowledge update | | Open |

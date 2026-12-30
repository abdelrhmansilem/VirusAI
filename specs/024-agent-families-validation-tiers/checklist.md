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
| G-build | `go build ./...`, `go vet ./...`, `go test ./...`, web `npm ci && npm run check && npm run build` | | Open |
| G-run | isolated instance 8890/8891/8892 smoke, health 200 | | Open |
| G-auth | role header cannot be widened by a model at run start | | Open |
| G-scope | 4-case matrix + exact-endpoint + mutating opt-in | | Open |
| G-evidence | evidence files for T010-T061 committed | | Open |
| G-ship | critic + validator review, qa sign-off, scribe knowledge update | | Open |

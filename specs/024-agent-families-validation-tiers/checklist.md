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
| `go test ./...` | 1 | 21 packages `ok`, `./db` fails: no PostgreSQL server binary at that moment |
| `go test ./db -count=1` | 0 | 298 pass, 0 fail, 0 skip, with `VIRUSAI_PG_HOME` and `VIRUSAI_PG_DSN` set to a local zonky cluster |
| `go test ./server -count=1` | 0 | ok, 61.9 s, with the same two variables |
| `tsc --noEmit` | not run | `web/node_modules` absent here; CI runs it |

The database is provisioned in this sandbox now: zonky Linux binaries 16.16.0 unpacked locally,
`initdb` plus `pg_ctl` on 127.0.0.1:55433. Without `VIRUSAI_PG_HOME`, `./db` fails rather than
skips; without `VIRUSAI_PG_DSN` the DSN-based tests in it skip silently. A claim about a test
result names the variables that were set for it.

## Gates (M7)

| Gate | Command | Evidence | State |
|---|---|---|---|
| G-build | `go build ./...`, `go vet ./...`, `go test ./...`, web `npm ci && npm run check && npm run build` | | Open |
| G-run | isolated instance 8890/8891/8892 smoke, health 200 | | Open |
| G-auth | role header cannot be widened by a model at run start | | Open |
| G-scope | 4-case matrix + exact-endpoint + mutating opt-in | | Open |
| G-evidence | evidence files for T010-T061 committed | | Open |
| G-ship | critic + validator review, qa sign-off, scribe knowledge update | | Open |

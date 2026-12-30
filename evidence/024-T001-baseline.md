# 024 T001 - baseline gates against HEAD

**Recorded**: 2026-12-30 14:44 EET
**Commit**: `7466d3c` (`main` at the time of the run; `main` moved to `08377b3` before this branch was cut, and the branch is based on `08377b3`)
**Environment**: Linux x86_64, Go 1.26.6 (toolchain auto-upgraded to go1.26.10 as `go.mod` requires), Node 22.24.0, no PostgreSQL server binaries installed, `VIRUSAI_PG_DSN` not set.

## Commands and results

| Command | Exit | Result |
|---|---|---|
| `go build ./...` | 0 | every package builds |
| `go vet ./...` | 0 | no findings |
| `go test ./...` | 1 | 21 packages `ok`, 1 package `FAIL` (`./db`, 7 tests) |
| `tsc --noEmit` | not run | `web/node_modules` is not installed in this environment; CI runs `npm ci && npm run check && npm run build` |

### The `./db` failures are an environment gap, not a code failure

All seven failures are the same error before any assertion runs:

```
start isolated postgres on port 37697: pgkit: PostgreSQL binaries not found
```

The failing tests are `TestFindingIntegrityMigrationShape`, `TestRecordHuntViolation`,
`TestProjectTaskLinkMigrationAndBackfill`, `TestOpenRunsProjectTaskBackfillAndReopenIsNoop`,
`TestThreatModelStoreRoundTrip`, `TestAmendmentIsAppendOnly`, `TestNotesAndTodos`.

This environment has the PostgreSQL client tools (`/usr/lib/postgresql/14/bin` has `psql`,
`pg_dump`, `pg_isready`) but no server binary (`postgres`, `initdb`, `pg_ctl` are absent), and
`VIRUSAI_PG_DSN` is unset. `pgkit` therefore cannot start a cluster and the tests fail rather
than skip.

**Read this honestly**: these seven tests did not pass here. They did not run. The real runner
for them is CI, whose `go` job provides a `postgres:16-alpine` service and sets
`VIRUSAI_PG_DSN` (`.github/workflows/ci.yml`). Any task in this phase whose acceptance depends
on a DB test is verified by CI, and a local run of it is reported as skipped or failed, never as
a pass.

## Prerequisite phases

Each prerequisite has a spec, a plan and a tasks file, so each is spec-complete. Their recorded
task completion differs from their code, so both are listed.

| Phase | Tasks file | Checked off | Code present on `main` |
|---|---|---|---|
| 014 tool families | present | 9 / 10 | yes, `server/toolfamilies` and the tool catalogs |
| 015 project context | present | 8 / 8 | yes, project/task link migration and settings |
| 016 agent squad | present | 0 / 7 | yes, `db/roles.go`, migration `0010_agent_squad.sql`, `server/role_manifest.go`, finding state machine |
| 017 security hardening | present | no checkboxes | partly, see its `REVIEW-TRIAGE.md` |
| 018 agent squad runtime | present | 6 / 31 | yes, the six squad tools are in `server/role_manifest.go` |
| 019 hunting methodology | present | 3 / 27 | yes, migrations `0014`, `0015`, `0016` and the hunting tools |
| 020 finding integrity | present | 0 / 25 | yes, migration `0012_finding_integrity.sql` and the review rows |
| 005A skill library | present | 8 / 8 | yes |

The 016 role registry and the 020 finding lifecycle are the two this phase extends, and both are
in the code even though their own task files were not kept up to date.

## What this baseline does not settle

- T003 (the five open questions in `spec.md` section "Open questions for the owner") needs the
  owner. Nothing in M1 onward depends on the answers until T032 (canary model), T033
  (`replay_stable` vs `poc_verified` ordering) and T042 (per-host parallelism).
- The web gate (`tsc` / `npm run build`) is CI's to run until a task here touches `web/`.

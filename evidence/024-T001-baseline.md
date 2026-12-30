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

### DB-backed tests: an environment gap at first, then run for real

The first run on this commit reported seven `./db` failures, all the same error before any
assertion ran:

```
start isolated postgres on port 37697: pgkit: PostgreSQL binaries not found
```

The failing tests were `TestFindingIntegrityMigrationShape`, `TestRecordHuntViolation`,
`TestProjectTaskLinkMigrationAndBackfill`, `TestOpenRunsProjectTaskBackfillAndReopenIsNoop`,
`TestThreatModelStoreRoundTrip`, `TestAmendmentIsAppendOnly`, `TestNotesAndTodos`.

That was an environment gap, and it has since been closed in this sandbox rather than left to CI.
The zonky Linux binaries the release workflow already uses
(`io.zonky.test:embedded-postgres-binaries-linux-amd64:16.16.0`, Maven Central) unpack to a local
tree; `initdb` plus `pg_ctl` start a cluster on 127.0.0.1:55433 with trust auth; then both
variables point at it.

Measured 2026-12-30 between 15:43 and 15:47 EET on `feat/024-t011-family-prompts` at `52a6576`
(main `08377b3` plus T010 and T011). This branch is documentation only, so the commit does not
change any test result.

| Run | Variables set | Result |
|---|---|---|
| `go test ./db -count=1 -v` | `VIRUSAI_PG_HOME`, `VIRUSAI_PG_DSN` | 298 pass, 0 fail, 0 skip, 28.7 s |
| `go test ./server -count=1` | `VIRUSAI_PG_HOME`, `VIRUSAI_PG_DSN` | ok, 61.9 s |
| 20 other packages, `-p 1` | `VIRUSAI_PG_HOME`, `VIRUSAI_PG_DSN` | ok, no failures |

Two facts worth keeping, because they change how a green result should be read:

- Without `VIRUSAI_PG_HOME`, `./db` fails rather than skips: the seven pgkit tests call
  `t.Fatalf` when no cluster starts. The DSN-based tests in the same package do skip, silently,
  when `VIRUSAI_PG_DSN` is unset. A `./db` package that passes in under a second therefore means
  the pgkit tests never ran, not that they passed.
- `./server` takes about 60 s when its DB tests actually run. A fast pass there is a skip.

Every claim in this phase names the variables that were set for the run it describes.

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

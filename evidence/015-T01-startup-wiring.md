# Spec 015 / T-01 — startup wiring for the project↔task backfill

Date: 2026-11-27. Branch: `release/0.2.0-beta`. Repo: `D:\Security\VirusHunt\VirusAI`.

## What changed

- `db/db.go`: `BackfillProjectTaskLinks` is now called from the startup path in
  `openWithMigrations` (used by public `Open`), inside the existing schema
  advisory lock, **immediately after `applyMigrations`** and before
  `seedBuiltins`. A new `[db] project task-link backfill: adopted N orphan
  task(s)` log line always reports the count (including 0 on a no-op). A
  backfill error is returned from the lock callback wrapped as `backfill project
  task links: ...`, so `Open` closes the pool and fails startup (fail-closed).
  A presence check on `tasks.project_id` keeps migration-unit tests that pass a
  partial `fs.FS` (no migration 0008) from running a backfill against a schema
  that lacks the column.
- `db/projects_backfill_test.go`: `openBackfillTestDB` now also returns the
  cluster DSN; existing caller updated; new test
  `TestOpenRunsProjectTaskBackfillAndReopenIsNoop` added.

## Safety boundary

Tests use only a private `pgkit.Start` cluster under `t.TempDir()` on a free
loopback port from `net.Listen("127.0.0.1:0")`, database
`virusai_backfill_test`, binary home `../pgsql` (repo copy) or
`VIRUSAI_PG_HOME`. The configured DSN is set to an unreachable dummy
(`127.0.0.1:1`) so package `TestMain` skips its advisory-lock path. The
installed cluster at `%APPDATA%\VirusAI\data\pg:8792` was neither started,
stopped, nor connected to; no copy of it was made or inspected.

## Commands executed and real output

### 1. gofmt on changed files

```powershell
cd "D:\Security\VirusHunt\VirusAI"; $env:GOMODCACHE='D:\Temp\gopath\pkg\mod'; $env:GOCACHE='D:\Temp\gocache'; & "C:\Program Files\Go\bin\gofmt.exe" -l db/db.go db/projects_backfill_test.go; "gofmt -l exit=$LASTEXITCODE"
```

```text
gofmt -l exit=0
```

(no file names printed — both files are formatted)

### 2. Build

```powershell
cd "D:\Security\VirusHunt\VirusAI"; $env:GOMODCACHE='D:\Temp\gopath\pkg\mod'; $env:GOCACHE='D:\Temp\gocache'; & "C:\Program Files\Go\bin\go.exe" build ./...; "go build exit=$LASTEXITCODE"
```

```text
go build exit=0
```

### 3. Requested test command (verbose, to show which tests ran)

```powershell
cd "D:\Security\VirusHunt\VirusAI"; $env:GOMODCACHE='D:\Temp\gopath\pkg\mod'; $env:GOCACHE='D:\Temp\gocache'; $env:VIRUSAI_PG_DSN='postgres://virusai:unreachable@127.0.0.1:1/none?sslmode=disable'; & "C:\Program Files\Go\bin\go.exe" test ./db -run 'Backfill|ProjectTaskLink|Open' -count=1 -v; "go test exit=$LASTEXITCODE"
```

```text
=== RUN   TestOpenSeed
    db_test.go:70: postgres unavailable (ping postgres (postgres://virusai:%2A%2A%2A%2A@127.0.0.1:1/none_db?sslmode=disable): failed to connect to `user=virusai database=none_db`: 127.0.0.1:1 (127.0.0.1): dial error: dial tcp 127.0.0.1:1: connectex: No connection could be made because the target machine actively refused it.) — skipping
--- SKIP: TestOpenSeed (0.00s)
=== RUN   TestEvidenceHeadsBackfillAndKeyChecks
    evidence_secrets_test.go:109: postgres unavailable (ping postgres (postgres://virusai:%2A%2A%2A%2A@127.0.0.1:1/none_db?sslmode=disable): failed to connect to `user=virusai database=none_db`: 127.0.0.1:1 (127.0.0.1): dial error: dial tcp 127.0.0.1:1: connectex: No connection could be made because the target machine actively refused it.) — skipping
--- SKIP: TestEvidenceHeadsBackfillAndKeyChecks (0.00s)
=== RUN   TestOpenRecordsEmbeddedMigrations
    migrate_test.go:194: postgres unavailable (ping postgres (postgres://virusai:%2A%2A%2A%2A@127.0.0.1:1/none_db?sslmode=disable): failed to connect to `user=virusai database=none_db`: 127.0.0.1:1 (127.0.0.1): dial error: dial tcp 127.0.0.1:1: connectex: No connection could be made because the target machine actively refused it.) — skipping
--- SKIP: TestOpenRecordsEmbeddedMigrations (0.00s)
=== RUN   TestOpenMigratesFreshDatabase
    migrate_test.go:202: postgres unavailable (failed to connect to `user=virusai database=postgres`: 127.0.0.1:1 (127.0.0.1): dial error: dial tcp 127.0.0.1:1: connectex: No connection could be made because the target machine actively refused it.) — skipping
--- SKIP: TestOpenMigratesFreshDatabase (0.00s)
=== RUN   TestOpenAdoptsExistingTablesWithoutSchemaMigrations
    migrate_test.go:216: postgres unavailable (failed to connect to `user=virusai database=postgres`: 127.0.0.1:1 (127.0.0.1): dial error: dial tcp 127.0.0.1:1: connectex: No connection could be made because the target machine actively refused it.) — skipping
--- SKIP: TestOpenAdoptsExistingTablesWithoutSchemaMigrations (0.00s)
=== RUN   TestFailingMigrationRollsBackAndBlocksOpen
    migrate_test.go:328: postgres unavailable (failed to connect to `user=virusai database=postgres`: 127.0.0.1:1 (127.0.0.1): dial error: dial tcp 127.0.0.1:1: connectex: No connection could be made because the target machine actively refused it.) — skipping
--- SKIP: TestFailingMigrationRollsBackAndBlocksOpen (0.00s)
=== RUN   TestProjectTaskLinkMigrationAndBackfill
2026/11/27 11:19:52 [db] project task-link backfill: adopted 0 orphan task(s)
--- PASS: TestProjectTaskLinkMigrationAndBackfill (53.29s)
=== RUN   TestOpenRunsProjectTaskBackfillAndReopenIsNoop
2026/11/27 11:20:45 [db] project task-link backfill: adopted 0 orphan task(s)
--- PASS: TestOpenRunsProjectTaskBackfillAndReopenIsNoop (48.40s)
=== RUN   TestSecretsBackfillLegacyAndKeyChecks
    secrets_test.go:216: postgres unavailable (ping postgres (postgres://virusai:%2A%2A%2A%2A@127.0.0.1:1/none_db?sslmode=disable): failed to connect to `user=virusai database=none_db`: 127.0.0.1:1 (127.0.0.1): dial error: dial tcp 127.0.0.1:1: connectex: No connection could be made because the target machine actively refused it.) — skipping
--- SKIP: TestSecretsBackfillLegacyAndKeyChecks (0.00s)
=== RUN   TestCreateTaskRejectsTooManySourcesBeforeOpeningTransaction
--- PASS: TestCreateTaskRejectsTooManySourcesBeforeOpeningTransaction (0.00s)
=== RUN   TestCreateTaskRejectsTooManyCompaniesBeforeOpeningTransaction
--- PASS: TestCreateTaskRejectsTooManyCompaniesBeforeOpeningTransaction (0.00s)
=== RUN   TestToolExecBackfillAndKeyChecks
    tools_secrets_test.go:132: postgres unavailable (ping postgres (postgres://virusai:%2A%2A%2A%2A@127.0.0.1:1/none_db?sslmode=disable): failed to connect to `user=virusai database=none_db`: 127.0.0.1:1 (127.0.0.1): dial error: dial tcp 127.0.0.1:1: connectex: No connection could be made because the target machine actively refused it.) — skipping
--- SKIP: TestToolExecBackfillAndKeyChecks (0.00s)
PASS
ok  	github.com/abdelrhmansilem/virusai/db	106.045s
go test exit=0
```

The SKIPped tests are pre-existing DSN-dependent tests selected by the `-run`
regex; they skip by design with the dummy DSN. The two isolated-cluster tests
PASS. The visible `[db] ... adopted 0` lines are from each helper's first Open
(before any orphan existed); the adoption/no-op Open logs are captured in the
test buffer and asserted on.

### 4. whitespace check

```text
git diff --check exit=0
```

## What the new test proves

On an isolated cluster: an active project and one orphan task are created, then
an ordinary `Open` (a) logs `backfill: adopted 1 orphan task(s)`, (b) sets the
orphan's `project_id` to that active project. A subsequent `Open` logs
`backfill: adopted 0 orphan task(s)`, emits no `into project` adoption line,
leaves the task bound to the same project, and leaves the project count
unchanged — i.e. idempotent, no deletion.

## What is NOT verified / open items

- The fail-closed branch (a backfill error propagating out of `Open`) is present
  in code but was **not** exercised by an isolated test; inducing it would need
  a fault-injection hook or schema sabotage outside this task's scope.
- No real upgrade was performed: the installed cluster at 8792 and its real
  projects/tasks were not touched, so the number of rows a production upgrade
  would adopt is unknown.
- Full `go test ./...` was not run — only `go build ./...` and the requested
  `./db -run 'Backfill|ProjectTaskLink|Open'` subset. The DSN-dependent tests
  that the regex selects skipped; migration-unit tests with a partial FS were
  therefore not executed in this run.
- The loopback port is found by binding `:0` then closing it; a race where
  another process claims that exact port before `pgkit` starts is theoretical,
  not observed.
- Concurrent, unrelated working-tree changes in `server/tools_fs_test.go` and
  `server/tools_fs/tools_fs_internal_test.go` appeared during this work from
  another actor. They were not made, edited, or validated here and are outside
  this task's scope. No files were committed.

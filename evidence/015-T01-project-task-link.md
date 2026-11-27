# Spec 015 / T-01 — project↔task link verification (Go tests)

Date: 2026-11-27. Branch: `release/0.2.0-beta`. Repo: `D:\Security\VirusHunt\VirusAI`.

## Safety boundary

The test starts its **own** PostgreSQL cluster with `pgkit.Start` using:

- `DataDir: <t.TempDir()>/pg` — a fresh, private cluster;
- `Port`: a free loopback port obtained from `net.Listen("127.0.0.1:0")`, never 8792;
- `Database: virusai_backfill_test` created inside that private cluster;
- binary home: `../pgsql` (repo copy) or `VIRUSAI_PG_HOME`.

It never reads the configured DSN. To keep even the package `TestMain` from
probing an installed database, the verification commands set
`VIRUSAI_PG_DSN` to an unreachable dummy (`127.0.0.1:1`), which forces its
advisory-lock path to skip. The installed cluster at
`%APPDATA%\VirusAI\data\pg:8792` was neither started, stopped, nor connected to;
no copy of it was made or inspected.

## Commands executed and real output

### 1. Requested test command

```powershell
$env:GOMODCACHE='D:\Temp\gopath\pkg\mod'; $env:GOCACHE='D:\Temp\gocache'; $env:VIRUSAI_PG_DSN='postgres://virusai:unreachable@127.0.0.1:1/none?sslmode=disable'; & "C:\Program Files\Go\bin\go.exe" test ./db -run 'Backfill|ProjectTaskLink' -count=1
```

```text
ok  	github.com/abdelrhmansilem/virusai/db	54.636s
```

### 2. Same run, verbose (shows which tests actually executed)

```powershell
$env:GOMODCACHE='D:\Temp\gopath\pkg\mod'; $env:GOCACHE='D:\Temp\gocache'; $env:VIRUSAI_PG_DSN='postgres://virusai:unreachable@127.0.0.1:1/none?sslmode=disable'; & "C:\Program Files\Go\bin\go.exe" test ./db -run 'Backfill|ProjectTaskLink' -count=1 -v
```

```text
=== RUN   TestEvidenceHeadsBackfillAndKeyChecks
    evidence_secrets_test.go:109: postgres unavailable (ping postgres (postgres://virusai:%2A%2A%2A%2A@127.0.0.1:1/none_db?sslmode=disable): failed to connect to `user=virusai database=none_db`: 127.0.0.1:1 (127.0.0.1): dial error: dial tcp 127.0.0.1:1: connectex: No connection could be made because the target machine actively refused it.) — skipping
--- SKIP: TestEvidenceHeadsBackfillAndKeyChecks (0.00s)
=== RUN   TestProjectTaskLinkMigrationAndBackfill
--- PASS: TestProjectTaskLinkMigrationAndBackfill (50.04s)
=== RUN   TestSecretsBackfillLegacyAndKeyChecks
    secrets_test.go:216: postgres unavailable (ping postgres (postgres://virusai:%2A%2A%2A%2A@127.0.0.1:1/none_db?sslmode=disable): failed to connect to `user=virusai database=none_db`: 127.0.0.1:1 (127.0.0.1): dial error: dial tcp 127.0.0.1:1: connectex: No connection could be made because the target machine actively refused it.) — skipping
--- SKIP: TestSecretsBackfillLegacyAndKeyChecks (0.00s)
=== RUN   TestToolExecBackfillAndKeyChecks
    tools_secrets_test.go:132: postgres unavailable (ping postgres (postgres://virusai:%2A%2A%2A%2A@127.0.0.1:1/none_db?sslmode=disable): failed to connect to `user=virusai database=none_db`: 127.0.0.1:1 (127.0.0.1): dial error: dial tcp 127.0.0.1:1: connectex: No connection could be made because the target machine actively refused it.) — skipping
--- SKIP: TestToolExecBackfillAndKeyChecks (0.00s)
PASS
ok  	github.com/abdelrhmansilem/virusai/db	52.928s
```

(The three SKIPped tests are pre-existing DSN-dependent tests that the `-run`
regex also selects; they skip by design with the dummy DSN. The new test PASSes.)

### 3. Build

```powershell
$env:GOMODCACHE='D:\Temp\gopath\pkg\mod'; $env:GOCACHE='D:\Temp\gocache'; & "C:\Program Files\Go\bin\go.exe" build ./...; "go build exit=$LASTEXITCODE"
```

```text
go build exit=0
```

`gofmt -l db/projects_backfill_test.go` printed nothing (exit 0).

## What the passing test proves

On a freshly created, isolated database with all embedded migrations applied by
`Open`, the test asserts:

1. `schema_migrations` contains version 8 named `0008_project_task_link.sql`.
2. `tasks.project_id` exists as nullable `bigint`, with FK
   `REFERENCES projects(id) ON DELETE SET NULL` and index `idx_tasks_project`
   on `(project_id, created_at DESC)`.
3. An active project and a newer inactive project exist; two orphan tasks and
   one already-bound task are created. `BackfillProjectTaskLinks` adopts both
   orphans into the **active** project (not the newer inactive one), leaves the
   bound task on its original project, and leaves zero NULL `project_id` rows.
4. The returned count is 2 and the captured log line is
   `backfill adopted 2 orphan task(s) into project <active.ID>`.
5. The project count is unchanged and both projects are still readable after
   the backfill (nothing deleted).
6. A second run returns 0 and emits no adoption log line.

## What is NOT verified / open items

- No copy of the live/installed database was touched; production rows, real
  projects and real tasks were not examined. Nothing here proves what the
  backfill would adopt on the installed database.
- `BackfillProjectTaskLinks` is **not called from `db.Open`** anywhere in the
  current binary (grep: only the definition in `db/projects_backfill.go`). The
  test exercises the function directly. Wiring it into startup would require
  editing `db.go`, which is outside this task's scope; it remains an integration
  gap to confirm in spec 015.
- The full `go test ./...` suite was not run — only the requested `-run` subset
  in package `db`. Other packages and unrelated `db` tests are unverified here.
- The chosen loopback port is discovered by binding `:0` then closing; a races
  with another process claiming that exact port before `pgkit` starts is
  theoretical, not observed in the recorded runs.

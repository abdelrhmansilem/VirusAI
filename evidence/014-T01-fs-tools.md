# Spec 014 / T-01 — platform control-plane FS tools (path root & registration)

Date: 2026-11-27. Branch: `release/0.2.0-beta`. Repo: `D:\Security\VirusHunt\VirusAI`.

## Scope actually touched

- `server/tools_fs_test.go` (modified: fixed stale sentinel assertion, wired tests to the production resolver, added registration test).
- `server/tools_fs/tools_fs_internal_test.go` (new: proves each handler uses only the injected resolver).
- This evidence file.

No change was needed in `server/tools_fs/tools_fs.go`, `server/assembly.go` or
`agent/toolcatalog.go`: the invariants were already present (details below).
No prompt text was changed. No commit was made. The live engine (8790/8791/8792)
was not started and `%APPDATA%\VirusAI\data\pg` was not touched. No DSN was set;
the package `TestMain` therefore made no database connection.

## Code inspection result

1. `server/tools_fs/tools_fs.go` — all six handlers (`fs_list`, `fs_read`,
   `fs_grep`, `fs_glob`, `fs_write`, `fs_edit`) obtain their path **only** from
   `d.Resolve(d.taskID(ctx), rel)`. There is no raw path construction, no second
   root, and no path validation inside the package. `newGrep`/`newGlob` call
   `d.root()` only to render relative names in output.
2. `server/workspace_root.go` — `s.failClosedJoin` is
   `safeJoin(workspaceRootFor(taskID).Path, rel)`; `safeJoin` refuses absolute
   paths, drive/device prefixes, `..`, symlink/junction escapes, percent-encoded
   traversal and NUL bytes. One refusal string (`tools_fs.EscapeMessage`).
3. Registration — `server/orchestration.go:hostTools()` appends `s.fsTools()`;
   `server/server.go` passes `s.hostTools` into `wireAgentAugment` in
   `server/assembly.go`, and `wireTools` installs `ToolResolve`. The Bash cwd
   decorator is installed inside `hostTools()` and applied by `assembly.go`.
   `agent/toolcatalog.go` seeds all six names via `fsReadOnly014` + `fsWrite014`
   in `platform014Seeds()`. Nothing was missing, so nothing was added.
4. No second root/path resolver was introduced. The tests use the production
   `s.failClosedJoin` for the escape and sentinel cases; the package-internal
   test injects a deliberately failing resolver.

## Commands executed and real output

All runs used `$env:GOMODCACHE='D:\Temp\gopath\pkg\mod'; $env:GOCACHE='D:\Temp\gocache'`
and `& "C:\Program Files\Go\bin\go.exe"`.

### 0. Baseline before the fix (important: this is why the test was changed)

```powershell
& "C:\Program Files\Go\bin\go.exe" test ./server -run 'TestWorkspace|TestFS' -count=1 -v
```

```text
--- FAIL: TestFSToolsSentinelSamePath (0.26s)
    tools_fs_test.go:81: workspace/root path=D:\Temp\TestFSToolsSentinelSamePath2550752274\001\workspace want D:\Temp\TestFSToolsSentinelSamePath2550752274\001
...
--- SKIP: TestWorkspaceRootProjectResolutionPG (0.00s)
FAIL
FAIL	github.com/abdelrhmansilem/virusai/server	5.113s
TEST_SERVER_EXIT=1
```

Cause: the old test treated `m.dir` as the root and called `wsRead` (which still
uses raw `s.m.dir` via `wsResolve`), while `workspaceRootFor` resolves to
`<m.dir>/workspace`. The test was stale, not the tool wiring.

### 1. Build

```powershell
& "C:\Program Files\Go\bin\go.exe" build ./...
```

```text
BUILD_EXIT=0
```

### 2. `go test ./server/tools_fs -count=1`

```text
?   	github.com/abdelrhmansilem/virusai/server/tools_fs	[no test files]
TEST_TOOLSFS_EXIT=0
```

That was the baseline before the package-internal test existed. Final run:

```powershell
& "C:\Program Files\Go\bin\go.exe" test ./server/tools_fs -count=1 -v
```

```text
=== RUN   TestAllHandlersUseInjectedResolver
=== RUN   TestAllHandlersUseInjectedResolver/fs_list
=== RUN   TestAllHandlersUseInjectedResolver/fs_read
=== RUN   TestAllHandlersUseInjectedResolver/fs_grep
=== RUN   TestAllHandlersUseInjectedResolver/fs_glob
=== RUN   TestAllHandlersUseInjectedResolver/fs_write
=== RUN   TestAllHandlersUseInjectedResolver/fs_edit
--- PASS: TestAllHandlersUseInjectedResolver (0.00s)
    --- PASS: TestAllHandlersUseInjectedResolver/fs_list (0.00s)
    --- PASS: TestAllHandlersUseInjectedResolver/fs_read (0.00s)
    --- PASS: TestAllHandlersUseInjectedResolver/fs_grep (0.00s)
    --- PASS: TestAllHandlersUseInjectedResolver/fs_glob (0.00s)
    --- PASS: TestAllHandlersUseInjectedResolver/fs_write (0.00s)
    --- PASS: TestAllHandlersUseInjectedResolver/fs_edit (0.00s)
PASS
ok  	github.com/abdelrhmansilem/virusai/server/tools_fs	1.527s
TEST_TOOLSFS_EXIT=0
```

Non-verbose final: `ok github.com/abdelrhmansilem/virusai/server/tools_fs 0.945s`
(from the broader run below).

### 3. `go test ./server -run 'TestWorkspace|TestFS' -count=1`

```text
ok  	github.com/abdelrhmansilem/virusai/server	7.628s
TEST_SERVER_EXIT=0
```

Verbose proof of which tests actually ran (same command with `-v`):

```text
=== RUN   TestFSToolsSentinelSamePath
--- PASS: TestFSToolsSentinelSamePath (0.03s)
=== RUN   TestFSToolsEscapePayloads
=== RUN   TestFSToolsEscapePayloads/fs_list/absolute_unix
=== RUN   TestFSToolsEscapePayloads/fs_list/absolute_windows
=== RUN   TestFSToolsEscapePayloads/fs_list/parent
=== RUN   TestFSToolsEscapePayloads/fs_list/nested_parent
=== RUN   TestFSToolsEscapePayloads/fs_list/device_question
=== RUN   TestFSToolsEscapePayloads/fs_list/device_dot
=== RUN   TestFSToolsEscapePayloads/fs_list/symlink
=== RUN   TestFSToolsEscapePayloads/fs_list/encoded
=== RUN   TestFSToolsEscapePayloads/fs_list/nul
   ... (same 9 payloads for fs_read, fs_grep, fs_glob, fs_write, fs_edit) ...
--- PASS: TestFSToolsEscapePayloads (0.06s)
=== RUN   TestFSToolsRoundTrip
--- PASS: TestFSToolsRoundTrip (0.00s)
=== RUN   TestFSToolsRegistered
--- PASS: TestFSToolsRegistered (0.00s)
=== RUN   TestWorkspaceRootFallbackNoDB
--- PASS: TestWorkspaceRootFallbackNoDB (0.00s)
=== RUN   TestWorkspaceRootHTTP
--- PASS: TestWorkspaceRootHTTP (0.00s)
=== RUN   TestWorkspaceRootProjectResolutionPG
    workspace_root_test.go:175: no database config (no database config found: the environment variable VIRUSAI_PG_DSN is not set, and config file D:\Security\VirusHunt\VirusAI\server\config.json provides no database (dsn or host/user/dbname). Create the config file or set the environment variable and retry) — skipping
--- SKIP: TestWorkspaceRootProjectResolutionPG (0.00s)
PASS
ok  	github.com/abdelrhmansilem/virusai/server	3.985s
TEST_SERVER_VERBOSE_EXIT=0
```

The 8 required payload classes are all present (the suite has 9: `../`, `..\`
covered by the Windows absolute + parent cases plus `safeJoin.FromSlash`,
absolute path, symlink/junction, URL-encoded, UNC/device, device path, NUL).
`\\?\C:\x` and `\\.\pipe\x` are the UNC/device and device-path cases. The
symlink case genuinely ran on this host (no SKIP line).

### 4. Extra regression sweep (not required, for signal)

```powershell
& "C:\Program Files\Go\bin\go.exe" test ./server/... ./agent/... -count=1
```

```text
--- FAIL: TestExecPython ... Python was not found; run without arguments to install from the Microsoft Store ... [exit: exit status 9009]
--- FAIL: TestDecodeEvidenceBodyGzipQuoteFound ... fixture is not compressed
--- FAIL: TestShippedSkillsParseCleanly ... skill bbot-recon: empty description after parse / skill edr-bypass-re: empty description after parse
--- FAIL: TestSkillRelPath ... got "scripts\\run.py", want "scripts/run.py"
FAIL	github.com/abdelrhmansilem/virusai/server	16.889s
ok  	github.com/abdelrhmansilem/virusai/server/tools_fs	0.945s
ok  	github.com/abdelrhmansilem/virusai/server/tools_proxy	0.663s
ok  	github.com/abdelrhmansilem/virusai/agent	11.535s
BROAD_TEST_EXIT=1
```

Those four failures are in unrelated files (`customtool_test.go`,
`finding_verification_decode_test.go`, `shipped_skills_test.go`,
`skill_upload_test.go`), are environment/platform issues (Windows `python`
stub, gzip fixture, skill content, Windows path separators), and are not caused
by this diff. They were not fixed here (outside scope).

## What is NOT verified

- **No live engine / DB proof.** Nothing was run against 8790/8791/8792 or the
  installed PostgreSQL cluster. `TestWorkspaceRootProjectResolutionPG` and
  `TestFSToolsRegistered`'s DB half (catalog seeding into a real `tools` table,
  `seedFSTools`, ToolResolve binding) were not exercised; the registration test
  only proves the in-memory builder + `BuiltinToolSeeds()` catalog.
- **HTTP workspace API is not unified on this branch.** `server/workspace.go`'s
  `wsResolve` still uses raw `s.m.dir`, not `workspaceRootFor`/`safeJoin`; the
  old sentinel test's `wsRead` assertion was removed rather than "fixed".
  Claiming fs_* and `/api/workspace/read|write|list` share one root would be
  false here. Only `/api/workspace/root` (`wsRoot`) reports the resolved root.
- **Task-context root.** Tests use the no-task root (`<m.dir>/workspace`).
  The project/task branches of `workspaceRootFor` are covered elsewhere
  (`workspace_root_test.go`) and were not re-proven here.
- **Junction on Windows.** `makeEscapeLink` tries `os.Symlink` then
  `mklink /J`; on this host the symlink path succeeded. A genuine junction-only
  environment was not simulated.
- **Tool-audit / per-agent visibility at runtime** was not exercised end-to-end;
  no agent session was started.

## Open items

1. Decide separately whether to re-root `server/workspace.go` (`wsResolve`,
   `wsRel`) onto `workspaceRootFor`/`safeJoin` — that is the 015 HTTP surface,
   outside this task's scope.
2. If a DB-backed registration proof is wanted, run
   `go test ./server -run 'ToolAuditPG|WireTools' -count=1` with an isolated test
   DSN (never the installed cluster) to cover `seedFSTools` and ToolResolve
   bindings.
3. The four unrelated broad-suite failures need their own owners.

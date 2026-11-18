---
owner: builder
task: P005-T01
created: 2026-11-18
updated: 2026-11-18
status: done
artifact: scripts/virusai-005-e2e.ps1
---

# Isolated verification harness (P005-T01)

Foundation for every phase-005 verification task. One reusable script builds and runs a
**second** VirusAI engine, claims it through auth init, probes health, and tears down only
its own PostgreSQL cluster. The live instance on `8790/8791/8792` is never restarted,
reconfigured, or read for its DSN.

## How to run

```powershell
powershell -NoProfile -ExecutionPolicy Bypass -File "D:\Security\VirusHunt\VirusAI\scripts\virusai-005-e2e.ps1"
```

Optional: `-Password '<sentinel>'` overrides the local test password (default
`V005-Evidence-2026!x`). Exit code `0` = all checks passed; `1` = a check failed or a
stop condition fired. Later tasks call the same script and add their probes against
`http://127.0.0.1:8890` while it is running, or reuse its recipe.

Paths / env the script enforces:

| Item | Value |
|---|---|
| Build | `C:\Program Files\Go\bin\go.exe build -o D:\Temp\opencode\virusai-005\virusai.exe ./cmd/virusai` |
| Caches | `GOMODCACHE=D:\Temp\gopath\pkg\mod`, `GOCACHE=D:\Temp\gocache` |
| Run flags | `-addr 127.0.0.1:8890 -proxy 127.0.0.1:8891 -pg-port 8892 -data D:\Temp\opencode\virusai-005\data -pg-home D:\Security\VirusHunt\VirusAI\pgsql` |
| Cleared | `VIRUSAI_PG_DSN`, `VIRUSAI_SECRET_KEY`, `NO_PROXY`, `no_proxy` |
| Isolated | `VIRUSAI_JWT_KEY_DIR=D:\Temp\opencode\virusai-005\keys`, `VIRUSAI_SKILL_DIR=D:\Temp\opencode\virusai-005\skills` (a **copy** of `skills/`, never a symlink or the repo path) |
| Cleanup | stop engine by its own PID, then `pg_ctl -D ...\data\pg stop -m immediate`, assert `8890/8891/8892` released, remove the data dir |

The full stop-conditions block is at the top of the script. Summary:

1. Stop at the first environmental failure; hand back one copy-pastable command; never
   switch tools to hunt a bypass.
2. No external host, no scanner, no brute force; all sinks local.
3. Loopback probes use `HttpClient` with `UseProxy = $false` and clear `NO_PROXY`, so a
   loopback "health 200 through proxy" cannot be mistaken for a gate decision.
   Gate-authoritative tests (T-03 / FR-007) still need non-loopback hosts per `HANDOVER.md`.
4. Clear inherited DSN/secret; never point the isolated binary at the live cluster.
5. Kill **only** the isolated postmaster via `pg_ctl -m immediate`. Never `postgres.exe` by
   name (the FR-A incident killed the live cluster that way). Cleanup is in a `finally`
   block so ports are released even on an early stop.
6. Skills are copied, not symlinked; `VIRUSAI_SKILL_DIR` never names `<repo>\skills`.

## Isolation proof — real run (2026-11-18)

Command executed (exact, from the repo root):

```powershell
powershell -NoProfile -ExecutionPolicy Bypass -File "D:\Security\VirusHunt\VirusAI\scripts\virusai-005-e2e.ps1" *>&1 | Tee-Object -FilePath "D:\Temp\opencode\virusai-005-run.log"; Write-Output "HARNESS_EXIT=$LASTEXITCODE"
```

| Check | Result |
|---|---|
| Live `127.0.0.1:8792` PID **before** | `15248` |
| Live `127.0.0.1:8792` PID **after** | `15248` (unchanged; read-only `Get-NetTCPConnection` probe only) |
| Live `127.0.0.1:8790` PID before / after | `12700` / `12700` (unchanged) |
| Isolated ports `8890/8891/8892` after cleanup | all released |
| `D:\Temp\opencode\virusai-005\data` after cleanup | removed (`Test-Path` = `False`) |
| Orphan `postgres.exe` referencing the isolated data dir | none (`Get-CimInstance` command-line scan) |
| `pg_ctl` result | `waiting for server to shut down.... done \| server stopped` |
| `postgres.exe` killed by name anywhere in script | none (only the "NEVER kill ..." comment) |
| Harness exit code | `0` |

Real output (verbatim):

```text
=== phase 005 isolated harness ===
repo=D:\Security\VirusHunt\VirusAI root=D:\Temp\opencode\virusai-005
== isolation probe BEFORE (read-only) ==
live 8792 PID(s)=15248
PASS  isolated ports 8890/8891/8892 free before start
== prepare isolated root ==
PASS  curated skills copied (not symlinked)
== build ==
PASS  go build ./cmd/virusai
binary: D:\Temp\opencode\virusai-005\virusai.exe (46409216 bytes)
VIRUSAI_JWT_KEY_DIR=D:\Temp\opencode\virusai-005\keys
VIRUSAI_SKILL_DIR=D:\Temp\opencode\virusai-005\skills
== start isolated engine (8890/8891/8892, fresh cluster) ==
pid: 16836
PASS  GET /api/health == 200 (isolated engine up)
PASS  setup token captured from stderr
== auth init + probes ==
PASS  POST /api/auth/init
PASS  auth token returned
PASS  health probe GET /api/health 200 {"ok":true}
PASS  GET /api/auth/status initialized=true
== stop and clean up (isolated cluster only) ==
pg_ctl stop -m immediate: waiting for server to shut down.... done | server stopped
PASS  port 8890 released
PASS  port 8891 released
PASS  port 8892 released
engine log tail: 2026/11/18 00:57:31 [reporter] seeded the 'report writer' agent + finding trigger | 2026/11/18 00:57:31 [custom-tool] auto-detected python interpreter: C:\Users\abdelrhman silem\AppData\Local\Microsoft\WindowsApps\python3.exe | 2026/11/18 00:57:31 [engine] no LLM provider configured â€” engine idle until set via /api/llm or env | 2026/11/18 00:57:31 VirusAI dev engine listening on 127.0.0.1:8890 (data=D:\Temp\opencode\virusai-005\data, workers=3)
PASS  isolated data dir removed
PASS  isolation: live 8792 still listening, same PID(s)
isolation probe 8792: before=15248 after=15248
RESULT failures=0 stopped=False exit=0
HARNESS_EXIT=0
```

Note: the `â€”` in the engine log tail is only the console codepage rendering of an em dash;
it is not a harness failure. No stop condition fired on this run.

## Scope / untested

- No Go source, `web/**`, `desktop/**`, earlier phase, or live-instance change was made.
  Only the script and this note are new files; neither was committed.
- The script itself does not exercise FR/SC scenarios. It provides the isolated lifecycle
  that T-02..T-09 build on. Their control-vs-attack diffs are not tested here.
- Assumption most likely to break: a future task starts the engine manually instead of via
  this script and forgets `pg_ctl -m immediate`; that leaves an orphan cluster on port 8892.
  Always use the script (or keep its `finally` cleanup pattern).

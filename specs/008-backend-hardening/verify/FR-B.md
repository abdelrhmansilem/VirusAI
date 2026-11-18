---
owner: builder
created: 2026-11-17
updated: 2026-11-17
status: complete
---

# FR-B verification — adopted PostgreSQL cluster is not orphaned on exit

Outcome under test: **B1 (stop adopted cluster on exit)** — see [FR-B-decision.md](FR-B-decision.md).

## Environment / isolation

| Item | Value |
|---|---|
| Repo / branch / HEAD | `D:\Security\VirusHunt\VirusAI` · `virusai` · `8cc53c4` |
| Go | `go version go1.27.0 windows/amd64` (module target go 1.26.10) |
| PostgreSQL | bundled tree `D:\Security\VirusHunt\VirusAI\pgsql` (pg_ctl present) |
| Go env | `GOMODCACHE=D:\Temp\gopath\pkg\mod`, `GOCACHE=D:\Temp\gocache` |
| Live instance (NEVER touched) | engine `8790` PID 11136; cluster `8792` PID **25428** (`postgres.exe -D C:/Users/.../AppData/Roaming/VirusAI/data/pg`) |
| Isolated instance | HTTP `8890`, proxy `8891`, PG `8892`, only via `-data`/`-pg-port`; temp `VIRUSAI_JWT_KEY_DIR`; `VIRUSAI_PG_DSN` cleared |

Isolation proof: the isolated binary was started with `-addr 127.0.0.1:8890 -proxy
127.0.0.1:8891 -pg-port 8892 -data D:\Temp\opencode\virusai-008\data -pg-home <repo>\pgsql`.
No DSN was inherited (`Remove-Item Env:VIRUSAI_PG_DSN`). A read-only port probe before and
after showed `127.0.0.1:8792` still owned by PID **25428** at both times; no live process was
stopped, restarted, or written to.

## Build + package test (required gates)

```
$ go build ./...        -> BUILD_EXIT=0
$ go test ./pgkit       -> "?   github.com/abdelrhmansilem/virusai/pgkit  [no test files]"  TEST_EXIT=0
```

`pgkit` has no `_test.go`, so the control/attack proof is an executable harness that imports
the real `pgkit` package (throwaway module under `D:\Temp\opencode\virusai-008\harness\`,
`replace … => D:\Security\VirusHunt\VirusAI`) driving a real detached postmaster, plus a live
isolated-engine run.

## Control vs attack diff

| | Control | Attack | Expected diff / artifact |
|---|---|---|---|
| Harness | fresh `Start` on 18892 → `Stop()` | fresh `Start` 18893 → abandon handle (crash, no `Stop`) → `Start` again (adopt) → `Stop()` | Control: `Adopted()==false`, listener gone after `Stop`. Attack: `Adopted()==true`, listener gone after `Stop`, **no orphan** on `c.port()`. |
| Live engine | run1 fresh cluster on 8892 → force-kill engine (crash) | relaunch → adopt → CTRL_BREAK clean quit | Cluster orphaned after crash, then stopped by adopted engine on normal quit; 8892 released, 8792 untouched. |

## Harness proof (exact commands + real output)

One scenario per process (a Windows pipe quirk makes two `initdb` calls hang in one process —
see Harness notes). Built then run three ways:

```
$ go build -o harness.exe .                       # BUILD_EXIT=0
$ harness.exe control
$ harness.exe attack1
$ harness.exe attack2
```

`control` (`control.log`):

```
PASS  control: Start fresh
PASS  control: Adopted()==false
PASS  control: listener up on c.Port()
PASS  control: Stop() returns nil
PASS  control: listener gone after Stop
RESULT mode=control failures=0
```

`attack1` — crash → adopt → normal quit, same port (`attack1.log`):

```
PASS  attack1: first Start fresh
PASS  attack1: first engine listening
  CRASH: abandoning first handle without Stop (postmaster detached, still up)
PASS  attack1: postmaster survives engine crash
PASS  attack1: relaunch/adopt Start
PASS  attack1: Adopted()==true on relaunch
PASS  attack1: adopted cluster listening on c.Port()
PASS  attack1: Stop() on adopted cluster returns nil
PASS  attack1: NO orphan on c.Port() after normal quit
RESULT mode=attack1 failures=0
```

`attack2` — adopted cluster on a different port than `cfg.Port`, proving the `c.port()`
assertion (`attack2.log`):

```
PASS  attack2: first Start on 18894
PASS  attack2: read postgresql.conf
PASS  attack2: rewrote port to 18895
PASS  attack2: pg_ctl start on 18895
PASS  attack2: cluster listening on 18895
PASS  attack2: adopt Start with wrong cfg.Port
PASS  attack2: Adopted()==true
PASS  attack2: c.Port()==18895 from postmaster.pid
PASS  attack2: cfg.Port 18894 NOT the listener
PASS  attack2: real listener 18895 up pre-quit
PASS  attack2: Stop() on adopted cluster
PASS  attack2: NO orphan on c.port() (18895) after quit
RESULT mode=attack2 failures=0
```

## Live isolated-engine proof (exact commands + real output)

Script: `D:\Temp\opencode\virusai-008\live-frb.ps1` (start engine, crash, relaunch, CTRL_BREAK
clean quit, cleanup). Invoked with
`powershell.exe -NoProfile -ExecutionPolicy Bypass -File …\live-frb.ps1`.
Key output (`live-frb.result.log`):

```
PASS  go build ./cmd/virusai
== start engine (fresh cluster on 8892) ==
run1 engine pid: 23144
PASS  run1 engine up on 8890
PASS  run1 log: cluster STARTED
PASS  run1 fresh cluster listening on 8892
run1 postmaster pid: 17780
== CRASH: force-kill engine only (no clean quit), postmaster left detached ==
PASS  postmaster orphaned after crash (original bug reproduced)
ORPHAN postmaster pid after crash: 17780
== RELAUNCH: adopt the still-running cluster ==
run2 engine pid: 26552
PASS  run2 engine up on 8890
PASS  run2 log: cluster ADOPTED
PASS  run2 adopted cluster listening on 8892
== NORMAL QUIT: send CTRL_BREAK ... ==
```

`frb-run2.err` (adopted engine) confirms the clean shutdown path and no postmaster left behind:

```
[db] embedded PostgreSQL adopted (already running) on 127.0.0.1:8892 (data=...\data\pg)
VirusAI dev engine listening on 127.0.0.1:8890 (data=...\data, workers=3)
shutting down...
```

Post-quit state checked in a fresh shell (the script's own final lines were truncated because
`GenerateConsoleCtrlEvent(1,0)` also reached the launching shell — documented below):

```
PASS port 8890 released
PASS port 8891 released
PASS port 8892 released
live 8792 owning pid: 25428
PASS no harness postgres orphan
PASS temp data dir removed
```

## Orphan PID and cleanup action

- After the crash, the detached postmaster PID **17780** was orphaned on 8892 — expected: that
  is the original VAI-DB-03 behavior the crash produced.
- It was **not** left behind: the relaunched (adopted) engine stopped it via the deferred
  `cluster.Stop()` on the CTRL_BREAK normal quit. Final probe: no listener on 8892, no
  `postgres.exe` whose command line references `virusai-008`.
- `pg_ctl -D D:\Temp\opencode\virusai-008\data\pg stop -m immediate` was the standby cleanup
  in the script; it did not need to fire because B1 stopped the cluster cleanly. No
  `Stop-Process`-only cleanup was relied on for the cluster (the crash itself is an engine
  force-kill, which is the scenario under test).

## Stop conditions / environment notes (no bypass hunting)

1. Running all three harness scenarios in one process hung at the second `initdb` (cluster dir
   created but no `pg-password`/`server.log`). Fixed by running one scenario per process — a
   harness structure change, not a target bypass.
2. The harness's direct `pg_ctl start` initially hung because `CombinedOutput` waits on the
   detached daemon's inherited pipe; fixed by redirecting to a temp file like pgkit's
   `runDetached`.
3. `GenerateConsoleCtrlEvent(CTRL_BREAK, group=0)` is console-wide; it cleanly stopped the
   engine (log shows `shutting down...`, port 8892 gone) but also interrupted the PowerShell
   that launched the script, truncating the script's final PASS lines. Those lines were
   re-verified in a fresh shell (above). No tool-switching to hunt a bypass.

## Verdict

Both control and attack pass. A crash → adopt → normal quit leaves **no orphan listener** on
`c.port()` / 8892, the fresh-stop control is intact, and the live 8792 cluster (PID 25428)
was never stopped or written to. Outcome **B1** is confirmed.

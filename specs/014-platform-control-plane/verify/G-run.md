---
owner: builder (T-09)
created: 2026-11-19
status: partial
---

# G-run

Gate question (plan §9): Headless engine plus a fake bridge client; every family returns typed errors, no hang.

## Commands

Targeted headless suite, from `D:\Security\VirusHunt\VirusAI`:

```powershell
$env:GOMODCACHE='D:\Temp\gopath\pkg\mod'; $env:GOCACHE='D:\Temp\gocache'; $go="C:\Program Files\Go\bin\go.exe"
& $go test ./server/... -run 'TestBrowser|TestIDE|TestProxy|TestToolAudit|TestBridge|TestTerm|TestFSTools' -count=1
```

Full suite (for the coverage-limit statement below):

```powershell
& $go test ./... -count=1
```
(full raw output: `verify/full-suite-2026-11-19.txt`)

## Observed output (verbatim)

Targeted suite, `EXIT=0`:

```
ok  	github.com/abdelrhmansilem/virusai/server	4.362s
?   	github.com/abdelrhmansilem/virusai/server/ptysession	[no test files]
?   	github.com/abdelrhmansilem/virusai/server/toolaudit	[no test files]
?   	github.com/abdelrhmansilem/virusai/server/tools_browser	[no test files]
?   	github.com/abdelrhmansilem/virusai/server/tools_fs	[no test files]
?   	github.com/abdelrhmansilem/virusai/server/tools_ide	[no test files]
ok  	github.com/abdelrhmansilem/virusai/server/tools_proxy	0.145s
```

Per-family evidence from the family reports (all recorded exit 0):

| Family | Command (from family report) | Result |
|---|---|---|
| fs + workspace + audit | `go test ./server/... -run 'TestSafeJoin\|TestWorkspaceRoot\|TestFSTools\|TestToolAudit' -count=1 -v` (P01-T01-T07) | ok server, all PASS; 8/9-payload escape matrices, sentinel same-path, one-row-per-call |
| terminal | `go test ./server/ -run 'TestTerm\|TestPane' -count=1 -v` (T02) | ok server 20.047s, 8 PASS |
| proxy | `go test ./server/ -run 'TestProxy' -count=1 -v` with live PG (T03-T06) | ok server 16.653s, all PASS |
| bridge / auth | `go test ./server/... -run TestBridge -count=1` (T04) | ok server 30.716s, all PASS |
| browser | `go test ./server/... -run TestBrowser -count=1` (T05) | ok server 13.744s, 6 PASS |
| ide | `go test ./server/... -run TestIDE -count=1 -v` (T08) | ok server 5.802s, 5 PASS |
| integration | `go test ./server/... -run 'TestBrowser\|TestIDE\|TestProxy\|TestToolAudit\|TestBridge\|TestTerm\|TestFSTools' -count=1` (TINT) | ok server + ok tools_proxy, exit 0 |

Full suite: `go test ./... -count=1` → **EXIT=1**. See coverage limits.

## Verdict

**PARTIAL.** The targeted headless suite is green: every 014 tool family (fs, term, proxy, browser, ide, bridge) returns typed results and no test hangs. The bridge fake-client roundtrip is proven by `TestBridgeAcceptAndRoundtrip` and the Go↔TS E2E in G-auth.

The gate cannot be marked fully green because the whole-repo test run is RED, and because the "no hang" property is only exercised by unit-level fake clients, not by a live agent loop driving all families together under the global step budget.

## Coverage limits

- **Full suite is RED for out-of-scope reasons.** `go test ./... -count=1` exit 1. Failing packages: `agent` (symlink privilege in `TestOpenScanOutputConfinement` / `TestIngestScanOutputPG`; WebFetch dialer/redirect tests ending in `TARGET_APPROVAL_PENDING`), `db` (migration tests want versions 1–4 but `0009_context_system.sql` exists), `evidence` (`Access is denied` on blob sync), `guard` (approval hook "the hook is still waiting" timeouts), `server` (`TestAuthInitFailsClosedWhenDataSourceUnavailable` nil `loginLimiter` panic at `login_limit.go:50`). **No failing test name contains any 014 tool name** (`fs_`, `term_`, `proxy_`, `browser_`, `ide_`, `Bridge`, `ToolAudit`, `Workspace`, `Sentinel`, `TargetGate014`). This is a coverage limit for phase 014, **not** a 014 pass — the repo is not green end to end.
- "No hang" is bounded by Go's default test timeout in unit tests; a real agent loop with the global step budget was not run headlessly end to end.
- These are headless/unit runs with fake callers and injected gates. Live Electron CDP roundtrips and the scripted SC-002 login are not covered here (see G-ship).

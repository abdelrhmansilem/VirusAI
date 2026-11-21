---
owner: builder (T-09)
created: 2026-11-19
status: green
---

# G-auth

Gate question (plan §9): Bridge rejects no-token, wrong-token, non-loopback, second socket.

## Commands

From `D:\Security\VirusHunt\VirusAI`:

```powershell
$env:GOMODCACHE='D:\Temp\gopath\pkg\mod'; $env:GOCACHE='D:\Temp\gocache'; $go="C:\Program Files\Go\bin\go.exe"
# DB-backed verbose run (password read from file, never printed):
$pw=(Get-Content "$env:APPDATA\VirusAI\data\pg\pg-password" -Raw).Trim()
$env:VIRUSAI_PG_DSN="postgres://virusai:$pw@127.0.0.1:8792/virusai?sslmode=disable"
& $go test ./server/... -run TestBridge -count=1
& $go test ./server/ -run TestBridge -count=1 -v
```

## Observed output (verbatim, trimmed to relevant lines; password redacted, none appeared)

Non-verbose suite, `EXIT=0`:

```
ok  	github.com/abdelrhmansilem/virusai/server	3.924s
?   	github.com/abdelrhmansilem/virusai/server/tools_proxy	0.140s [no tests to run]
```

Verbose suite, `EXIT=0` — the four required reject cases plus hardening cases:

```
=== RUN   TestBridgeAuthRejections
=== RUN   TestBridgeAuthRejections/missing_token
=== RUN   TestBridgeAuthRejections/wrong_token
=== RUN   TestBridgeAuthRejections/non-loopback_peer
=== RUN   TestBridgeAuthRejections/spoofed_X-Forwarded-For
=== RUN   TestBridgeAuthRejections/spoofed_Host
=== RUN   TestBridgeAuthRejections/spoofed_Forwarded_header
=== RUN   TestBridgeAuthRejections/token_in_query_string
--- PASS: TestBridgeAuthRejections (1.13s)
    --- PASS: TestBridgeAuthRejections/missing_token (0.00s)
    --- PASS: TestBridgeAuthRejections/wrong_token (0.00s)
    --- PASS: TestBridgeAuthRejections/non-loopback_peer (0.00s)
    --- PASS: TestBridgeAuthRejections/spoofed_X-Forwarded-For (0.00s)
    --- PASS: TestBridgeAuthRejections/spoofed_Host (0.00s)
    --- PASS: TestBridgeAuthRejections/spoofed_Forwarded_header (0.00s)
    --- PASS: TestBridgeAuthRejections/token_in_query_string (0.00s)
=== RUN   TestBridgeAcceptAndRoundtrip
--- PASS: TestBridgeAcceptAndRoundtrip (1.24s)
=== RUN   TestBridgeRejectsSecondSocket
--- PASS: TestBridgeRejectsSecondSocket (1.13s)
=== RUN   TestBridgeInFlightFailsFastOnDisconnect
--- PASS: TestBridgeInFlightFailsFastOnDisconnect (1.14s)
=== RUN   TestBridgeTokenFileModeAndDeletion
--- PASS: TestBridgeTokenFileModeAndDeletion (0.02s)
=== RUN   TestBridgeTokenNeverLogged
--- PASS: TestBridgeTokenNeverLogged (1.13s)
=== RUN   TestBridgeErrorCode
--- PASS: TestBridgeErrorCode (0.00s)
PASS
ok  	github.com/abdelrhmansilem/virusai/server	9.807s
```

From T04-report.md (captured at T-04, not re-runnable in a headless note — the TS client is a temporary overlay, not a repo file):

- Four required reject cases PASS: missing token 401, wrong token 401, non-loopback peer 403, second socket 409. Subtests above additionally prove spoofed X-Forwarded-For / Host / Forwarded and token-in-query all rejected 403.
- Token file: 64 hex chars, mode 0600 (POSIX; owner r/w on Windows), JSON `token` field matches, file removed, second removal no-op — `TestBridgeTokenFileModeAndDeletion` PASS (re-run above).
- Token never logged — `TestBridgeTokenNeverLogged` PASS (re-run above).
- E2E Go↔TS client (real `Server.Handler()` + compiled `bridge.ts` in a spawned Node process):
  ```
  TS client connected and handler registered
  E2E_RESULT={"echoed":{"n":7}}
  --- PASS: TestBridgeE2ETSClientOverlay (4.21s)
  ```

## Verdict

**GREEN.** All four required reject primitives PASS in a fresh run, plus second-socket 409, token-file mode/deletion, token-never-logged and in-flight fail-fast. The Go↔TS E2E roundtrip is recorded in T04-report.md.

## Coverage limits

- The literal 30-second per-call timeout boundary and the `ctx.Done()` branch were not waited out in T-04 (documented there) and are not exercised here.
- The E2E Go↔TS proof is cited from the T-04 report; its overlay test is not a checked-in file, so this note cannot re-run that exact command. The engine-side roundtrip (`TestBridgeAcceptAndRoundtrip`) *was* re-run and passed.
- Auth rejection checks are at the WS handshake. This does not prove the packaged desktop connects or that the token file path agrees with the engine's `-data` in production (see G-ship, T-04 assumption).
- No browser/CDP op is exercised — that is T-05/G-ship.

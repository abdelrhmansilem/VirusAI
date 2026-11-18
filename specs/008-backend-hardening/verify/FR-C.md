# FR-C verify — notify delivery validates its target, not its proxy

---
owner: builder (P008-FRC)
created: 2026-11-17
updated: 2026-11-17
status: done
---

## Outcome taken

**C1 (preferred) — `notifyTransport.Proxy = nil`.** No operational requirement exists in this
codebase to honour a system proxy for notifications; the transport's own comment already states
"IM pushes go direct" and deliberately avoids the global egress proxy (`GlobalProxy`, untouched).
Clearing `Proxy` makes the dialer's `Control` hook (`blockInternalDial`) see the **resolved
delivery target** instead of the proxy address, so a target that resolves to `169.254.169.254`
is refused at dial time. C2 (keep proxy, resolve-and-guard the target) was **not** used. No
localhost-proxy exemption was added to the target allowlist.

Change: `notify/http.go`, in `notifyTransport`, after `clone := t.Clone()` — `clone.Proxy = nil`
plus a comment naming the target-vs-proxy distinction. The stale "keeps … proxy" wording in the
constructor comment was corrected. `httpClient` keeps the same transport; no other channel and
no `GlobalProxy` change.

## Control vs attack diff

All sinks are local: `httptest` HTTP servers and an in-process UDP DNS responder. `NO_PROXY` /
`no_proxy` are cleared in both cases. The receiver is addressed by a **hostname** resolved via
the in-process DNS responder — a literal `127.0.0.1` would be unconditionally exempted by Go's
`ProxyFromEnvironment` and make the control vacuous.

| | Control | Attack |
|---|---|---|
| `HTTP(S)_PROXY` | proxy-sink httptest URL | same proxy-sink httptest URL |
| `VIRUSAI_NOTIFY_ALLOW_LOCAL` | `1` (in-scope receiver) | `""` (escape hatch cleared) |
| Target | `receiver.internal.test:<port>` → 127.0.0.1 (fake DNS) | `metadata.internal.test` → 169.254.169.254 (fake DNS) |
| C1 result | delivery succeeds; receiver hit; proxy sink **0** hits | refused at dial time; error names the guard + `VIRUSAI_NOTIFY_ALLOW_LOCAL`; **no** body marker, **no** `HTTP 4xx/5xx` snippet; proxy sink **0** hits; no target connection |
| Buggy code result (negative control) | delivery hijacked by proxy → `peer server error (HTTP 502): PROXY-SINK-BODY-MUST-NOT-APPEAR` reaches the error/last_error surface | refused too (loopback proxy sink is itself blocked by the guard), so the control row is the discriminating diff |

The last_error guarantee: `dingTalkChannel.Send` returns the `doJSON` error verbatim
(`notify/dingtalk.go:89-92`); that string is what the delivery worker persists to
`notification_deliveries.last_error`. A dial-time refusal happens before `doJSON` reads any
response, so `snippet(raw)` (the only body-to-last_error path, `notify/http.go:204-209`) cannot
run. The attack test asserts the returned error contains neither the proxy sink's unique body
marker nor any `HTTP 4`/`HTTP 5` status snippet.

## Exact commands and real output

Baseline (before change):

```
$ $go test ./notify
ok  	github.com/abdelrhmansilem/virusai/notify	0.670s
EXIT=0
```

New tests, targeted verbose run:

```
$ $go test ./notify -run 'TestNotifyTransportProxyIsNil|TestNotifyDeliveryControlIgnoresProxyEnv|TestNotifyDeliveryAttackRefusesMetadataTargetWithProxyEnvSet|TestBlockInternalDialRejectsMetadataResolvedTarget' -v
=== RUN   TestNotifyTransportProxyIsNil
--- PASS: TestNotifyTransportProxyIsNil (0.00s)
=== RUN   TestNotifyDeliveryControlIgnoresProxyEnv
--- PASS: TestNotifyDeliveryControlIgnoresProxyEnv (0.03s)
=== RUN   TestNotifyDeliveryAttackRefusesMetadataTargetWithProxyEnvSet
--- PASS: TestNotifyDeliveryAttackRefusesMetadataTargetWithProxyEnvSet (0.00s)
=== RUN   TestBlockInternalDialRejectsMetadataResolvedTarget
--- PASS: TestBlockInternalDialRejectsMetadataResolvedTarget (0.00s)
PASS
ok  	github.com/abdelrhmansilem/virusai/notify	0.267s
EXIT=0
```

Full suite after change:

```
$ $go test ./notify -count=1 -v
... (all existing tests PASS plus the four FR-C tests above)
PASS
ok  	github.com/abdelrhmansilem/virusai/notify	0.550s
LASTEXIT=0
```

Flakiness check on the two fake-DNS tests:

```
$ $go test ./notify -count=10 -run 'TestNotifyDeliveryControlIgnoresProxyEnv|TestNotifyDeliveryAttackRefusesMetadataTargetWithProxyEnvSet'
ok  	github.com/abdelrhmansilem/virusai/notify	0.292s
EXIT=0
```

Negative control — `clone.Proxy = nil` temporarily replaced with
`clone.Proxy = http.ProxyFromEnvironment` (the exact pre-fix behaviour), tests run, then source
restored from a byte-identical backup (`restored_has_c1=True`):

```
=== NEGATIVE CONTROL: bug reintroduced (Proxy = ProxyFromEnvironment) ===
=== RUN   TestNotifyTransportProxyIsNil
    ssrf_test.go:241: FR-C C1: notifyTransport.Proxy must be nil so blockInternalDial sees the delivery target, not the proxy
--- FAIL: TestNotifyTransportProxyIsNil (0.00s)
=== RUN   TestNotifyDeliveryControlIgnoresProxyEnv
    ssrf_test.go:306: FR-C control: in-scope delivery should still succeed: peer server error (HTTP 502): PROXY-SINK-BODY-MUST-NOT-APPEAR
--- FAIL: TestNotifyDeliveryControlIgnoresProxyEnv (0.01s)
=== RUN   TestNotifyDeliveryAttackRefusesMetadataTargetWithProxyEnvSet
--- PASS: TestNotifyDeliveryAttackRefusesMetadataTargetWithProxyEnvSet (0.00s)
FAIL
NEGCTRL_EXIT=1
=== restored C1 source ===
restored_has_c1=True
```

This proves the new tests are not vacuous: reintroducing the proxy makes delivery hijack through
the proxy and leak its 502 body into the error, which is the last_error leak described in FR-C.

Environment for every `go` command:

```
$env:GOMODCACHE='D:\Temp\gopath\pkg\mod'; $env:GOCACHE='D:\Temp\gocache'
$go = 'C:\Program Files\Go\bin\go.exe'   # go version go1.27.0 windows/amd64
```

## Stop conditions / scope

- **No live isolated check was run.** Reproducing the attack against the engine process would
  require an OS-level DNS override for `metadata.internal.test` (a write outside the allowed
  output files) or a proxy that actually connects to `169.254.169.254` (a real target —
  forbidden). The task explicitly allows a read-only unit proof; the in-process DNS responder
  reproduces `a hostname that passes config-save validation but resolves to the metadata IP at
  dial time` hermetically. No bypass was hunted.
- No scanner, no brute force, no external host. All sinks are `httptest` + local UDP DNS.
- No change to `GlobalProxy` or any other notify channel; no `web/**`, `desktop/**`, earlier
  phases, or other FR files; no commit.

## Isolation proof (read-only)

Read-only probe after the work — live instance never restarted, reconfigured, migrated, read for
its DSN, or written to:

```
=== live ports 8790/8791/8792 (read-only) ===
LocalAddress  LocalPort  State   OwningProcess
127.0.0.1     8792       Listen  25428
127.0.0.1     8791       Listen  17208
127.0.0.1     8790       Listen  17208
=== isolated ports 8890/8891/8892 (should be none) ===
none listening on 8890/8891/8892
=== no orphan postgres I started under virusai-008 ===
no virusai-008 data/pg dir (no cluster was created)
```

The live cluster on 127.0.0.1:8792 is still listening (PID 25428); no second engine or cluster
was ever started, so there is nothing to clean up.

## Notes / assumptions most likely to break

- Reproducibility artifacts (throwaway, outside the repo):
  `D:\Temp\opencode\virusai-008\negative-control.ps1` (bug-reintroduce / restore script),
  `http.go.c1bak` (byte-identical pre-run backup), and `orig-http.go` / `orig-ssrf.go` (HEAD
  copies used for the line-ending check). No live-cluster data dir was ever created.
- HEAD discrepancy: the task names HEAD `6af8c52`; actual HEAD is its child `ec4dfc4`.
  `git diff --stat 6af8c52 ec4dfc4 -- notify/` is empty, so the code under test is identical.
  The only pre-existing uncommitted change (`run-desktop.bat`) and the untracked plan/tasks files
  are not mine and were left untouched.
- The fake-DNS helper swaps the global `net.DefaultResolver` and restores it with `defer`; the
  FR-C tests are deliberately non-parallel. If a future test runs these in parallel, the resolver
  swap would race.
- The fake-DNS helper assumes a pure-Go resolver (`PreferGo: true`) and a minimal DNS A response;
  verified stable across 10 repeated runs on this machine (Go 1.27.0, Windows).

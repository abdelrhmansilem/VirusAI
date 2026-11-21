---
owner: builder (T-09)
created: 2026-11-19
status: green
---

# G-scope

Gate question (plan §9): Out-of-scope host refused by browser, send, replay; capture store count zero.

## Commands

From `D:\Security\VirusHunt\VirusAI`, with the live embedded PostgreSQL up:

```powershell
$env:GOMODCACHE='D:\Temp\gopath\pkg\mod'; $env:GOCACHE='D:\Temp\gocache'; $go="C:\Program Files\Go\bin\go.exe"
$pw=(Get-Content "$env:APPDATA\VirusAI\data\pg\pg-password" -Raw).Trim()
$env:VIRUSAI_PG_DSN="postgres://virusai:$pw@127.0.0.1:8792/virusai?sslmode=disable"
& $go test ./server/ -run 'TestProxyOutOfScopeZeroRowsPG|TestProxyDefaultGateRefusesBeforeSend|TestBrowserNavigateGateBeforeOp|TestBrowserNavigateSameCodeAsProxySend' -count=1 -v
```

## Observed output (verbatim; password redacted, none appeared)

`EXIT=0`:

```
=== RUN   TestBrowserNavigateGateBeforeOp
--- PASS: TestBrowserNavigateGateBeforeOp (0.00s)
=== RUN   TestBrowserNavigateSameCodeAsProxySend
--- PASS: TestBrowserNavigateSameCodeAsProxySend (0.00s)
=== RUN   TestProxyDefaultGateRefusesBeforeSend
--- PASS: TestProxyDefaultGateRefusesBeforeSend (0.00s)
=== RUN   TestProxyOutOfScopeZeroRowsPG
2026/11/19 15:15:07 [pg] database config source: environment variable VIRUSAI_PG_DSN
2026/11/19 15:15:07 [secrets] at-rest encryption ready; backfill encrypted 0 plaintext value(s)
2026/11/19 15:15:07 [egress] noise profile: off
2026/11/19 15:15:07 [mcp] browser MCP capture proxy configuration removed
--- PASS: TestProxyOutOfScopeZeroRowsPG (0.26s)
PASS
ok  	github.com/abdelrhmansilem/virusai/server	4.273s
```

## What each PASS proves (from the family reports)

- **SC-005 zero-row capture proof — `TestProxyOutOfScopeZeroRowsPG` (live PG):** a real `exact_domain` block rule is inserted and a real `intercept.Interceptor` runs; both `proxy_send` and `proxy_replay` are refused with `TARGET_RULE_BLOCKED`, the stub sender is called **0** times, and the counting capture store records **0** rows (T03-T06 report step 7). The live PG run here confirms the test executes and passes against the real database (`[pg] database config source: environment variable VIRUSAI_PG_DSN`).
- `TestProxyDefaultGateRefusesBeforeSend` (DB-free, gate left nil → real `intercept.GateRenderedURL`): both tools refused with `TARGET_GATE_UNAVAILABLE`, sender 0, capture rows 0.
- `TestBrowserNavigateGateBeforeOp`: spy gate returns `TARGET_RULE_BLOCKED`, fake caller sees **0 ops**.
- `TestBrowserNavigateSameCodeAsProxySend`: with the real default gate, both `browser_navigate` and `proxy_send` refuse with `TARGET_GATE_UNAVAILABLE`; navigate sends 0 ops — same code path, no second gate implementation.

## Verdict

**GREEN.** Browser, send and replay are all refused for an out-of-scope host, with a live-PG PASS for the zero-row capture-store assertion and 0 ops/sends in the headless cases.

## Coverage limits

- The `-v` output shows PASS, not the internal assertion values. The specific code (`TARGET_RULE_BLOCKED` / `TARGET_GATE_UNAVAILABLE`) and the 0/0 counts are the test assertions documented in T03-T06 and T05 reports; the captured output proves those tests ran and passed, not a printed dump of the counts.
- The live-PG proof uses a **globally-created** `exact_domain` rule with an empty scope (`TaskID` empty). A non-numeric task scope fails closed before `BlockRules` is read; that was the root cause fixed in T03-T06, not a weakening of the assertion.
- Refusal is tested at the tool/handler layer. A fully packaged browser driving `browser_navigate` against a live page is G-ship.
- `proxy_decide action="edit"` is deliberately unsupported (typed error), not a scope gate case; no live edit-pending handler exists (TINT).

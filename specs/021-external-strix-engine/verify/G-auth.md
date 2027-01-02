---
owner: builder (T028)
created: 2027-01-02
status: green
---

# G-auth

Gate question (plan §9): nothing reaches the engine without passing the capability gate, the policy, the scope assertion and the lab allowlist - and when the capability is off, there is no tool to reach for.

## Commands

```bash
export VIRUSAI_PG_DSN='postgres://virusai@127.0.0.1:55433/virusai_test?sslmode=disable'
go test -count=1 ./server \
  -run 'TestStrixPolicy|TestAuthorizeStrix|TestStrixScan|TestToolsNotRegistered|TestToolsRegistered|TestRegistrationFailsClosed|TestDisablingUnregisters|TestStrixSettingsWrite|TestLabAllowlist' -v
```

## Observed output (verbatim, trimmed)

```
--- PASS: TestLabAllowlistEmptyAuthorizesNothing (0.00s)
--- PASS: TestLabAllowlistPrivateAddressesAreNotImplicit (0.00s)
--- PASS: TestLabAllowlistExactHostsAndCIDRs (0.00s)
--- PASS: TestLabAllowlistRefusesEntriesItCannotHonour (0.00s)
--- PASS: TestStrixPolicyRefusesEveryTool (0.00s)
--- PASS: TestStrixPolicyLabOnlyAllowsEveryTool (0.00s)
...
PASS
ok  	github.com/abdelrhmansilem/virusai/server	1.349s
```

20 `--- PASS` lines, 0 `--- FAIL`, exit status 0.

## What the cases hold

- **Off by default, and off means absent.** `TestToolsNotRegisteredWhenDisabled` asserts no enabled `strix` registry row exists, so the agent's assembly has nothing to expand into `mcp__strix__*`. A tool that does not exist cannot be called and cannot refuse late.
- **`blocked` refuses every one of the five tools**, and `proxied` refuses rather than quietly running direct: `TestStrixPolicyRefusesEveryTool`.
- **The scope assertion is required before anything runs** (`TestStrixBridgeScanStartRequiresScopeAssertion`), and the scan gate refuses with zero preflight probes for every refusal case - so "no subprocess started" is counted, not assumed.
- **A private or reserved address is not implicitly local**: it is refused unless it is on the stored allowlist, and the refusal names the kind of address.
- **One allowlist, two readers**: the Go gate reads the stored rows and the bridge reads a file, so the file is a projection of the store written on registration and again before every start - a removed entry is not served from a stale file.
- **Fail closed on registration**: no bridge script, no interpreter, no run root, or a config the normaliser refuses registers nothing, and an enabled row that can no longer be rebuilt is disabled rather than left expanding (`TestRegistrationFailsClosedWhenTheConfigBreaks`).
- **Enabling is a write and only a write**: `TestStrixSettingsWriteRegistersTheBridge` drives `PUT /api/settings/strix` and asserts the registry follows in the same request; `TestStrixSettingsWriteRefusesAnUnknownPolicy` asserts a refused write stores nothing.

## What this does not prove

The five tools reach the bridge's own gates; the Go-side `authorizeStrixTool` has a caller in `authorizeStrixScan`, but **no production path calls the scan gate that would** - `strixScanGate` is itself unwired until T010-T014. Until then the fence that actually guards a subprocess is the bridge's, and this document says so rather than claiming two fences where one exists.

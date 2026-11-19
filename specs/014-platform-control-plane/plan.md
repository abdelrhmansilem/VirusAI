# Implementation Plan: 014 Platform Control Plane

**Spec**: `spec.md` | **Status**: draft | **Owner**: chief (plan), builder (execution)

## 1. Shape

Five tool families, one gate, one audit path. Each family is a package with a register function; the server assembles the enabled set per agent from the binding table at run start, exactly the way host tools are assembled today (`server/orchestration.go:68`, `server/manager.go:891`).

| Family | Transport | Risk | Slice |
|---|---|---|---|
| `fs_*` + Bash cwd | in-process, resolver from 015 | path escape | S1 |
| `term_*` | engine WebSocket `/api/pty` | command execution | S1 |
| `proxy_*` | existing REST handlers | target touch | S2 |
| `browser_*` | loopback bridge to Electron main, CDP inside | target touch + UI | S3 |
| `ide_*` | renderer event via engine | low | S4 |

S1 and S2 are useful without the desktop runtime, so the phase delivers value before the hardest slice lands.

## 2. The bridge

The engine cannot reach into the desktop, so the desktop dials the engine.

1. Engine starts, mints `runToken` (32 random bytes) and writes it to `<data>/bridge.json` with mode 0600.

2. Desktop main reads it, opens `ws://127.0.0.1:<engine>/api/desktop-bridge` with `Authorization: Bearer <runToken>` and a loopback `Host` check.

3. The socket is the only channel. Every `browser_*` call is a request envelope `{id, op, args}` with a response or an error, 30s timeout.

4. The engine refuses a second bridge while one is live, and refuses a bridge from a non-loopback peer.

5. On disconnect every in-flight call fails fast with `desktop_unavailable`; the family stays registered so the model sees the real error once, not a missing tool.

Token handling: constant-time compare, no query string, never logged. The file is deleted on shutdown.

## 3. Browser ops

Implementation sits in `desktop/src/main/browser-bridge.ts` and drives the existing tabs from `desktop/src/main/browser.ts` through `webContents.debugger.attach("1.3")`.

| Op | CDP |
|---|---|
| navigate | `Page.navigate`, wait `Page.frameStoppedLoading` |
| click | resolve selector or coordinates, `Input.dispatchMouseEvent` |
| type | `Input.insertText` (not per-key events) |
| key | `Input.dispatchKeyEvent` |
| dom | `Runtime.evaluate` with a bounded serialiser |
| text | `Runtime.evaluate` `document.body.innerText`, capped |
| console | buffered `Runtime.consoleAPICalled` per tab, ring buffer 500 |
| network | buffered `Network.requestWillBeSent` and `responseReceived`, ring buffer 500 |
| screenshot | `Page.captureScreenshot`, downscale to 1568px long edge, JPEG q80 |
| tabs | list, create, close, select |

Failure modes: no tab, detached debugger, navigation blocked by the gate, page crashed. Each maps to one error code; none throws through the tool layer.

## 4. Terminal

`server/pty_api.go` already owns the session lifecycle. Extract the session manager behind an interface (`pty.Sessioner`) so the agent tools and the WebSocket handler share one implementation instead of two.

- `term_open(cwd?)` creates a session bound to `task_id`; cwd defaults to the resolved root and is refused if outside it.

- `term_run(session, command, timeout)` writes and reads until the shell prompt or the timeout.

- `term_read(session, since)` returns buffered output with actor tags.

- `term_resize`, `term_close`.

- Output is capped per call (64 KB) with explicit truncation markers.

## 5. Proxy

The REST surface already exists (`/api/tasks/{id}/intercept-rules`, `/api/traffic/*`). This slice adds the tool wrappers plus the two operations that have no REST path today: replay with edits and raw send.

- `proxy_pending`, `proxy_inspect`, `proxy_decide(allow|deny|edit)`, `proxy_rules_*` map to existing handlers.

- `proxy_replay(exchange_id, overrides)` clones the request, applies overrides, sends it through the same client path as the operator replay, and stores a new exchange.

- `proxy_send(raw)` parses raw HTTP, runs the scope gate, sends, stores.

- All of them call `intercept/target_gate.go` before any write to the network. A tool that cannot prove the gate ran does not ship.

## 6. Tool registration

`agent/toolcatalog.go` already has seeds and a DB override. Add the new names to the seeds with a default binding per agent key:

| Agent | fs | term | proxy | browser | ide |
|---|---|---|---|---|---|
| mainagent | yes | yes | yes | yes | yes |
| planner | read-only fs | no | read-only proxy | no | no |
| worker | yes | yes | yes | yes | yes |
| reporter | read-only fs | no | read-only proxy | screenshot only | yes |

Bindings are rows, not prompt text, so phase 016 can add a validator role that has no exploitation tools without touching code.

## 7. Audit

One wrapper wraps every registered tool: start timestamp, tool name, task id, actor, derived target, outcome, duration, error code. It writes to `activity`. A failed write must not fail the tool, but it must log loudly; the coverage test in SC-004 runs with the write enabled and asserts 100 percent.

## 8. Security analysis

- **Bridge auth**: token file mode 0600, loopback peer check, constant-time compare, one live socket, no token in logs or activity rows.

- **Confused deputy**: the desktop never acts on a request that did not come from the engine socket; the token is the only accepted identity, and a request carries the engine task id so a stolen tool call cannot be replayed by the renderer.

- **Scope**: three target-touching families (browser, proxy send, proxy replay) share one gate function. The deny test asserts zero rows in the capture store, not just a non-200 response.

- **Prompt injection to action**: a page the agent reads can contain instructions. Mitigation is structural: the gate is not model-controlled, the activity log is not writable from the tool side, and destructive calls are recorded with the page URL that preceded them so a human can audit the chain.

- **Screenshot exfiltration**: images stay local; nothing leaves the machine except the configured provider call, which is the product contract.

- **Runaway loops**: per-tool budget plus a global step budget; both are constants with tests.

## 9. Tests and gates

| Gate | Evidence |
|---|---|
| G-build | `go build ./...`, desktop `tsc --noEmit` |
| G-run | headless engine plus a fake bridge client; every family returns typed errors, no hang |
| G-auth | bridge rejects no-token, wrong-token, non-loopback, second socket |
| G-scope | out-of-scope host refused by browser, send, replay; capture store count zero |
| G-evidence | activity coverage 100 percent over the scripted run |
| G-ship | packaged desktop: agent logs in on a local page, operator watches, screenshot attached |

Unit: `server/bridge_test.go`, `server/fs_tools_test.go`, `server/term_tools_test.go`, `server/proxy_tools_test.go`, `agent/toolcatalog_binding_test.go`.

## 10. Risks

| Risk | Mitigation |
|---|---|
| Desktop bridge becomes a second API surface with weaker auth | one socket, one token, loopback only, tests for all four reject cases |
| CDP attach breaks on an Electron upgrade | the bridge is pinned to `1.3` and the op layer has contract tests against a local page |
| PTY refactor regresses the existing terminal pane | the pane keeps its protocol; a compatibility test replays the current message shapes |
| Agent burns tokens on screenshots | downscale, cap, and a per-run image budget |
| Proxy tools make destructive actions easy | decisions and replay are audit rows with task id; a per-run rate limit applies |

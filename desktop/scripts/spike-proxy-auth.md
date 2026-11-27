# T003 spike — does Chromium send Proxy-Authorization from proxy URL userinfo?

## Question

`BrowserTabs.setProxy` (desktop/src/main/browser.ts) sets

```
proxyRules: http://virusai-pace:<taskID>@127.0.0.1:<port>
```

The engine's recording proxy (traffic/pace.go) attributes a connection to a task by
reading `Proxy-Authorization` on the first request of that connection and then
deletes it. If Chromium does NOT emit `Proxy-Authorization` from the userinfo in
`proxyRules`, task attribution (and pacing) silently never fires, the proxy is
effectively unattributed, and every browser request hits the fail-closed scope
gate with no task → browser capture unusable.

Fallback under evaluation: a per-task loopback listener (one port per task, no
auth needed) so attribution is by destination port rather than a header.

## Harness attempted

File: `D:\Temp\opencode\spike\main.js` (throwaway, not in repo). Electron 45.3.3.
A local HTTP server logged `Proxy-Authorization` on both normal requests and
CONNECTs; `session.setProxy` was pointed at it with the `virusai-pace:task123`
userinfo; then `net.request` to http://example.com/ was issued.

## Observed result

- Run 1 (port 9876): server listened, but `session.setProxy` rejected with
  "Session can only be received when app is ready" because `server.listen`
  completed before `app.whenReady()` (harness bug). No request issued.
  Left an Electron process holding 9876; killed during cleanup.
- Run 2 (port 9876): same port still held by the leaked process from run 1 →
  `listen EADDRINUSE 127.0.0.1:9876` (uncaught exception, visible dialog).
- Run 3 (port 9877): `HARNESS_LISTENING 9877` printed; then the process hung
  at `session.setProxy` (never reached `HARNESS_PROXY_SET`), so no request was
  ever issued and no `Proxy-Authorization` was observed.
- No run ever printed `HARNESS_PROXY_SET`, `HARNESS_RESPONSE`, or
  `HARNESS_SAW_PROXY_AUTH`.

## Verdict: UNVERIFIED

The harness never completed a single attributed request, so we cannot state
whether Chromium sends `Proxy-Authorization` for `http://user:pass@host:port`
proxy rules. No production conclusion may be drawn from it.

## Recommendation (for the product, NOT implemented here)

Do not rely on Chromium emitting `Proxy-Authorization` from proxy URL userinfo
until verified. The per-task loopback listener fallback is the safer default:
attribution becomes a property of the destination port, which Chromium honours
unambiguously, and removes the dependency on an undocumented header-emission
behaviour. If the team wants to keep the single-port design, rerun this spike
with `session.setProxy` awaited strictly inside `app.whenReady()` (fixed in the
throwaway harness) and capture `Proxy-Authorization` on a CONNECT to a real
upstream.

## Cleanup

All Electron processes whose command line contained the spike path were
terminated; ports 9876/9877 have no listener. Harness updated to use a random
port per run and fail fast. No production code changed.
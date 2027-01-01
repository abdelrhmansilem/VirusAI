# Manual check - does the browser pane record attributed traffic?

The 0.1.0-beta failure this replaces: the pane was disabled in the UI, and its
proxy rule carried userinfo (`http://virusai-pace:<taskID>@127.0.0.1:8791`),
which Chromium rejects outright - so even with the pane enabled, every request
died before the proxy and nothing was recorded. Both causes are gone: the rule
carries no credentials, the proxy answers a 407 challenge, and the desktop
answers it with the pace marker.

Run this on the build you are testing (installer or the unpacked folder).

**Before step 3 works, the pane has to be on.** `BROWSER_PANE_DISABLED` in
`web/src/components/ide/browser-pane.tsx` is still `true`: 0.1.0-beta shipped the
pane off by the owner's call (2026-11-21), and turning a feature on is the
owner's decision, not a side effect of fixing the proxy. What this branch changes
is the part that made the pane unusable when it is on; the flag stays where the
owner put it until they say otherwise.

## Steps

1. Start VirusAI and finish the login. Open a task (any task), and in that
   task's scope add `example.com`.
2. Open **Proxy Workbench** from the sidebar. Turn traffic capture **on**.
   In the "Attribute traffic to" selector pick the task from step 1. The label
   under it must read `Attributing to Task <id>`.
3. Open the **browser** pane (Security Browser). The shield button on the left
   of the address bar reads `DIRECT` and the pane browses normally.
4. Press the shield once. It must switch to `PROXIED :8791`.
5. Load `https://example.com`. The page renders.
6. Open **Traffic**. The request appears in the list, stamped with the task id
   from step 2. `GET /api/proxy/stats` (or the counters on the Proxy page) shows
   the recorded count going up.

## What failure looks like, so it is not mistaken for success

- Shield refuses to switch and the pane shows
  "Select a proxy attribution task in Proxy Workbench before enabling browser
  capture." - step 2 was skipped; the pane is not broken.
- The page fails with `ERR_BLOCKED_BY_CLIENT` and Traffic stays empty - the
  proxy rule is wrong again (credentials back in `proxyRules`); check
  `desktop/src/main/proxy-auth.ts`.
- The page shows a `403` page saying "Request blocked by scope gate" with
  `no task attribution` - the challenge was not answered; the desktop login
  handler did not supply the marker (check the `app.on('login')` wiring).
- The page shows a 403 naming `host not in task scope` - step 1's scope is
  missing `example.com`; the gate is working as intended.

## Automated evidence already recorded

Electron 45.3.3 under xvfb against the real engine proxy, with a loader that
allows `127.0.0.1` only for `task-A`:

- `app.on('login')` fired with `{"isProxy":true,"host":"127.0.0.1","port":8791,"scheme":"basic"}`
  and answered `virusai-pace`.
- The page loaded through the proxy: `target-ok path=/`.
- Engine: `recorded=1 blocked=3 last_reason="no task attribution"`; the three
  refusals are Chromium's own background connections (time sync,
  `redirector.gvt1.com`), correctly refused.

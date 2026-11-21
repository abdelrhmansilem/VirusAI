---
owner: builder (T-09)
created: 2026-11-19
status: blocked
---

# G-ship

Gate question (plan §9): Packaged desktop — agent logs in on a local page, operator watches, screenshot attached.

## Commands

None run. This gate requires a packaged Electron desktop plus a GUI/CDP session; no such run was performed, and T-09 performs evidence capture only (no code change, no live desktop action).

## Observed output (verbatim)

```
(NONE — no packaged-desktop run was executed; there is no output to quote.)
```

Cited from family reports as the explicit untested boundary:

- T05-report.md: "Desktop CDP contract test against a local page is NOT executed... needs a GUI/Electron runtime and a test page... G-run/G-ship must run the scripted-login scenario (SC-002) on a packaged desktop." "Untested: live Electron `debugger.attach("1.3")` / CDP command round-trips, the two ring buffers under real traffic, the ... screenshot ... and the scripted-login SC-002 scenario."
- TINT-report.md §8: "Live Electron `debugger.attach("1.3")` / CDP round-trips, ring buffers under real traffic, screenshot bytecode and the scripted-login SC-002 scenario still need a packaged desktop."
- T04-report.md: "Untested: ... any browser/CDP op (T-05); a packaged Electron build."

## Verdict

**BLOCKED.** No packaged Electron run, no SC-002 scripted login, no live CDP/screenshot proof. The gate cannot be evidenced in a headless note.

## Manual steps still required

To close G-ship, an operator must, on this machine:

1. Build/package the Electron desktop (`desktop/`), not just `tsc --noEmit`.
2. Launch the packaged desktop together with the engine (`cmd/virusai`) using a clean data dir; confirm the desktop bridge connects (token file written and consumed) and browser ops register.
3. Stand up a local login page (local HTTP page) and, in a real agent run, drive `browser_navigate` → the page, `browser_type` credentials, and submit the login — the SC-002 scripted-login scenario.
4. Have the operator watch the run live in the desktop UI (bridge/pane activity visible).
5. Attach a `browser_screenshot` result: verify the downscaled JPEG is produced, saved locally, and attached to the evidence bundle.
6. Capture the run output/log and the screenshot path into the evidence bundle. Until steps 1–6 are done with captured output, G-ship stays blocked and no ship claim may be made.

## Coverage limits

- G-build (tsc) and G-auth (bridge handshake) are prerequisites that pass, but neither proves a packaged desktop launches or that CDP `debugger.attach("1.3")` works against a `WebContentsView`.
- Most likely break (per T-05): `BrowserTabs`' private `views`/`visible` fields are read via a structural cast; a rename in `browser.ts` would silently break active-tab resolution at runtime — only a live desktop run would expose it.

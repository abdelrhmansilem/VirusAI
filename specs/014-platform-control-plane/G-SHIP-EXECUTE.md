# G-ship execution guide - phase 014 (operator runbook, plain steps)

Goal: prove the PACKAGED Electron app works end to end. Four things must be captured:
1. packaged Electron build (not run-desktop.bat / dev)
2. SC-002 scripted login on a local page THROUGH the proxy
3. CDP browser tools working in the packaged build
4. a screenshot saved to <data>/browser-shots/

Do NOT lift HOLD until all four have captured output in verify/G-ship.md.

## SITUATION ON THIS MACHINE (checked 2026-11-19 20:31)
- A packaged VirusAI is ALREADY installed and running:
    C:\Users\abdelrhman silem\AppData\Local\Programs\VirusAI\VirusAI.exe
    engine: ...\resources\backend\virusai.exe -addr 127.0.0.1:8790 -proxy 127.0.0.1:8791 -pg-port 8793 -data <APPDATA>\VirusAI\data
    PID 7692 (engine, 8790/8791), PID 13256 (postgres, 8792).
- Ports 8790/8791/8792 are therefore OCCUPIED. Do not start a second engine on them.
- A packaged installer ALSO exists in the repo: desktop\release\VirusAI Setup 0.1.0.exe (and VirusAI 0.1.0.exe portable).

## TWO VALID PATHS

### PATH A - use the already-running packaged app (fastest; recommended to START)
The installed app IS a packaged Electron build. If it contains the latest 014 code (CDP bridge),
you can run SC-002 against it directly and skip building. Risk: the installed copy may be OLDER
than the current source. Check the install date of VirusAI.exe vs the latest 014 commit before
relying on it. If in doubt, use PATH B.

### PATH B - build a FRESH packaged app with isolated ports (definitive; closes the gate)
Because ports are occupied, either stop the running app first OR give the new build isolated ports.
The desktop reads ports from settings.json (backendPort/proxyPort/pgPort) and passes them to the
engine (desktop\src\main\backend.ts:125-134). So set isolated ports in settings before launch.

Steps (PowerShell):

1. BUILD ENGINE  (SET ENV ON ITS OWN LINE FIRST - semicolons after a command are read as continuation)
   cd D:\Security\VirusHunt\VirusAI
   $env:GOMODCACHE='D:\Temp\gopath\pkg\mod'
   $env:GOCACHE='D:\Temp\gocache'
   & "C:\Program Files\Go\bin\go.exe" build -tags embedui -o virusai.exe .\cmd\virusai
   -> must print BUILD_EXIT=0 and produce virusai.exe (~73 MB). If you see
      "Access is denied" on C:\Users\...\go\pkg\mod, the env vars were NOT applied (wrong line order).

2. PACKAGE DESKTOP
   cd desktop
   npm run dist
   -> produces desktop\release\VirusAI Setup 0.1.0.exe (portable NSIS). Capture output.

3. ISOLATE PORTS + CLEAN DATA
   Use a fresh data dir, e.g. D:\Temp\opencode\gship-data
   Edit <data>\settings.json (or the packaged app's settings) to set:
     backendPort = 8890, proxyPort = 8891, pgPort = 8892
   OR stop the running app (Stop-Process 7692 and its postgres 13256 gracefully first) and keep
   the default 8790/8791/8792. Prefer isolated ports so you do not disturb the running app.

4. LAUNCH PACKAGED APP (GUI)
   Run the freshly built installer / portable exe. Confirm in engine.log:
     - bridge.json written under <data> then consumed/deleted
     - no desktop_unavailable warnings
     - registerBrowserOps present
   -> capture the log lines.

5. SC-002 - LOCAL LOGIN PAGE THROUGH PROXY
   Serve a tiny login form on loopback (throwaway account only). Example:
     D:\Temp\opencode\login.html  with a form posting to /login
     serve with: py -3 -m http.server 8900 --directory D:\Temp\opencode
   In the app, configure task scope to include 127.0.0.1:8900, then drive browser_* tools:
     browser_navigate -> http://127.0.0.1:8900/login.html
     browser_type credentials -> submit
     browser_console / browser_network -> confirm the POST appears in the proxy history
   Operator watches the same tab live in the desktop UI. Capture run log + tab id.

6. SCREENSHOT
   browser_screenshot -> confirm a downscaled JPEG (<=1568px long edge) saved under
   <data>\browser-shots\. Capture the path.

7. CLOSE THE GATE
   Append everything to specs\014-platform-control-plane\verify\G-ship.md:
   exact commands, exit codes, observed output, tab id, screenshot path, proxy row.
   Then ask QA to re-check G-ship and lift HOLD.

## KNOWN RISK (from runbook)
T-05 resolves the active tab via a structural cast of BrowserTabs' private views/visible fields.
A rename in desktop\src\main\browser.ts breaks tab resolution only at runtime - step 5 is the
first real test of it.

## WHAT YOU DO NOT HAVE TO DO
- Do not fix code. 014 code + tests are done; QA re-signed BUILD=0 / HEADLESS=0 / DB=0.
- Do not merge 016. That is a separate decision.
- Do not run the full go test ./... red suite; its failures are documented baseline (D-008).


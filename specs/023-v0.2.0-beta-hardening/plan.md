# Implementation Plan: v0.2.0-beta.1 Release Hardening

**Feature**: `023-v0.2.0-beta-hardening`
**Spec**: [spec.md](spec.md)
**Created**: 2026-11-25
**Implementation branch**: `release/0.2.0-beta` (branched from `release/0.1.0-beta`)

## 1. Technical context

| Layer | Reality on this repo |
|---|---|
| Engine | Go, single binary `cmd/virusai`, UI embedded with `-tags embedui`, version via `-ldflags -X main.version=` |
| Desktop | Electron + TypeScript, `desktop/`, electron-builder 26, NSIS installer + `portable` target |
| UI | Next.js static export in `web/`, served by the engine |
| Data | Bundled PostgreSQL under `pgsql/`, engine supervises it; SQLite traffic store |
| Ports | engine 8790, proxy 8791, PostgreSQL 8792; isolated test instance uses 8890/8891/8892 |
| Landing | Static site in `WebLandingPage/` (index.html, styles.css, app.js), deployed on Vercel |
| Spec Kit | `.specify/` v1.4.2.dev0, templates in `.specify/templates/`, phases in `specs/NNN-*` |

Build commands used by the gates:

```
$env:GOMODCACHE='D:\Temp\gopath\pkg\mod'; $env:GOCACHE='D:\Temp\gocache'
& "C:\Program Files\Go\bin\go.exe" build ./...
& "C:\Program Files\Go\bin\go.exe" build -tags embedui -ldflags "-X main.version=0.2.0-beta.1" -o virusai.exe ./cmd/virusai
cd web; npm run build
cd desktop; npm run build; npm run dist:nsis; npm run dist
```

## 2. Constitution check

| Principle / gate | How this plan complies |
|---|---|
| I. The install is the product | No new runtime dependency; standalone archive replaces the temp-unpacking portable target; cold start stays under 90 s. |
| II. Scope is a gate, not a warning | The loader stays untouched and fail-closed. Attribution is made explicit in the UI and carried by the existing marker. No global fallback, no wildcard, no toggle. |
| III. Evidence before assertion | Every issue closes with a reproduction, a control, and a recorded result in `checklist.md`. |
| IV. Decoupled from upstream | All changes stay inside VirusAI packages; no upstream import. |
| V. Desktop shell is the product surface | Proxy attribution, Repeater, terminal and workspace fixes all land in the shell, not behind curl. |
| VI. Local secrets stay local | Keys move to per-user storage; desktop token stops being written to `engine.log`; no telemetry added. |
| G-build / G-run / G-auth / G-scope / G-ship | Run at every milestone exit; G-scope is a blocking regression gate, not a spot check. |

## 3. Decisions

### D1 - Explicit proxy attribution, fail-closed loader (issue 1, 6)

The proxy already accepts a per-connection task marker: `egress.MarkProxyURL` puts
`virusai-pace:<taskID>` in the proxy URL userinfo and the scope gate reads it from
`Proxy-Authorization` (`egress/pace.go`, `traffic/scope_gate.go`). The browser pane points at a bare
`127.0.0.1:8791` (`desktop/src/main/browser.ts:34`), so every browser request is un-attributed.

Plan:

- Proxy workbench gets an "Attribute traffic to" task selector, persisted as an engine setting.
- `BrowserPane.setProxy(enabled, port, taskID)` builds the rules from the marked URL
  (`http://virusai-pace:<taskID>@127.0.0.1:<port>`); with no task selected the pane refuses to open
  and the UI explains why.
- The Proxy page shows a copyable marked proxy URL for external browsers.
- `traffic/scope_gate.go` returns an actionable response instead of a bare line: HTML for
  `Accept: text/html`, JSON otherwise, naming the reason and linking to the Proxy page.
- The loader in `server/manager.go:577` is not changed. Un-attributed traffic remains denied.

Rejected: global `ActiveTask()` fallback (explicitly banned by 008 FR-A and needed for concurrent
disjoint scopes); allowing any host that appears in any task's scope (silently mixes attribution).

**Spike required before UI work**: confirm Chromium/Electron honours userinfo in `proxyRules` and
emits `Proxy-Authorization` for the tunnel. If it does not, fall back to a per-task loopback proxy
listener that injects the header engine-side (bigger change; decision point at end of M1 day 1).

### D2 - Repeater executes in Go (issue 2)

Add `POST /api/proxy/repeater` in `server/repeater.go`:

- Parse the raw request with the existing `server/tools_proxy/rawhttp.go` parser.
- Resolve the task from the request body/session, apply `Assets().ScopeAllowsHost` exactly as the
  proxy gate does; deny with the same reason strings.
- Send with a dedicated `http.Client`: 30 s timeout, no automatic redirect following (a 3xx is
  returned to the operator; this prevents a scope escape through a redirect), 2 MB request cap,
  10 MB response cap.
- Return JSON `{status, status_text, headers, body, duration_ms}`; UI replaces the browser `fetch`
  in `web/src/components/ide/proxy-workbench.tsx:433`.

Tests: parser round-trip, out-of-scope denial, redirect not followed, external HTTPS via `httptest`,
auth required.

### D3 - Keys leave the executable directory (issue 8)

- `config.KeyDir()` (config/config.go:59): `VIRUSAI_JWT_KEY_DIR` wins; otherwise
  `%APPDATA%\VirusAI\keys` on Windows, `$XDG_DATA_HOME/virusai/keys` (fallback `~/.local/share`) on
  Linux, `~/Library/Application Support/VirusAI/keys` on macOS.
- Migration: if the target is missing and a legacy `jwt.key`/`secret.key` exists beside the exe,
  copy it (never regenerate) and log one line. Keep reading the legacy location as a fallback for one
  release so an interrupted upgrade does not orphan profiles.
- Desktop already points `VIRUSAI_JWT_KEY_DIR` at `userData/keys` (`desktop/src/main/backend.ts:102`);
  keep that and make it the documented default.
- `start.sh` / `start.bat` stop relying on the exe directory; the Engine Bundle README states where
  keys go and how to keep them inside the bundle (`VIRUSAI_JWT_KEY_DIR=./keys`).

Tests: unit for path resolution with `APPDATA`/`XDG_DATA_HOME`; extraction test asserting the bundle
directory contains no `*.key` and no `data/` after first run.

### D4 - Portable becomes a real standalone archive (issue 15, 10)

electron-builder's `portable` target self-extracts to `%LOCALAPPDATA%\Temp` on every launch; that is
where the 523 MB and the false "without system modification" claim come from.

- Replace the `portable` target with a `dir` build archived as
  `VirusAI-<version>-Windows-Standalone.zip`. No self-extraction, no temp copy.
- Add portable mode: a `portable.flag` beside the exe (or `VIRUSAI_PORTABLE=1`) makes the main process
  set `userData` to `<exe dir>/userdata` and pass `-data <exe dir>/data` and a local keys dir before
  `app.whenReady`. Read-only folder: fall back to per-user paths with a visible warning.
- Landing copy becomes "Standalone (no installer) - keeps data in its folder".
- The NSIS installer keeps the updater; the standalone archive has no updater (documented).

Tests: run the archive from `Downloads`, confirm no temp extraction and that data/keys land beside the
exe; run from a read-only folder and confirm the fallback warning.

### D5 - Auto-login is opt-in (issue 4)

The engine prints a one-time desktop session token after the password exists
(`desktop/src/main/backend.ts:244`) and the shell consumes it automatically
(`desktop/src/main/index.ts:223`).

- Add a desktop setting `autoLogin` (default **false**). The token is consumed only when it is true.
- After first-run setup, ask once: "Keep me signed in on this device?" Default off.
- Stop writing the raw token to `engine.log`; log a masked marker instead.
- Session cookie stays as-is; logout and password change invalidate it.

Tests: cold start shows login when off; opt-in goes straight in; `engine.log` contains no token.

### D6 - Signing pipeline (issue 3)

- electron-builder: configure `win.signtoolOptions` with `CSC_LINK`/`CSC_KEY_PASSWORD` (CI secrets);
  sign `virusai.exe` before packaging so the embedded engine is signed too.
- CI release workflow on tag `v0.2.0-beta.1`: build, sign, then `Get-AuthenticodeSignature` must
  return `Valid` for installer, standalone exe and embedded engine. If signing material is absent the
  job fails unless `ALLOW_UNSIGNED=1` is set with a recorded owner approval.
- Runbook: SmartScreen "More info -> Run anyway" steps, Microsoft Defender false-positive submission,
  and the list of artifacts to submit.

This decision is implemented but cannot be proven green until the certificate exists. SC-009 records
the distinction honestly.

### D7 - One version, one place to change it (issue 12-18 support)

`scripts/bump-version.ps1 <version>` updates `desktop/package.json`, `web/package.json`, the engine
ldflags in the build scripts, `CHANGELOG.md`, `README.md`/`DOCS.md` mentions, and the landing download
links. A check task fails the release if any `0.1.0-beta.1` string remains in shipped surfaces.

### D8 - Landing page truth (issues 12-18)

- `WebLandingPage/index.html`: add `og:title`, `og:description`, `og:image` (1200x630), `twitter:card`,
  `twitter:image`; add `assets/favicon.ico` and a `<link rel="icon" href="/favicon.ico">`.
- `WebLandingPage/styles.css`: wrap the OS tabs (`flex-wrap`) and add an edge fade below 480 px.
- Copy: supported systems table, one cold-start number, standalone wording, checksum link.
- `WebLandingPage/app.js`: download URLs and checksum link point at the product repo once renamed;
  until then the release notes name the current repo and the phase stays open.

## 4. Workstreams and file map

### W1 - Proxy attribution and honest status (FR-001, FR-002, FR-007)

- `egress/pace.go` - reuse `MarkProxyURL`; add a helper that returns the marked loopback URL for a task.
- `desktop/src/main/browser.ts` - `setProxy(enabled, port, taskID)`; refuse un-attributed sessions.
- `desktop/src/main/index.ts` / preload bridge - pass the selected task to the browser pane.
- `web/src/components/ide/proxy-workbench.tsx` - task selector, copyable marked URL, live status
  (recorded / blocked / last reason) from a new `GET /api/traffic/stats`.
- `traffic/scope_gate.go` - actionable 403 body (HTML + JSON), same reason strings.
- `server/manager.go` - do not change the loader; add stats counters beside the gate.
- Tests: `traffic/scope_gate_test.go` (new cases), `traffic/task_attribution_test.go` (regression),
  UI test for the selector.

### W2 - Server-side Repeater (FR-003)

- `server/tools_proxy/rawhttp.go` - export the parser if it is not already reusable.
- `server/repeater.go` + router registration - handler, limits, scope check, no redirects.
- `web/src/components/ide/proxy-workbench.tsx:433` - replace `fetch(targetUrl)` with the API call.
- Tests: `server/repeater_test.go` (parse, allow, deny, redirect, size limits, auth).

### W3 - Local security and workspace (FR-005, FR-008, FR-009)

- `config/config.go:59` - per-user `KeyDir` + legacy migration.
- `desktop/src/main/backend.ts` - keep `VIRUSAI_JWT_KEY_DIR`; stop logging the desktop token.
- `desktop/src/main/index.ts:223` - gate token consumption on `autoLogin`.
- `server/workspace_root.go:33` - default root `<data>/workspace`; hide reserved entries
  (`pg`, `traffic`, `bridge.json`, `pg_ctl.log`, `userdata`, `keys`) at the file API layer.
- `web/src/stores/project-session-store.ts:32,96` - default terminal profile from engine platform.
- Tests: key path unit tests, extraction e2e, workspace listing test, login-flow test.

### W4 - Run reliability and small correctness (FR-006, FR-010, FR-011, FR-012, FR-020, FR-021)

- `server/ptysession/spec.go:31` - default profile must not be `powershell` on Unix; engine exposes the
  platform default; UI stops hardcoding.
- `desktop/src/main/portfinder.ts` + `index.ts:35,451` - detect busy ports before spawn; dialog with
  "open running instance" / "use free ports"; never exit silently.
- `desktop/build/` NSIS include - named stages (PostgreSQL, engine, shortcuts, done) and size/duration
  on the landing page.
- `web` sidebar - Security Browser hidden or badged "Coming soon".
- `web/src/app/(main)/function/assets/page.tsx:298,323` - count companies or relabel.
- `server/manager.go:443` + `cmd/virusai/main.go:107` - carry the effective source through instead of
  reading the env label after the embedded cluster sets it.
- Tests: pty profile selection, port-conflict dialog unit, counter unit, log-source test.

### W5 - Packaging and signing (FR-004, FR-016)

- `desktop/package.json` - `dir` + zip target, `signtoolOptions`, publish repo, artifact names.
- `desktop/src/main/index.ts` - portable mode (`portable.flag`, local `userData`/`data`/`keys`).
- `.github/workflows/` - signed release job + verification step.
- Tests: packaged build on a clean VM; signature check; standalone from `Downloads` and read-only folder.

### W6 - Landing page (FR-013 to FR-019)

- `WebLandingPage/index.html`, `styles.css`, `app.js`, `assets/favicon.ico`.
- Tests: meta tag grep, `curl -I /favicon.ico`, 360 px screenshot, link check.

### W7 - Release (FR-022, FR-023)

- `scripts/bump-version.ps1`, version strings, `CHANGELOG.md`, release notes, `SHA256SUMS`, tag.
- `checklist.md` completed with evidence links.

## 5. Milestones

| Milestone | Content | Exit gate |
|---|---|---|
| M0 - baseline | Branch, issue tracker, reproduction fixtures, current gates recorded | G-build green on the branch |
| M1 - P1 core | W1 + W2 (proxy attribution spike first, then UI, then Repeater) | SC-002, SC-003, SC-004 green |
| M2 - P1 security | W3 (keys, auto-login, workspace) | SC-005, SC-009 login/key checks |
| M3 - P2 reliability | W4 + W5 (terminal, ports, installer, standalone) | SC-006, SC-007 green |
| M4 - P2 site + release | W6 + W7, full gate run, checksums, notes | SC-008, SC-010 green |

## 6. Verification and gates

| Gate | Command / evidence |
|---|---|
| G-build | `go build ./...`, `go test ./traffic/... ./server/... ./config/...`, `cd web && npm run build`, `cd desktop && npm run build` |
| G-run | isolated instance on 8890/8891/8892, `GET /api/health` = 200, cold start < 90 s |
| G-auth | fresh data dir: setup, login, logout, cold start prompts again unless opted in |
| G-scope | 4-case matrix from SC-002, plus Repeater out-of-scope denial |
| G-ship | NSIS installer + standalone archive on a clean Windows VM; signature state recorded; `SHA256SUMS` verified |
| Evidence | `specs/023-v0.2.0-beta-hardening/checklist.md` with command output or screenshot paths |

## 7. Risks and mitigations

| Risk | Impact | Mitigation |
|---|---|---|
| Chromium ignores proxy-URL userinfo | Blocks the chosen attribution design | Day-1 spike; fallback is a per-task loopback proxy listener that injects the header engine-side |
| Scope regression while fixing 1 | Security regression, constitution violation | Loader untouched; 4-case regression test in every milestone; G-scope blocks the line |
| Repeater becomes an SSRF bypass | Scope escape | Same gate function, no redirects, per-hop re-check if redirects are ever enabled, auth required |
| Key migration loses existing profiles | Data loss | Copy, never move; legacy fallback for one release; test with a pre-existing key |
| Portable `userData` change breaks paths | Data appears lost | Flag file only; non-portable path unchanged; explicit log line with the resolved data dir |
| NSIS progress detail not supported | Issue 9 partially open | Custom NSIS include with stage text; if a stage counter is impossible, ship named stages and document the limit |
| Certificate arrives late | Issue 3 stays open | Pipeline ready; release labelled unsigned with recorded Defender result; no fake closure |
| Defender false positive | Users cannot run the app | Submit artifacts to Microsoft/AV vendors; publish the verification steps on the landing page |

## 8. Rollback

- W1/W2 are behind the existing proxy setting; disabling capture restores today's behaviour.
- W3 keeps the legacy key location readable for one release; reverting the binary still finds keys.
- W5 keeps the NSIS installer target; dropping the zip artifact is a config revert.
- The landing page is static; revert the commit and redeploy.

## 9. Explicitly deferred

- Code-signing purchase and identity verification (owner).
- GitHub repository rename (owner); all references are config-driven so the rename is a one-line change.
- macOS build, Windows ARM64 build.
- Installer size reduction below 520 MB (bundled PostgreSQL) - out of scope for a hardening beta.

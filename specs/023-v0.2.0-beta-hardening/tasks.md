# Tasks: v0.2.0-beta.1 Release Hardening

**Spec**: [spec.md](spec.md) | **Plan**: [plan.md](plan.md)
**Rule**: a task is done only when its acceptance check ran and the result is linked from
`checklist.md`. `[P]` means it can run in parallel with the other `[P]` tasks in the same block.

## M0 - Baseline

- [ ] **T001** Create `release/0.2.0-beta` from `release/0.1.0-beta`; record the baseline gates
  (G-build, G-run, G-auth, G-scope) in `checklist.md`.
  Files: branch only. Acceptance: four gate lines with command output paths.
- [ ] **T002** Write the reproduction fixtures for the 20 issues as one script per platform
  (`scripts/qa/win-0.1.0.ps1`, `scripts/qa/linux-0.1.0.sh`), so each fix has a before/after.
  Acceptance: fixtures reproduce at least issues 1, 2, 4, 5, 10 on 0.1.0-beta.1.
- [ ] **T003** Spike: confirm Electron/Chromium sends `Proxy-Authorization` for a proxy URL carrying
  `virusai-pace:<taskID>@127.0.0.1:8791`. Files: throwaway harness under `D:\Temp\opencode\`.
  Acceptance: recorded request headers from the proxy, or a written decision to use the fallback
  (per-task loopback listener). Blocks T013.

## M1 - P1: proxy and Repeater

- [ ] **T010** Engine: persist a proxy-attribution task setting and expose
  `GET/PUT /api/proxy/attribution`. Files: `server/` settings + router. Acceptance: setting survives a
  restart; unknown task id is rejected.
- [ ] **T011** [P] `traffic/scope_gate.go`: actionable 403 body (HTML when `Accept: text/html`, JSON
  otherwise) with reason, remediation and a link to the Proxy page. Keep reason strings unchanged.
  Acceptance: new tests in `traffic/scope_gate_test.go`; existing attribution tests still pass.
- [ ] **T012** [P] Traffic counters: recorded, blocked, last block reason; expose `GET /api/traffic/stats`.
  Files: `traffic/`, `server/`. Acceptance: counts match three manual requests; race test passes.
- [ ] **T013** Desktop browser: `setProxy(enabled, port, taskID)` using the marked URL; refuse an
  un-attributed session; IPC from the workbench. Files: `desktop/src/main/browser.ts`,
  `desktop/src/main/index.ts`, preload. Depends: T003, T010. Acceptance: proxy log shows the marker.
- [ ] **T014** [P] Proxy workbench: "Attribute traffic to" selector, copyable marked URL, and an
  explanation when no task is selected. Files: `web/src/components/ide/proxy-workbench.tsx`.
  Depends: T010. Acceptance: opening the browser without a task shows the explanation, not a blank pane.
- [ ] **T015** [P] Proxy page status from T012: recorded / blocked / last reason, live refresh.
  Files: `web/src/components/ide/proxy-workbench.tsx:736`. Acceptance: numbers change after requests;
  no static "flowing freely" text remains.
- [ ] **T016** Scope regression matrix as an automated test: in-scope attributed 200, out-of-scope 403,
  un-attributed 407 (and nothing recorded), second task disjoint scope 403, empty marker 403 with
  `no task attribution`. Files: `traffic/` + `server/` tests.
  Acceptance: five cases green in CI. The un-attributed row asserts the recording count did not
  change, not only the status: refusing the request is the point, recording nothing is the proof.
- [ ] **T020** Export/confirm the raw request parser in `server/tools_proxy/rawhttp.go` for reuse.
  Acceptance: parser test covers request line, headers, body, absolute URL.
- [ ] **T021** [P] `POST /api/proxy/repeater`: auth, 2 MB request cap, 30 s timeout, 10 MB response cap,
  no redirect following, scope check with the same reason strings. Files: `server/repeater.go`, router.
  Acceptance: unit + httptest cases for allow, deny, redirect, oversize.
- [ ] **T022** [P] Repeater tests: external HTTPS through `httptest`, out-of-scope denial, auth required,
  duration populated. Depends: T021. Acceptance: `go test ./server/...` green.
- [ ] **T023** UI: replace the browser `fetch` with the API call and render backend errors verbatim.
  Files: `web/src/components/ide/proxy-workbench.tsx:433`. Depends: T021.
  Acceptance: external HTTPS target returns a real response in the packaged app.

## M2 - P1: local security and workspace

- [ ] **T030** `config.KeyDir()`: per-user default (`%APPDATA%\VirusAI\keys`,
  `$XDG_DATA_HOME/virusai/keys`, macOS Application Support), env override, legacy copy-migration.
  Files: `config/config.go`. Acceptance: unit tests for all three platforms; pre-existing key survives.
- [ ] **T031** [P] Desktop: `autoLogin` setting (default false), consume the desktop token only when
  enabled, stop writing the raw token to `engine.log`. Files: `desktop/src/main/backend.ts:244`,
  `desktop/src/main/index.ts:223`, `desktop/src/main/settings.ts`.
  Acceptance: cold start shows login when off; opt-in goes straight in; log has no token.
- [ ] **T032** [P] Workspace: default root `<data>/workspace`; hide `pg`, `traffic`, `bridge.json`,
  `pg_ctl.log`, `userdata`, `keys` in the file API. Files: `server/workspace_root.go:33`,
  `server/` file routes. Acceptance: fresh install tree shows no engine internals; project roots still work.
- [ ] **T033** [P] Extraction e2e: Engine Bundle in an empty folder creates no `*.key`/`data/` beside the
  exe. Depends: T030. Acceptance: directory listing before/after attached to `checklist.md`.

## M3 - P2: run reliability

- [ ] **T040** [P] Terminal default profile by host OS, exposed by the engine; UI stops hardcoding
  `powershell`. Files: `server/ptysession/spec.go:31`, `web/src/stores/project-session-store.ts:32,96`.
  Acceptance: Linux first tab is `bash`; Windows is PowerShell; failed profile shows the reason.
- [ ] **T041** [P] Port conflict: detect busy 8790/8791 before spawn, dialog with "open running instance"
  and "use free ports". Files: `desktop/src/main/portfinder.ts`, `desktop/src/main/index.ts:35,451`.
  Acceptance: installed + standalone simultaneously produces a dialog, never a silent exit.
- [ ] **T042** [P] Installer progress: named stages in the NSIS include; landing page states size and
  duration. Files: `desktop/build/`, `WebLandingPage/index.html`. Acceptance: stage text visible during
  a clean install; page numbers match the measured install.
- [ ] **T043** [P] Security Browser: hide from sidebar or badge "Coming soon" and align page copy.
  Files: `web/` sidebar + page. Acceptance: not presented as a shipped feature.
- [ ] **T044** [P] Assets counter includes companies or is relabelled. Files:
  `web/src/app/(main)/function/assets/page.tsx:298,323`. Acceptance: one company shows `1 company`.
- [ ] **T045** [P] Database source: pass the effective source (embedded cluster / env / config file)
  instead of re-reading the env label after `cmd/virusai/main.go:107` sets it. Files: `server/manager.go:443`,
  `cmd/virusai/main.go`, `config/config.go`. Acceptance: `-pg auto` logs `embedded cluster`.

## M4 - P2: packaging, site, release

- [ ] **T050** Standalone archive replaces the self-extracting portable target; portable mode writes
  `userdata`/`data`/`keys` beside the exe. Files: `desktop/package.json`, `desktop/src/main/index.ts`.
  Depends: T030. Acceptance: no `%LOCALAPPDATA%\Temp` extraction; read-only folder falls back with a warning.
- [ ] **T051** [P] Signing: electron-builder `signtoolOptions`, sign `virusai.exe` before packaging, CI
  verification step that requires `Valid`. Files: `desktop/package.json`, `.github/workflows/`.
  Acceptance: dry run with a test certificate produces `Valid`; missing cert fails unless explicitly allowed.
- [ ] **T052** [P] Clean-VM packaged tests: installer, standalone, signature state, `SHA256SUMS`.
  Depends: T050. Acceptance: results in `checklist.md`.
- [ ] **T053** [P] Publish repo: `desktop/package.json` `publish.repo` and every landing link point at
  the product repo (or the current one is documented as pending rename). Acceptance: `grep` shows one
  repo name per artifact.
- [ ] **T060** [P] Landing meta: `og:title`, `og:description`, `og:image` 1200x630, `twitter:card`,
  `twitter:image`, `/favicon.ico` 200. Files: `WebLandingPage/index.html`, `assets/favicon.ico`.
  Acceptance: `curl` output attached.
- [ ] **T061** [P] Mobile tabs: wrap or edge fade below 480 px. Files: `WebLandingPage/styles.css`.
  Acceptance: 360 px screenshot with no clipped tabs.
- [ ] **T062** [P] Copy: supported systems (Windows x64, Linux x64/ARM64, macOS request-only), one
  cold-start number, standalone wording, checksum link, remove unlinked artifacts. Files:
  `WebLandingPage/index.html`, `app.js`. Acceptance: every claim matches shipped behaviour.
- [ ] **T063** [P] Verification: meta tag grep, favicon status, link check, mobile screenshot.
  Depends: T060-T062. Acceptance: one evidence block.
- [ ] **T070** `scripts/bump-version.ps1 0.2.0-beta.1`; apply to desktop/web packages, engine ldflags,
  changelog, docs, landing links. Acceptance: no `0.1.0-beta.1` remains in shipped surfaces.
- [ ] **T071** [P] `CHANGELOG.md` and release notes: 20 issues, what changed, what is still open
  (signing certificate, ARM64/macOS). Acceptance: notes reviewed against `Testing.md`.
- [ ] **T072** [P] Build artifacts, write `SHA256SUMS`, attach every artifact, link the checksum file.
  Depends: T050, T051, T070. Acceptance: download each artifact and verify the hash.
- [ ] **T073** Full gate run: G-build, G-run, G-auth, G-scope, G-ship; complete `checklist.md`.
  Depends: all. Acceptance: SC-001..SC-010 each with evidence.
- [ ] **T074** [P] Defender/SmartScreen runbook: test on a Defender-enabled machine, submit to Microsoft
  and AV vendors, publish user steps. Acceptance: detection names or "clean" recorded.

## Owner actions (not agent tasks)

- [ ] **O-01** Purchase/install the code-signing certificate (blocks FR-004, SC-009).
- [ ] **O-02** Rename the GitHub repository to a product name (unblocks FR-015 fully).
- [ ] **O-03** Provide a Defender-enabled Windows machine for T074.

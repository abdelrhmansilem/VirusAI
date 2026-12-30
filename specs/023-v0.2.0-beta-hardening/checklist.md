# Release Checklist - 0.2.0-beta.1

**Spec**: [spec.md](spec.md) | **Plan**: [plan.md](plan.md) | **Tasks**: [tasks.md](tasks.md)
**Rule**: an issue is closed only when the verification below ran on the packaged build and the
evidence path is filled in. `Open` / `Fixed` / `Carried` are the only allowed states.

## Issue closure

| # | Issue | Task | Verification | Evidence | State |
|---|---|---|---|---|---|
| 1 | Proxy blocks everything with 403 | T010-T014 | Marked browser session: in-scope 200, flow in Traffic | Engine: 407 attribution challenge (#42), scope matrix 5/5 `go test ./traffic -run TestScopeGateMatrix` (#75). Desktop: Electron 45.3.3 under xvfb against the real proxy - `app.on('login')` answered `virusai-pace`, page loaded through the gate, `recorded=1` (#42 comment). Pane interaction inside a packaged build: owner run, not done. | Open |
| 2 | Repeater fails on external targets | T020-T023 | External HTTPS request returns status + body | `POST /api/proxy/repeater` on main, server-side (no browser CORS): `server/proxy_workbench_test.go` covers allow / deny / redirect / oversize, and the workbench sends through it. Not exercised in a packaged build. | Open |
| 3 | Binaries unsigned | T051, T074 | `Get-AuthenticodeSignature` on installer, exe, engine | | Open |
| 4 | Portable auto-login | T031 | Cold start shows login unless opted in; no token in log | | Open |
| 5 | Terminal defaults to PowerShell on Linux | T040 | First tab is bash on Ubuntu | | Open |
| 6 | Proxy page reports false state | T012, T015 | Counters match real requests; no static claim | Counters poll `GET /api/proxy/stats` every 2s (paused in a hidden tab) and read "recorded / blocked (all tasks)"; no static claim remains (`rg -i flowing web/src` finds one unrelated hit). Endpoint name corrected in the spec (#74). | Open |
| 7 | Workspace lists engine internals | T032 | Fresh tree shows no `pg`/`traffic`/`bridge.json` | | Open |
| 8 | Keys written beside the exe | T030, T033 | Bundle extraction leaves no `*.key` beside exe | | Open |
| 9 | Install slow, no detail | T042 | Named stages visible; page states size/duration | | Open |
| 10 | Installed + standalone silent conflict | T041 | Dialog appears; no silent no-window exit | | Open |
| 11 | Security Browser not ready | T043 | Hidden or badged "Coming soon" | Resolved by the pane shipping, not by a badge: the 0.1.0 placeholder is gone and `/function/browser` renders the real `BrowserPane` (sidebar entry "Browser", `web/src/navigation/sidebar/sidebar-items.ts:75`). `rg -i "coming soon|not ready|planned for|v0.3"` over that page returns nothing. Badging a working feature as unfinished would be the same lie in the other direction. | Open |
| 12 | Supported systems unclear | T062 | Page states Windows x64, Linux x64/ARM64, macOS request-only | | Open |
| 13 | No OG/Twitter card | T060 | `curl` shows og/twitter tags | | Open |
| 14 | Downloads in landing-page repo; unlinked files | T053, T062, T072 | Publish target documented as pending rename: `docs/release/PUBLISH-TARGET.md`. Every artifact publishes to `abdelrhmansilem/Web-Landing-page-VirusAi` and every landing link points at that same repository - `grep -rn Web-Landing-page-VirusAi desktop/package.json` returns one line, so one repo name per artifact. The release ships `SHA256SUMS-0.1.0-beta.1.txt`, but the page links per-card hashes rather than the checksum file itself (T062/T072). | Open |
| 15 | Portable wording inaccurate | T050, T062 | Wording matches behaviour; temp extraction gone | Archive side: the portable build is a plain `.zip` with `portable.flag` beside the exe (`desktop/build/package-portable.ps1`), not a self-extracting stub, so nothing unpacks to `%LOCALAPPDATA%\Temp`. Profile side: the decision (`userdata` beside the exe, or fall back when that folder is read-only) is now a pure function, `decidePortableProfile` in `desktop/src/main/portable.ts`, with 5 tests - `npm test` in `desktop/` 17/17. Not verified: a real Windows extraction of the zip, and the landing card still calls the 0.1.0 `.exe` "run directly from any folder", which is a wording change (T062), not done. | Open |
| 16 | Two cold-start numbers | T062 | One figure on docs and download page | | Open |
| 17 | favicon.ico 404 | T060 | `curl -I /favicon.ico` = 200 | | Open |
| 18 | Mobile OS tabs clipped | T061 | 360 px screenshot | | Open |
| 19 | Assets counter ignores companies | T044 | `1 company - 0 assets` | | Open |
| 20 | Log names wrong database source | T045 | `-pg auto` logs `embedded cluster` | | Open |

## Gates

| Gate | Command | Evidence | State |
|---|---|---|---|
| G-build | `go build ./...`, `go test ./traffic/... ./server/... ./config/...`, `npm run build` (web, desktop) | `go build ./...` pass. `go test ./traffic/...` pass 16s - `VIRUSAI_PG_DSN` NOT set, and not needed: the traffic package is SQLite-only. `./server` and `./db` DB tests NOT run here (this environment has PostgreSQL client tools only); CI is their runner. `npm run check` (web) 0 errors; `next build` static pass; desktop `tsc` + `npm test` 11/11. | Open |
| G-run | Isolated instance 8890/8891/8892, `GET /api/health` 200, cold start < 90 s | Hand-assembled packaged Linux build (Electron 45.3.3 + engine + zonky PostgreSQL): engine logged `VirusAI 0.2.0-beta.1 engine listening on 127.0.0.1:8790`, `GET /api/health` 200 `{"ok":true,"os":"linux"}`. Cold start was not measured against the 90 s budget. | Open |
| G-auth | Fresh data dir: setup, login, logout, cold start prompts again | | Open |
| G-scope | 5-case matrix: in-scope 200, out-of-scope 403, un-attributed 407 (nothing recorded), disjoint task 403, empty marker 403 | | `traffic/scope_matrix_test.go` (#75) green locally, 5/5. CI run pending the merge of #75. | Open |
| G-ship | Clean Windows VM: NSIS install, standalone archive, signature state, SHA256SUMS | | Open |

## Signing and antivirus

- [ ] Certificate configured in CI secrets (`CSC_LINK`, `CSC_KEY_PASSWORD`) - **blocked on O-01**.
- [ ] `Get-AuthenticodeSignature` = `Valid` for installer, standalone exe and embedded engine.
- [ ] Defender-enabled machine result recorded (detection name or clean) - **blocked on O-03**.
- [ ] Microsoft/AV false-positive submission sent; case id recorded.
- [ ] Landing page states the SmartScreen steps for an unsigned or freshly signed build.

## Release contents

- [ ] `VirusAI-0.2.0-beta.1-Setup.exe` (NSIS, signed when possible)
- [ ] `VirusAI-0.2.0-beta.1-Windows-Standalone.zip`
- [ ] `VirusAI-0.2.0-beta.1-Engine-Bundle.zip`
- [ ] `SHA256SUMS-0.2.0-beta.1.txt` linked from the landing page
- [ ] `CHANGELOG.md` section for 0.2.0-beta.1
- [ ] Release notes name the open items (certificate, macOS/ARM64) and the current repo if not renamed

## Sign-off

| Role | Name | Date | Result |
|---|---|---|---|
| Build/QA | | | |
| Owner | | | |

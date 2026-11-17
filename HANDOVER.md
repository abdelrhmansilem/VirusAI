# VirusAI — handover / status (2026-11-17)

Repo: `D:\Security\VirusHunt\VirusAI` · branch `virusai` · no pushes (upstream push URL disabled).
Spec Kit is the system of record: `specs/README.md` + `specs/NNN-*/spec.md`.

## 1. What is DONE and VERIFIED

| Gate | Status | Evidence |
|---|---|---|
| G-build | GREEN | `go build ./...` and `go build -tags embedui` exit 0. Engine `virusai.exe` 55.0 MB. |
| G-zero-config | GREEN | Clean data dir → embedded PostgreSQL initdb → keys/schema → setup token → `/api/health` 200. Cold ~47 s, warm ~20 s. |
| G-auth | GREEN | First-run setup done. Login accepts `virusai` / `VirusAI` / `ARTEX` (case-insensitive) → 200, 149-char JWT. Password `V1rusAI-Init-2026!`. |
| G-IDE | GREEN | PowerShell + WSL PTYs live on one page (verified `VIRUSAI_PTY_OK`, PS `5`, `Linux 6.18.58.1-microsoft-standard-WSL2`). Files/editor + proxied browser panes work in Electron. 50 traffic exchanges captured. |
| G-ship | GREEN | `electron-builder --win portable` exit 0 → `desktop/release/VirusAI 0.1.0.exe` (146.6 MB) with engine + pgsql + 10 skills. Ran from isolated user-data → fresh initdb → `/api/health` 200, empty `portable.err`. |
| G-scope | GREEN | Fail-closed proxy gate. 12/12 `go test` PASS. Live e2e: no-task→403, empty-scope→403, in-scope `example.com`→200 real response, out-of-scope `wikipedia.org`→403. `[scope] denied ...` log lines. |

## 2. What I did this session

1. **Phase specs**: installed Spec Kit; wrote constitution + phase map + specs 001–006 (001/002 existed, added 003–006). Committed.
2. **Root docs**: replaced upstream README with VirusAI README, added `NOTICE` (AGPL attribution, PostgreSQL licence, brand reservation) earlier; updated README again when gate shipped.
3. **Proxy scope gate (phase 003)** — committed `bdbdd85`:
   - `db/task_scope.go` — `ScopeRowsAllowHost` (dot-boundary suffix + IP/CIDR; company/icp/keyword ignored) and `ScopeAllowsHost` (fail-closed loader). Comment changed from "not enforced" to "enforced".
   - `traffic/scope_gate.go` (new) — go-mitmproxy addon: 403 short-circuit in `Requestheaders`, `[scope] denied <host>` log (bare host only), exact host:port exemptions, `ClientConnected` sets `UpstreamCert=false` so out-of-scope HTTPS is never dialed for its cert.
   - `traffic/traffic.go` — gate registered after the sink (sink stays `Addons[0]`); `SetScopeLoader`/`SetScopeExempt`; `SetShouldInterceptRule` untouched.
   - `server/manager.go` — loader: active task (string ID → ParseInt) → scope rows; no task / bad id / no store / load error / empty scope ⇒ deny. Narrow exemptions from proxy bind + configured LLM hosts.
   - `traffic/scope_gate_test.go` (new) — 12 tests (allow, deny, no-task, loader error, empty scope, nil-loader, suffix lookalike, subdomain/ip/cidr/non-host kinds, redirect, replay, exemption, missing host, lazy dial).
   - `server/auth.go` — case-insensitive username.
4. **Verification I ran myself** (not just the builder's word): `go build ./...` (0), `go test ./traffic -run TestScopeGate -v` (12/12), `go test ./db` (ok). Reviewed all 5 diffs — the huge `task_scope.go` diff was line-ending churn (`git diff -w`: 72+/8- only). Confirmed from go-mitmproxy v1.9.2 source that the 403 short-circuits (`attacker.go:524`) and `UpstreamCert=false` still proxies HTTPS (`TestOffUpstreamCert`).
5. **Live e2e**: rebuilt `virusai.exe` with `-tags embedui`, swapped in, relaunched. Created a task (id 1, 80+ char goal), set active, declared `root_domain example.com`, verified allow + deny through the real proxy, then deleted the task. Resolved a testing gotcha: `no_proxy=127.0.0.1` means local curl bypasses the proxy — loopback "health 200 through proxy" was a direct hit, not a gate decision; authoritative tests used non-loopback hosts.
6. **Housekeeping**: removed stray `.gocache/`/`.gopath/` from repo root; deleted e2e test task; cleaned stale `COORDINATION.md` claims.
7. **Commits this session** (newest first):
   - `ada0ec8` docs: clean stale coordination claims
   - `4b3d2b1` docs: README reflects the live scope gate
   - `fe23247` docs: phase 003 green, resolve Gemini requests
   - `bdbdd85` feat(phase-003): fail-closed scope gate + case-insensitive login
   - `eff1e42` docs: ask for truthful scope claim (since resolved)
   - `e77f9e3` docs: G-ship green
   - `a832b36` docs: two-agent ownership map
   - `3977263` docs: live phase status
   - `93c12b5` docs: specs 004–006
   - `847eb1a` docs: replaced README
   - `62045fe` docs: spec 003
   - `d8beebb` docs: Spec Kit + phase map

**Critical: no file under `web/`, `run-desktop.bat`, or `specs/004-memory-projects/tasks.md` was touched or committed by me.** Those are Gemini's.

## 3. Current runtime state (verified)

- Engine `8790`, proxy `8791`, embedded PostgreSQL `8792`, Next dev server `3000`. Health `{"ok":true"}`.
- **No CDP/debug port** (9222 has 0 listeners). Launched via `run-desktop.bat`.
- Original ARTEX instance: ports `8787/8788` free, never touched.
- `git status`: only Gemini's uncommitted `web/*`, `run-desktop.bat`, `specs/004/tasks.md`.

## 4. Division of labour

- **Chief (this session)**: Go engine, `pgkit/`, `desktop/src/`, packaging, Spec Kit records, root docs.
- **Gemini**: Desktop App UI surface = `web/` (IDE shell, files/terminal/browser panes, notes, sign-in, setup, brand), `run-desktop.bat`, `specs/004-memory-projects/tasks.md`.
- Map + rules in `COORDINATION.md`. No cross-edits; requests go in that file.

## 5. What is LEFT (open items)

### For Gemini (UI — his files, do not touch from here)
- Finish the `web/` rebrand + IDE + notes work, commit it.
- `run-desktop.bat` currently forces `VIRUSAI_DEV_UI=http://127.0.0.1:3000` (intentional during UI work).
- The **embedded bundle `server/webui/dist` is still the OLD ARTEX build**. Before shipping, his UI must be built (`npm run build:static`) and copied into `server/webui/dist`, then the engine rebuilt with `-tags embedui`. Until then the packaged app shows the old brand.

### For chief (engine / packaging)
- **Phase 006 close**: rebuild UI into `webui/dist` (after Gemini), rebuild `-tags embedui`, drop `VIRUSAI_DEV_UI` from the launcher so the shipped path uses the embedded UI with no debug port, rebuild portable, re-run clean-install test, verify VirusAI-only branding.
- Known gaps, not fixed: no application icon (default Electron icon), no code-signing certificate.
- Gate gaps (edge cases, disclosed): engine API `:8790` not in exempt set; LLM exemption is a startup snapshot; hosts in `Traffic.pass` and non-HTTP TCP tunnels bypass the gate; denied 403s not recorded.
- Phases 004 (memory/projects) and 005 (providers/skills/MCP) are specified but not built. 004 tasks file exists (Gemini's).
- The transitional aliases (`artex_token` cookie, `ARTEX` username) must be deleted once the Vite rebuild ships.

## 6. Key paths

- Repo: `D:\Security\VirusHunt\VirusAI`
- Engagement (this workspace): `D:\skills\agency\engagements\virusai\` — plan `03-repair-plan.md`, evidence/scripts in `work/`, result `work/P3-1-result.md`.
- Runtime data: `%APPDATA%\VirusAI\` (`data/pg`, `data/traffic`, `settings.json`, `engine.log`).
- Portable artifact: `desktop\release\VirusAI 0.1.0.exe`.
- Password: `V1rusAI-Init-2026!`

## 7. Incident 2026-11-17 17:40-17:54 - UI load race (resolved)

Symptom: the window showed "could not load the UI at http://127.0.0.1:3000/ - ERR_CONNECTION_REFUSED" on the VirusAI splash.
Root cause: `boot()` in `desktop/src/main/index.ts` called `loadURL(/ide)` once, then `/login` once. A cold Next dev server takes ~3.7s to answer its first request, so both attempts failed before it was ready, and the window stayed on the error splash with no retry.
Fix (commit 38df866): added `waitForUi()` - polls the UI base URL with a 4s per-attempt timeout for up to 45s before loading; updates the splash to "waiting for the UI..." while it waits. Uses a plain `setTimeout` timer; Electron's `net.request` has no `setTimeout`/`resume` at runtime despite the TypeScript types.
Verification: restarted the app via `run-desktop.bat`; stderr empty, engine healthy, 8790/8791/8792 listening, PowerShell and WSL PTYs open, new IDE UI visible (Workspace IDE / Files / Terminal / Browser / AI Agent / ENGINE 8790). Health `{"ok":true"}`.
Note: launching Electron directly without inheriting `VIRUSAI_DEV_UI` loads the embedded UI instead of the dev UI. Use `run-desktop.bat` while Gemini's UI work is in flight.
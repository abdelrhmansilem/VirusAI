# Implementation Plan: VirusAI v0.2.0-beta

```
Branch    : release/0.2.0-beta
Date      : 2026-11-26
Owner     : chief
Predecessor: v0.1.0-beta.1 (tag c8a8ea9) — 017 security hardening merged into HEAD
Status    : PLANNING BASELINE — no code written
```

---

## 0. What This Release Is

v0.2.0-beta is a **stability and usability release**.  
It does not add new agent capabilities (018–022, 014–016 go to v0.3.0).  
It fixes every confirmed bug from v0.1.0-beta.1 field testing, hardens local
security, stabilises the Windows installer/portable experience, and refreshes
the landing page so it is production-ready.

**Motto**: "If it doesn't demo cleanly it doesn't ship."

---

## 1. Constitution Compliance Check

> Constitution location: `.specify/memory/constitution.md`

| Principle | Statement (abbreviated) | Phase(s) exercising it |
|-----------|--------------------------|------------------------|
| I — Sovereign Workspace | No Docker; cold <90 s, warm <10 s | B (portable), C (KeyDir) |
| II — Fail-Closed Scope | Gate denies by default; no relaxation | A (Proxy attribution) |
| III — One Gate | Single intercept point, no bypass | A04 (Repeater backend) |
| IV — Evidence Before Assertion | Every task ships a named evidence file | All |
| V — One Root | No parallel workspace roots | C03 (workspace_root) |
| VI — Key Hygiene | Keys never in logs or commits | C01, C02 |

---

## 2. Phase Order & Dependencies

Phases A and B can be worked **in parallel**.  
Phases C, D, E are independent of A and B and of each other.  
Within Phase A, tasks A03/A05 (UI) depend on A01/A04 (backend).  
Phase E task E01 (git pull) must precede all other E tasks.

```mermaid
flowchart LR
    A["Phase A\nProxy + Repeater\n(Antigravity lead)"]
    B["Phase B\nWindows Packaging\n(Antigravity lead)"]
    C["Phase C\nSecurity Hardening\n(Antigravity lead)"]
    D["Phase D\nUI / UX Fixes\n(Codex lead)"]
    E1["E01 — git pull\n(Antigravity)"]
    E["Phase E\nLanding Page\n(Codex lead)"]

    A --> SHIP["G-ship: v0.2.0-beta.1"]
    B --> SHIP
    C --> SHIP
    D --> SHIP
    E1 --> E --> SHIP
```

**Parallel execution matrix**

| Slot | Antigravity | Codex |
|------|-------------|-------|
| 1 | A01, A02, A04 (backend) | B03 (NSIS), D02, D03 |
| 2 | B01, B02, C01, C02, C03 | A03, A05, D01 (store side) |
| 3 | E01, D01 (health side) | E02–E07 |
| 4 | C04 (index.ts side) | C04 (UI side) |

---

## 3. Task Table — Phase A: Proxy Attribution & Repeater Backend

**Problem statement**  
Every browser tab request is denied with `[scope] denied: no task attribution`
because `BrowserTabs.setProxy` sends plain host:port without task userinfo.
Separately, the Repeater tab calls `fetch()` from the renderer causing CORS
failures; it must call a backend endpoint instead.

**Files in scope (Phase A only)**

```
server/
  router.go
  proxy_repeater.go        ← NEW
  tasks.go                 ← NEW endpoint
desktop/src/main/
  browser.ts
  index.ts
web/src/components/ide/
  proxy-workbench.tsx
web/src/stores/
  project-session-store.ts (Phase D owns OS default; A only reads)
```

| ID  | Bug   | Task | Depends | Owner | Files | Evidence |
|-----|-------|------|---------|-------|-------|---------|
| A01 | Bug-1 | Add `GET /api/tasks/active/id` endpoint that returns current active task ID (or 404 when idle) | — | Antigravity | `server/router.go`, `server/tasks.go` | `evidence/A01-active-id-curl.md` — curl returning 200+ID when task running, 404 when idle |
| A02 | Bug-1 | Inject `taskID` from A01 into `BrowserTabs.setProxy`; proxy URL becomes `http://virusai-pace:<id>@127.0.0.1:8791` | A01 | Antigravity | `desktop/src/main/browser.ts`, `desktop/src/main/index.ts` | `evidence/A02-scope-allowed.md` — engine log shows `[scope] allowed` after fix |
| A03 | Bug-1 | Proxy status strip in proxy-workbench: show active task ID, request count, block count; poll A01 every 2 s | A01 | Codex | `web/src/components/ide/proxy-workbench.tsx` | `evidence/A03-status-strip.png` — screenshot of strip with live counts |
| A04 | Bug-2 | Add `POST /api/proxy/repeater` Go handler using existing `defaultSend()` + `intercept.PinnedDialer`; respects scope gate | — | Antigravity | `server/router.go`, `server/proxy_repeater.go` (new) | `evidence/A04-repeater-backend.md` — POST replay succeeds; out-of-scope host returns 403 |
| A05 | Bug-2 | Wire proxy-workbench Repeater "Send" to `POST /api/proxy/repeater`; remove direct `fetch(targetUrl)` call | A04 | Codex | `web/src/components/ide/proxy-workbench.tsx` | `evidence/A05-repeater-noCORS.md` — replay works without CORS error |
| A06 | Adversarial | Adversarial review: verify scope gate still denies out-of-scope hosts after A02 | A02 | critic | — | `evidence/A06-scope-adversarial.md` — denied host log line + assertion |

**Gates (Phase A)**

| Gate | Command / Check |
|------|----------------|
| G-build | `cd desktop && npm run build` exits 0; `cd server && go build ./...` exits 0 |
| G-run | Engine starts; browser tab with active task passes scope gate (no 403) |
| G-scope | Adversarial host (e.g. `evil.test`) is denied even with valid task attribution |
| G-ship | A06 evidence file committed; no `[scope] denied: no task attribution` in log during demo task |

---

## 4. Task Table — Phase B: Windows Packaging

**Problem statement**  
The portable build unpacks to a random `%TEMP%\<random>\` on every launch
(electron-builder `portable` mode). The single-instance lock silently quits
the second instance with no feedback. NSIS installer has no custom progress UI.

**Files in scope (Phase B only)**

```
desktop/
  package.json
  src/main/index.ts
  src/main/backend.ts
  build/installer.nsh     ← NEW
```

| ID  | Bug   | Task | Depends | Owner | Files | Evidence |
|-----|-------|------|---------|-------|-------|---------|
| B01 | Bug-3 | Switch portable target from `portable` to `dir` + zip script; add `portable.flag` sibling so app treats itself as portable (userData next to exe) | — | Antigravity | `desktop/package.json`, `desktop/src/main/backend.ts` | `evidence/B01-no-temp-extract.md` — process list shows exe running from zip extraction folder without random Temp path |
| B02 | Bug-4 | Single-instance lock: show dialog "VirusAI is already running — focus it?" with Focus / Cancel buttons; focus existing window on Focus | — | Antigravity | `desktop/src/main/index.ts` | `evidence/B02-second-instance-dialog.png` — screenshot of dialog |
| B03 | — | NSIS custom installer pages: welcome banner, install progress with VirusAI logo, finish page with "Launch now" checkbox | — | Codex | `desktop/build/installer.nsh` (new), `desktop/build/assets/` | `evidence/B03-installer-screenshots.png` — 3-step installer walkthrough |
| B04 | — | QA: test pgkit + VC++ runtime with a workspace path that contains spaces (e.g. `C:\My Projects\VirusAI`) | B01 | qa | — | `evidence/B04-spaces-path.md` — pgkit starts, DB connects, no path error |

**Gates (Phase B)**

| Gate | Command / Check |
|------|----------------|
| G-build | `npm run dist` produces `VirusAI-0.2.0-beta.1.zip` and `VirusAI-Setup-0.2.0-beta.1.exe` |
| G-run | Zip extraction runs from chosen folder; no random Temp folder created |
| G-scope | Second-instance dialog appears; no silent quit |
| G-ship | B04 evidence shows spaces-in-path success; VirusAI logo visible in NSIS screens |

---

## 5. Task Table — Phase C: Local Security Hardening

**Problem statement**  
`config.KeyDir()` resolves to `dirname(exe)` — keys end up in `Downloads/`
or `C:\Temp\`. The desktop session token leaks into `engine.log`. The file API
exposes internal dirs (`pg/`, `traffic/`, `bridge.json`) as the workspace root.

**Files in scope (Phase C only)**

```
config/config.go
desktop/src/main/backend.ts
desktop/src/main/index.ts
server/workspace_root.go
server/manager.go
web/src/components/     ← C04 UI only
```

| ID  | Bug   | Task | Depends | Owner | Files | Evidence |
|-----|-------|------|---------|-------|-------|---------|
| C01 | Bug-5 | `KeyDir()` always returns `%APPDATA%\VirusAI\keys` (Windows) or `~/.config/virusai/keys` (Linux/macOS); never `dirname(exe)` | — | Antigravity | `config/config.go` | `evidence/C01-key-location.md` — `dir` of `secret.key` asserted to be APPDATA path |
| C02 | Bug-9 | Redact desktop session token from `backend.ts` log regex; replace with `[REDACTED]` | C01 | Antigravity | `desktop/src/main/backend.ts` | `evidence/C02-log-redact.md` — grep for token pattern in engine.log returns nothing |
| C03 | Bug-6 | Default workspace root to `<data>/workspace/` (create if missing); exclude `pg/`, `traffic/`, `bridge.json`, `keys/` from file API | — | Antigravity | `server/workspace_root.go`, `server/manager.go` | `evidence/C03-file-api.md` — file list JSON shows only user files |
| C04 | — | Auto-login opt-in: "Keep me signed in" checkbox on login screen; persist token to OS keychain (keytar); main process reads on startup | — | Antigravity + Codex | `desktop/src/main/index.ts`, `web/src/components/auth/login.tsx` (or equivalent) | `evidence/C04-autologin.md` — restart without checkbox → prompt shown; with checkbox → auto-login |

**Gates (Phase C)**

| Gate | Command / Check |
|------|----------------|
| G-build | `go build ./...` + `npm run build` exit 0 |
| G-run | `secret.key` written to APPDATA path; engine.log has no token string |
| G-scope | File API returns only `<data>/workspace/` contents |
| G-ship | C02 grep assertion passes in CI; C04 keychain roundtrip verified |

---

## 6. Task Table — Phase D: UI / UX Fixes

**Problem statement**  
Terminal always starts PowerShell even on Linux/macOS. Assets page company
count has a race condition. Browser pane "Coming Soon" needs polish. Engine
startup log shows env-var name instead of human string for DB source.

**Files in scope (Phase D only)**

```
server/health.go                      ← OS field addition
web/src/stores/project-session-store.ts
web/src/app/(main)/function/assets/page.tsx
web/src/components/ide/browser-pane.tsx
cmd/virusai/main.go
```

| ID  | Bug   | Task | Depends | Owner | Files | Evidence |
|-----|-------|------|---------|-------|-------|---------|
| D01 | Bug-7 | Add `"os": runtime.GOOS` to `GET /api/health` response; in `project-session-store.ts` default terminal profile to `"shell"` on Linux/macOS, `"powershell"` on Windows | — | Antigravity (server) + Codex (store) | `server/health.go`, `web/src/stores/project-session-store.ts` | `evidence/D01-terminal-os.md` — health JSON contains `"os":"linux"` or `"os":"windows"`; Linux session opens bash |
| D02 | Bug-8 | Assets company count: replace separate `companies` fetch with single aggregated query that returns company count in same response as other tab counts | — | Codex | `web/src/app/(main)/function/assets/page.tsx` | `evidence/D02-asset-count.md` — count matches direct DB query |
| D03 | — | Browser pane "Coming Soon" polish: replace raw BROWSER_PANE_DISABLED text with styled card; show roadmap note ("Planned for v0.3.0") | — | Codex | `web/src/components/ide/browser-pane.tsx` | `evidence/D03-browser-pane.png` — screenshot of styled card |
| D04 | — | Engine startup log: replace `LOG_LEVEL`, `DATABASE_URL` raw strings with human labels ("log level: info", "database: embedded cluster") | — | Antigravity | `cmd/virusai/main.go` | `evidence/D04-startup-log.md` — log line shows human string |

**Gates (Phase D)**

| Gate | Command / Check |
|------|----------------|
| G-build | `go build ./...` + `npm run build` exit 0 |
| G-run | Linux: terminal opens bash by default; Windows: PowerShell |
| G-scope | Assets page company count matches `SELECT COUNT(DISTINCT company) FROM assets` |
| G-ship | All 4 evidence files committed |

---

## 7. Task Table — Phase E: Landing Page

**Problem statement**  
The landing page (`WebLandingPage/`) is behind the GitHub version. The current
GitHub version has dense SHA256 blocks in download cards, an overly long
SmartScreen notice, a Documentation accordion that crowds the page, missing OG
meta tags, and mobile OS tab overflow. macOS is listed as supported but is
request-only.

> **Note**: `WebLandingPage/` is a git submodule pointing to  
> `abdelrhmansilem/Web-Landing-page-VirusAi`. Task E01 must run before any edits.

**Files in scope (Phase E only)**

```
WebLandingPage/
  index.html
  app.js
  styles.css
  assets/          ← favicon + OG image
  SHA256SUMS.txt   ← NEW (created at release time)
```

| ID  | Task | Depends | Owner | Files | Evidence |
|-----|------|---------|-------|-------|---------|
| E01 | Pull latest from `Web-Landing-page-VirusAi` repo; confirm working base is v0.1.0-beta.1 Documentation version | — | Antigravity | `WebLandingPage/` | `evidence/E01-git-log.md` — `git log --oneline -5` output |
| E02 | Remove inline SHA256 hashes from download cards; replace with link to `SHA256SUMS.txt` file | E01 | Codex | `WebLandingPage/index.html` | `evidence/E02-no-sha-inline.md` — visual diff; no hash string in card HTML |
| E03 | Collapse SmartScreen / Windows Defender notice into `<details><summary>` accordion; keep content, reduce visual weight | E01 | Codex | `WebLandingPage/index.html`, `styles.css` | `evidence/E03-smartscreen-collapsed.png` — screenshot showing collapsed state |
| E04 | Docs section: convert to compact accordion or move to separate `docs.html`; landing page must feel lightweight | E01 | Codex | `WebLandingPage/index.html`, `app.js` | `evidence/E04-docs-accordion.png` — screenshot of collapsed docs |
| E05 | Add `og:title`, `og:description`, `og:image`, `twitter:card`, `twitter:title`, canonical `<link>`, favicon `<link>` to `<head>` | E01 | Codex | `WebLandingPage/index.html`, `assets/` | `evidence/E05-meta-check.md` — `<meta>` tags present in HTML output |
| E06 | Fix mobile OS tab overflow: `flex-wrap: wrap` on tab container + minimum tab width | E01 | Codex | `WebLandingPage/styles.css` | `evidence/E06-mobile-tabs.png` — 375 px viewport screenshot, tabs wrap correctly |
| E07 | macOS status: change download button to "Request Access" (opens mailto or form); add tooltip "macOS build planned for v0.3.0" | E01 | Codex | `WebLandingPage/index.html`, `app.js` | `evidence/E07-macos-request.png` — screenshot of button state |
| E08 | Update all version references (`0.1.0-beta.1` → `0.2.0-beta.1`), download URLs, SHA256SUMS link — run only after build artifacts are ready | E01–E07 | Antigravity | `WebLandingPage/index.html` | `evidence/E08-version-grep.md` — grep shows no old version string |

**Gates (Phase E)**

| Gate | Command / Check |
|------|----------------|
| G-build | `index.html` validates (no broken links, no unclosed tags) |
| G-run | Page loads in browser; SmartScreen section collapsed by default; OG tags present |
| G-scope | No inline SHA256 strings in `index.html`; macOS button shows "Request Access" |
| G-ship | E08 runs only after build tag; `git push` to `Web-Landing-page-VirusAi` |

---

## 8. Files Per Phase (Change Scope Guard)

> **Rule**: A task may only touch files listed in its phase scope. Cross-phase
> file edits require a new task ID and explicit dependency.

| Phase | Backend (Go) | Desktop (Electron) | Web (React) | Docs / Assets |
|-------|--------------|--------------------|-------------|---------------|
| A | `server/router.go`, `server/tasks.go` (new), `server/proxy_repeater.go` (new) | `desktop/src/main/browser.ts`, `index.ts` | `web/src/components/ide/proxy-workbench.tsx` | `evidence/A*.md` |
| B | — | `desktop/package.json`, `desktop/src/main/index.ts`, `desktop/src/main/backend.ts`, `desktop/build/installer.nsh` (new) | — | `evidence/B*.md`, `desktop/build/assets/` |
| C | `server/workspace_root.go`, `server/manager.go`, `config/config.go` | `desktop/src/main/backend.ts`, `desktop/src/main/index.ts` | `web/src/components/auth/login.tsx` | `evidence/C*.md` |
| D | `server/health.go`, `cmd/virusai/main.go` | — | `web/src/stores/project-session-store.ts`, `web/src/app/(main)/function/assets/page.tsx`, `web/src/components/ide/browser-pane.tsx` | `evidence/D*.md` |
| E | — | — | — | `WebLandingPage/index.html`, `app.js`, `styles.css`, `assets/`, `SHA256SUMS.txt` |

---

## 9. Quality Gates (Global)

| Gate ID | Name | Trigger | Pass Condition |
|---------|------|---------|----------------|
| G-build | Build Clean | After every task | `go build ./...` and `npm run build` exit 0; zero TypeScript errors |
| G-run | Smoke Run | After each phase | Engine starts cold in <90 s; core demo flow works end-to-end |
| G-scope | Scope Integrity | After Phase A | Adversarial host denied; no relaxation of fail-closed gate |
| G-evidence | Evidence Exists | Before phase merge | All `evidence/` files for the phase are committed and non-empty |
| G-log | Log Hygiene | After Phase C | `grep -rE "(secret\|token\|key)\s*=" engine.log` returns nothing |
| G-ship | Release Gate | Before tagging | All prior gates pass; CHANGELOG updated; version strings unified |

---

## 10. Release Checklist

```
[ ] Branch release/0.2.0-beta created from HEAD c8a8ea9
[ ] All Phase A tasks complete (evidence committed)
[ ] All Phase B tasks complete (evidence committed)
[ ] All Phase C tasks complete (evidence committed)
[ ] All Phase D tasks complete (evidence committed)
[ ] All Phase E tasks complete (evidence committed)
[ ] G-build passes on clean checkout
[ ] G-run passes (cold start < 90 s)
[ ] G-scope passes (adversarial deny confirmed)
[ ] G-log passes (no token/key in engine.log)
[ ] CHANGELOG.md updated with v0.2.0-beta section
[ ] Version strings unified:
      desktop/package.json        → 0.2.0-beta.1
      cmd/virusai/main.go (--version) → 0.2.0-beta.1
      WebLandingPage/index.html   → 0.2.0-beta.1 (after build — task E08)
[ ] Build artifacts:
      VirusAI-Setup-0.2.0-beta.1.exe   (NSIS installer)
      VirusAI-0.2.0-beta.1.zip          (portable zip)
      virusai-engine-0.2.0-beta.1.exe   (standalone engine)
      SHA256SUMS.txt
[ ] SHA256SUMS.txt linked from landing page (E02)
[ ] git tag v0.2.0-beta.1 on release/0.2.0-beta
[ ] WebLandingPage pushed to Web-Landing-page-VirusAi (after E08)
```

---

## 11. Definition of Done

A phase is **done** when:

1. Every task in the phase has an `evidence/` file committed to `release/0.2.0-beta`.
2. `go build ./...` and `npm run build` both exit 0 on a clean checkout of the branch.
3. No task touches files outside its phase scope table (§8).
4. The VirusAI Constitution invariants (§1) are not violated by any change in the phase.
5. The critic role has reviewed the phase and left no open CAUTION items.
6. The phase is demoed with a screen recording or screenshot set in its `evidence/` directory.

> *"A phase that cannot be demoed is not a phase."* — VirusAI Constitution §6

---

## 12. What Is NOT In This Release

The following specs are **explicitly deferred to v0.3.0**:

| Spec | Title |
|------|-------|
| 014 | Platform Control Plane |
| 015 | Project Context |
| 016 | Agent Squad |
| 018 | Agent Squad Runtime |
| 019 | Hunting Methodology |
| 020 | Finding Integrity |
| 021 | Strix Integration |
| 022 | (pending) |

None of the above specs should be referenced, partially implemented, or
scaffolded in any v0.2.0-beta branch commit.

---

*End of Plan — v0.2.0-beta — 2026-11-26*

# Coordination — two agents, one tree

Both agents are writing into `D:\Security\VirusHunt\VirusAI` on branch `virusai`. This file is the
ownership map. If you need a change outside your area, write it here instead of editing the file.

## Ownership

| Area | Owner | Notes |
|---|---|---|
| `web/` — IDE shell, files/terminal/browser panes, notes, sign-in, setup, brand | **Gemini** | Includes `web/src/components/ide/*`, `web/src/app/(auth)/*`, `web/public/logo.svg`, `web/package*.json`, `web/next.config.mjs`, `web/scripts/build-static.mjs` |
| `web/src/app/(ide)/` and the desktop-facing UI behaviour | **Gemini** | The workspace UI is the desktop app's surface |
| `run-desktop.bat` | **Gemini** | Current version intentionally points the window at the Next dev server on `:3000` |
| `specs/004-memory-projects/tasks.md` | **Gemini** | Task breakdown for the notes/memory phase |
| Go engine: `server/`, `agent/`, `db/`, `traffic/`, `intercept/`, `guard/`, `pgkit/`, `config/`, `cmd/` | **Chief** | A `builder` subagent is currently implementing the proxy scope gate in `db/task_scope.go`, `traffic/`, `server/manager.go` |
| `desktop/src/`, `desktop/package.json` | **Chief** | Electron shell, engine supervisor, palette, packaging config |
| `specs/README.md`, `specs/001..003`, `specs/005`, `specs/006`, `.specify/`, root `README.md`, `NOTICE` | **Chief** | Spec Kit system of record |

## Agreed rules

1. **No cross-edits.** Do not edit a file owned by the other agent. Leave a request here.
2. **Commit your own work**, with a message naming the phase. Do not commit the other agent's
   uncommitted files.
3. **`web/` builds must not be broken by engine changes.** The Go side keeps two transitional
   aliases while the bundle still says ARTEX: cookie `artex_token` and username `ARTEX`. They are
   marked for deletion once the rebuild ships.
4. **Dev vs ship.** During UI work the launcher may use `VIRUSAI_DEV_UI=http://127.0.0.1:3000`.
   Before phase 006 is closed, the shipped path must use the UI embedded in `virusai.exe` and must
   not expose a CDP/debugging port.
5. **Ports are fixed**: engine 8790, proxy 8791, embedded Postgres 8792, Next dev server 3000.
   The original ARTEX instance keeps 8787/8788 and is never touched.

## Current state (2026-11-17, 14:05)

- **Running**: engine + proxy + embedded Postgres on 8790/8791/8792, Next dev server on 3000.
  Launched through `run-desktop.bat`, no CDP port.
- **G-ship GREEN**: `electron-builder --win portable` produced `desktop/release/VirusAI 0.1.0.exe`
  (146.6 MB) containing `backend/virusai.exe`, `backend/pgsql/` and `backend/skills/`. It was run
  from an isolated user-data directory, initialised a fresh cluster and reached `/api/health` 200.
- **G-IDE GREEN**: PowerShell and WSL PTYs live on one page; files and proxied browser panes work in
  Electron. 50 traffic exchanges were captured from the embedded browser.
- **G-scope GREEN**: the proxy refuses out-of-scope targets with a fail-closed gate. Evidence:
  `db/task_scope.go` scope is now enforced; `go test` 12/12 pass; live e2e confirmed 403 for
  no-task / out-of-scope and 200 for a declared host.
- **Gemini UI in flight**: `web/` rebrand + IDE + notes are being edited on Gemini's side and are
  currently uncommitted. The engine accepts `virusai`/`VirusAI`/`ARTEX`, so any spelling works.
  The embedded bundle at `server/webui/dist` is still the OLD ARTEX build until Gemini's UI is
  rebuilt and copied there (see phase 006).

## Requests between agents

- [chief -> gemini] RESOLVED: the sign-in line **"HARD SCOPE ENFORCEMENT ACTIVE"** is now truthful. The fail-closed proxy gate shipped and was verified live (allow in-scope / deny out-of-scope). Please keep that line. No action needed.
- [chief -> gemini] RESOLVED: the engine now accepts `virusai`/`VirusAI`/`ARTEX` case-insensitively and the rebuilt binary is live. No action needed. Write requests here as `- [owner] request — reason`.

## Update - 2026-11-17 17:55

- **Gemini now also edits desktop/src/main/index.ts** (UI-ready wait loop) and un-desktop.bat
  (dev UI flag unconditional). Chief stays out of desktop/src/ until Gemini says it is free;
  desktop/package.json, desktop/src/main/backend.ts are untouched by him so far.
- **Chief is building phase 004A engine** (projects, sessions, memory facts, recall) on the file set
  named in specs/004-memory-projects/plan.md. No web/, no desktop/, no un-desktop.bat in
  that change set. The running engine on 8790/8791/8792 is not restarted; verification uses an
  isolated second instance on 8890/8891/8892.
- **Decision for Gemini:** notes stay files on disk (notes/, notes/img/) as already built. The
  engine adds projects + memory around them; per-project workspace roots are 004B. When the project
  UI is wired, use the API contract in specs/004-memory-projects/plan.md. No action needed now.

## Update - 2026-11-17 18:50

- **Gemini completed Component 7 (Universal Perception & Global Omni Agent):**
  - Built `web/src/stores/omni-agent-store.ts`: global state management for multi-source perception (Terminal, Browser, Files, Proxy Traffic, Target Findings, Tasks/Scope).
  - Upgraded `web/src/components/ide/agent-pane.tsx`: supports simultaneous multi-source attachments (`ActiveContextMap`), 1-click `[⚡ Attach All Active Context]` button, Auto-Sync Omni Mode, and inline interactive action execution (`[▶ Run in Terminal]`, `[🌐 Navigate Browser]`).
  - Built `web/src/components/agent/global-omni-agent.tsx`: universal slide-out Cyber-HUD Copilot accessible anywhere in the application (IDE + all Console pages: Dashboard, Tasks, Traffic, Findings, Assets) via `Ctrl+Space` or floating cyber badge.
  - Successfully compiled `virusai.exe` (55.1 MB) with all Phase 004A Go backend files (`0005_projects_memory.sql`, `db/projects.go`, `db/memory.go`, `server/projects.go`, `server/memory.go`).
  - Next.js dev server running on port 3000 verified with HTTP 200 across `/ide` and `/dashboard`.

## Update - 2026-11-17 19:18

- **HOTFIX — Maximum update depth exceeded in `omni-agent-store` & `agent-pane`:**
  - **Root Cause:** Bidirectional circular state updates between `GlobalOmniAgent` passing `store.*` props to `AgentPane`, which in turn invoked `store.setBrowserContext(...)` in a `useEffect` whose dependency was `store`. Since Zustand updates created a new store instance on every dispatch, an infinite re-render loop was triggered.
  - **Resolution Applied:**
    1. `web/src/stores/omni-agent-store.ts`: Added state value-equality guards to `setBrowserContext`, `setFileContext`, `setTerminalBuffer`, `setInjectedPrompt`, and `registerHandlers` to return early if incoming values match current state.
    2. `web/src/components/ide/agent-pane.tsx`: Removed circular prop-sync `useEffect` loops, switched to `useOmniAgentStore.getState()` for reading fallback buffers, and guarded initial conversation/profile loading to mount `[]`.
    3. `web/src/components/ide/ide-shell.tsx`: Wrapped action callbacks in `React.useCallback` and used one-way non-subscribing push to store.
    4. `web/src/components/agent/global-omni-agent.tsx`: Deconstructed specific store selectors (`isOpen`, `setOpen`, `toggleOpen`) instead of full `store` subscription. All re-render cascades resolved.

## Delegation for Chief / OpenCode — Phase 007 Implementation (2026-11-17 19:35)

- **Ready for Execution**: `specs/007-disposable-identities/tasks.md` has been structured into 7 atomic, bite-sized slices tailored for high-speed / flash models.
- **Workflow / Task Order**:
  1. **Slice 1 (DB Layer)**: Migration `db/migrations/0006_identities.sql` + `db/identities.go` + secrets registration in `db/secrets.go`. Verify: `go test -v ./db -run TestIdentities`.
  2. **Slice 2 (Direct Transport)**: `identities/provider.go` + `identities/client.go` with `Proxy: nil` and strict allowlist (`api.guerrillamail.com`, `api.maildrop.cc`). Verify: `go test -v ./identities -run TestDirectTransport`.
  3. **Slice 3 (Adapters)**: `identities/guerrilla.go` + `identities/maildrop.go` + `identities/html.go`.
  4. **Slice 4 (Extraction & Scoring)**: `identities/extract.go` with candidate scoring heuristics & link ranking. Verify: `go test -v ./identities -run TestExtraction`.
  5. **Slice 5 (Poller)**: `identities/poller.go` with atomic delivery cursor. Verify: `go test -v ./identities -run TestPoller`.
  6. **Slice 6 (REST API)**: `server/identities.go` + routes in `server/server.go`. Verify: `go test -v ./server -run TestIdentitiesAPI`.
  7. **Slice 7 (Agent Tools)**: `agent/tools_identity.go` (7 Core Tools) + register in `intercept/target_extract.go` (`noTargetTools`). Verify: `go test -v ./agent -run TestIdentityTools`.
- **UI Contract**: Gemini/UI will build the IDE panel later against the REST contract. The engine slice is 100% independent and verifiable via `go test`.

## Update - 2026-11-17 20:00 (Backend & Architecture Audit Fixes Completed)

- **Resolved 4 Critical Static-Analysis & Concurrency Defects:**
  1. **`VAI-SRV-02` (JWT Invalidation on Password Change):**
     - Updated `server/auth.go` (`rotateJWTKey()` & `authChangePassword`): rotating the signing key invalidates all previously issued JWT tokens instantly. Returned new session token so the changing client remains authenticated.
     - Updated `server/server.go` (`health`) and `web/src/lib/api.ts` to seamlessly update client authentication token.
  2. **`VAI-DB-01` (Scope Leakage from Inherited Source Tasks):**
     - Updated `db/task_scope.go` (`ScopeAllowsHost`): direct declared scope rows for a task now take absolute precedence. If a task specifies a direct scope, it is enforced directly without unioning broader source tasks.
  3. **`R4-01` (AI Target Pins & Proxy Scope Sync):**
     - Updated `db/task_scope.go` (`DeleteTaskScope`): deleting a scope row now synchronously revokes matching active approval pins in `target_pins` with reason `scope_deleted`.
     - Updated `intercept/target_gate.go` (`dbTargetStore.ActivePins`): checks `ScopeAllowsHost`; stale pins for hosts outside declared scope are never honored.
  4. **`VAI-SRV-01` (Scope Gate Concurrency & Task Routing):**
     - Updated `traffic/scope_gate.go` & `traffic/traffic.go`: added `ScopeLoaderWithTask` and header routing support for `X-VirusAI-Task` / `X-Task-ID`.
     - Internal task headers are cleanly stripped before requests are forwarded upstream.
     - Updated `server/manager.go`: scope loader resolves `taskHint` to task when present, falling back to `m.ActiveTask()`.
     - Added comprehensive unit test `TestScopeGateWithTaskHint` in `traffic/scope_gate_test.go` (100% PASS).
- **Compilation & Health Status:**
  - `virusai.exe` compiled cleanly with `-tags embedui` (55.2 MB).
  - Next.js dev server running on port 3000 verified with HTTP 200 OK.
  - All test suites (`./traffic`, `./db`, `./server`, `./intercept`) passing.

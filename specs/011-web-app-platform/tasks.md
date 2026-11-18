# Tasks Breakdown: Phase 011 — ARTEX to VirusAI Web App Adaptation

**Spec**: [spec.md](./spec.md) | **Plan**: [plan.md](./plan.md)  
**Status**: Implemented & Verified

---

## Task Dependency Flow

```mermaid
flowchart TD
    T01["T-01: Audit & Remove Residual ARTEX Branding"] --> T02["T-02: Clean Storage & Cookie Keys to virusai_*"]
    T01 --> T03["T-03: Visual Assets & Favicon / Logo Verification"]
    
    T02 --> T04["T-04: Implement In-App FolderPickerModal for Web Mode"]
    T04 --> T05["T-05: Enhance Web Bridge File Manager Parity in lib/virusai.ts"]
    
    T05 --> T06["T-06: Web-Native Proxied Browser View in browser-pane.tsx"]
    T06 --> T07["T-07: Scope Gate 403 Integration in Web Browser View"]
    
    T05 --> T08["T-08: Proxy Workbench Burp-Style Raw Editor Parity Review"]
    T08 --> T09["T-09: Live Intercept SSE Queue & Forward/Drop Actions"]
    
    T08 --> T10["T-10: Omni Agent HUD Ctrl+Space Squeeze & Auto-Sync Review"]
    T10 --> T11["T-11: Theme & Color Palette Audit (Jet Black / Cherry Red / Light Mode)"]
    
    T11 --> T12["T-12: TypeScript Check & npm run build:static Verification"]
```

---

## Detailed Task List

### Phase 1: Brand & Storage Cleansing
- [x] **T-01: Audit & Remove Residual ARTEX References**
  - Search all files in `web/src/` for any legacy text references to ARTEX.
  - Update page metadata, headers, titles, and tooltips to say `VirusAI`.
  - Verify zero mentions in user-facing UI.

- [x] **T-02: Standardize Storage Keys on `virusai_*`**
  - Deprecate fallback reads to `artex_token` in `web/src/lib/auth.ts` and `web/src/proxy.ts`.
  - Deprecate fallback to `artex_chat_send_mode` in `web/src/lib/chat-send-mode.ts`.
  - Ensure all tokens, cookies, and local storage keys use `virusai_` prefixes.

- [x] **T-03: Visual Identity Assets Verification**
  - Verify `icon.png`, `favicon.ico`, and `logo.svg` in `web/public/` and `src/app/` display the official VirusAI Cyber Shield.
  - Ensure `VirusAiLogo` component is used in sidebar header and login/setup pages.

---

### Phase 2: Web Workspace & File Manager Parity
- [x] **T-04: In-App FolderPickerModal Component**
  - Build `@/components/project/folder-picker-modal.tsx` to replace `window.prompt()`.
  - Fetch folders via `/api/workspace/list` (filtered for directories).
  - Allow operators to navigate subdirectories and create new project folders visually.

- [x] **T-05: Enhance Web Bridge File Operations**
  - Ensure `createWebBridge().fs` in `web/src/lib/virusai.ts` handles all operations cleanly:
    - `list`, `read`, `write`, `mkdir`, `remove`, `rename`.
  - Support image preview loading through `/api/workspace/download?path=...`.

---

### Phase 3: Web-Mode Proxied Browser Pane
- [x] **T-06: Web-Native Proxied Browser View**
  - Update `web/src/components/ide/browser-pane.tsx` to provide active browsing in web mode instead of the "Desktop App Required" placeholder.
  - Implement dual engine (Electron WebContentsView on Desktop, sandboxed iframe on Web).
  - Include navigation bar: back, forward, reload, address bar, dev tools toggle, and proxy mode toggle.

- [x] **T-07: Scope Gate In-Browser Error Page**
  - Display branded VirusAI `403 Target Out of Scope` banner when attempting navigation to an unapproved host.

---

### Phase 4: Proxy Workbench & Interceptor Polish
- [x] **T-08: Burp-Style Raw Request Editor Parity**
  - Verify two-way synchronization in `proxy-workbench.tsx`:
    - Editing method dropdown updates the raw request line.
    - Editing the raw request line updates the dropdown and URL input.
  - CodeMirror syntax highlighting for HTTP request/response text.

- [x] **T-09: Live Intercept SSE Queue & Action Handlers**
  - Verify live SSE connection to `/api/intercept/pending`.
  - Verify `Forward`, `Drop`, and `Always Allow` buttons update the engine state immediately.

---

### Phase 5: Omni Agent HUD & Visual Theme Audit
- [x] **T-10: Omni Agent HUD `Ctrl+Space` Layout & Squeeze**
  - Verify pressing `Ctrl+Space` smoothly squeezes the workspace width (`calc(100% - 460px)`).
  - Confirm background context capture for `@Terminal`, `@Browser`, `@File`, `@Proxy`, `@Findings`, and `@Tasks`.

- [x] **T-11: Theme Harmonization & Light Mode Contrast Audit**
  - Audit all components against the official palette:
    - Dark: Jet Black `#0B0B0C`, Obsidian `#111215`, Cherry Red `#C8102E`, Smoke Grey `#8A8D93`.
    - Light: Zinc `#F8FAFC`, Crisp Slate `#0F172A`, High-contrast borders `#E2E8F0`.
  - Ensure zero unreadable dark-on-dark or light-on-light bugs across table rows, dropdowns, and modals.

---

### Phase 6: Build & Distribution Verification
- [x] **T-12: Compilation & Static Export Verification**
  - Run `npx tsc --noEmit` inside `web/` to guarantee 0 TypeScript errors. (Verified: PASS, 0 errors).
  - Run `npm run build:static` to compile the optimized production bundle into `server/webui/dist`. (Verified: PASS, 35 pages exported).
  - Build `virusai.exe` with `-tags embedui` to embed the new UI. (Verified: PASS, 64.1 MB binary).

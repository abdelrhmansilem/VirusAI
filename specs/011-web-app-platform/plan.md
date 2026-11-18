# Implementation Plan: Phase 011 — ARTEX to VirusAI Web App Adaptation

**Branch**: `011-web-app-platform` | **Date**: 2026-11-18 | **Spec**: [spec.md](./spec.md)

---

## 1. Summary of Technical Approach

The goal of Phase 011 is to adapt the existing Next.js web application (`web/`) so that it operates as a first-class, standalone **VirusAI Web App** that delivers 100% parity with the Desktop App.

### Core Differences to Bridge:

```mermaid
flowchart TD
    subgraph DesktopOnly ["Desktop-Only Electron APIs"]
        E1["dialog.showOpenDialog() -> Native Folder Dialog"]
        E2["WebContentsView -> Native Proxied Browser View"]
        E3["protocol.registerSchemes('virusai-file')"]
        E4["Electron IPC 'fs:*' for disk access"]
    end

    subgraph WebAppParity ["Web App Parity Implementations"]
        W1["In-App Server-Side Folder Browser Modal (/api/workspace/dirs)"]
        W2["Proxy-Rewriting Iframe Sandbox or Web Streamed Canvas"]
        W3["HTTP File Endpoint (/api/workspace/download?path=...)"]
        W4["REST API (/api/workspace/*) via createWebBridge() in lib/virusai.ts"]
    end

    E1 -.->|Replaced By| W1
    E2 -.->|Replaced By| W2
    E3 -.->|Replaced By| W3
    E4 -.->|Replaced By| W4
```

---

## 2. Detailed Technical Workstreams

### Workstream 1: Residual Brand & Artifact Cleansing
- **File Audit**: Scan and eliminate any remaining mentions of `ARTEX` or upstream repositories across `web/src/` (comments, translation keys, meta tags, config titles).
- **Storage Migration**: Deprecate fallback checks for `artex_token` and `artex_chat_send_mode`. Standardize exclusively on `virusai_token` and `virusai_*` keys.
- **Visual Assets**: Verify all icons (`icon.png`, `favicon.ico`, `logo.svg`) render the official VirusAI Cyber Shield.

### Workstream 2: In-App Folder Browser Modal for Web Mode
- **Problem**: In desktop mode, `window.virusai.app.chooseFolder()` calls Electron's native `dialog.showOpenDialog`. In web mode, `createWebBridge()` currently falls back to `window.prompt()`, which is clunky.
- **Solution**:
  - Implement a dedicated `<FolderPickerModal />` component in `@/components/project/folder-picker-modal.tsx`.
  - Connect it to `GET /api/workspace/dirs?path=...` (or `/api/workspace/list` filtered by `dir: true`).
  - Operators can navigate directories visually, see existing folders, create new subfolders on the fly, and confirm their selection.

### Workstream 3: Web-Mode Proxied Browser (Eliminating the "Desktop App Required" Barrier)
- **Problem**: `browser-pane.tsx` currently shows:
  *"Embedded browsing needs the desktop app. In browser mode, open the target in a normal tab..."*
- **Solution**:
  - Provide a browser-native inspection frame inside `browser-pane.tsx`:
    1. **Proxy-Stream Mode**: Route iframe requests through `/api/browser/view?url=...` where the Go engine acts as a reverse proxy, stripping `X-Frame-Options` and `Content-Security-Policy` headers and injecting the recording proxy hook.
    2. **Direct PAC Mode**: If the operator is testing external targets, provide a 1-click "Copy Proxy Command" / "Download PAC" badge that configures their browser to route through `:8791`.
    3. Render the full browser chrome (back, forward, reload, address bar, scope badge, screenshot button).

### Workstream 4: Burp-Style Raw Request Editor & Interceptor Polish
- Ensure `proxy-workbench.tsx` maintains complete parity with Phase 010:
  - CodeMirror syntax highlighting for HTTP requests and responses.
  - Live two-way synchronization between method/URL controls and the raw text editor.
  - WebSocket/SSE streaming for pending intercepted requests with Forward/Drop actions.
  - Response rendering with Headers, Raw, HTML Preview, and Hex dump tabs.

### Workstream 5: Omni Agent HUD & Context Synchronization
- Keybinding `Ctrl+Space` triggers the squeezable layout (`calc(100% - 460px)`).
- Omni context automatically gathers `@Terminal` (last 1,200 chars), `@Browser` (active URL/DOM), `@File` (open editor code), `@Proxy` (last HTTP flow), `@Findings`, and `@Tasks`.
- Streaming responses with Markdown rendering and collapsible tool execution accordions.

### Workstream 6: Strict Color Palette & Ergonomic Light Mode Audit
- Dark Theme:
  - Deep obsidian backgrounds (`#0B0B0C`, `#111215`, `#181A20`).
  - Cherry Red accents (`#C8102E`, hover `#9B0C23`, focus ring `#C8102E`).
  - Smoke Grey typography (`#8A8D93`).
- Light Theme:
  - Pure zinc canvas (`#F8FAFC`, `#FFFFFF`), deep slate text (`#0F172A`), high-contrast borders (`#E2E8F0`).
  - Eliminate any remaining hardcoded black or white styles in table rows and dialogs.

---

## 3. Build & Deployment Verification

1. **Static Build for Embedded Distribution**:
   ```bash
   cd web
   npm run build:static
   ```
   Ensures the built artifact copies cleanly to `server/webui/dist` without build or lint errors.

2. **Standalone Web Server Mode**:
   ```bash
   npm run dev
   # OR
   npm run build && npm run start
   ```
   Ensures the app runs directly in Chrome/Edge at `http://localhost:3000` with full functionality talking to Go engine `:8790`.

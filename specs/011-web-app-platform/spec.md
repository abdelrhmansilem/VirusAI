# Feature Specification: Phase 011 — Complete Adaptation of ARTEX Web App to VirusAI

**Feature Branch**: `011-web-app-platform`  
**Created**: 2026-11-18  
**Updated**: 2026-11-18  
**Status**: In Progress / Specification Approved  
**Input**: Comprehensive adaptation of the upstream ARTEX web frontend (`web/`) to achieve 100% functional, logical, architectural, and visual parity with the VirusAI Desktop App.

---

## 1. Goal & Context

VirusAI originated as an offensive security workspace with a custom Go engine, embedded PostgreSQL, recording proxy, and an Electron desktop shell. The `web/` directory contains the Next.js 16 / React 19 web application forked from ARTEX.

While the desktop application used Electron preload bridges (`window.virusai`) for native OS interaction (host PTY, Electron WebContents browser views, native folder dialogs), the **VirusAI Web App** must deliver the **exact same user experience, offensive logic, and visual fidelity** when accessed directly through any modern web browser, eliminating Electron dependencies while preserving 100% feature parity.

---

## 2. Desktop Parity Matrix (The Requirements)

To match the Desktop App identically, the Web App must satisfy every specification established in Phases 001–010:

| Subsystem | Desktop App Implementation | Web App Target (100% Parity) | Parity Status |
|---|---|---|---|
| **Branding & Identity** | VirusAI 0.1.0, Jet Black / Cherry Red | Complete removal of all ARTEX references, VirusAiLogo throughout | 95% Done (Audit needed) |
| **Tri-Pane IDE Workspace** | Files + Terminal + Browser + Detachable panes | Responsive CSS grid / resizable split panels (`react-resizable-panels`) | Built |
| **Terminal Shell** | ConPTY / WinPTY (PowerShell + WSL) over `/api/pty` | `@xterm/xterm` connected directly to Go engine's `/api/pty` WebSocket | Built & Verified |
| **Workspace File Explorer** | Electron IPC (`fs:*`) | Direct REST API (`/api/workspace/*`) with New File/Folder modals | Parity Bridge active |
| **Folder Selection Dialog** | Electron `dialog.showOpenDialog` | In-app Server-Side Folder Browser Modal (`/api/workspace/dirs`) | Needs In-App Modal |
| **Proxied Security Browser** | Electron `WebContentsView` | Server-Side Proxy Rewriter / Web Streamed Browser Canvas | Needs Web Solution |
| **Burp-Style Proxy Workbench** | Raw Request/Response Editor, Intercept, Repeater | CodeMirror Raw HTTP Editor, 2-way sync, SSE Intercept queue | Built in Spec 010 |
| **Fail-Closed Scope Gate** | Enforced at Go proxy (`traffic/scope_gate.go`) | Same engine enforcement with explicit 403 denied banner in Web UI | Built & Verified |
| **Omni Agent HUD** | `Ctrl+Space` squeezable HUD with context pills | Squeezable HUD (`calc(100% - 460px)`), background sync, token streaming | Built in Spec 009/010 |
| **Memory & Projects** | Project Switcher + Durable Memory Facts | Top-bar project switcher, session tracking, promote finding to lesson | Built |
| **Theme System** | Jet Black `#0B0B0C`, Grey `#8A8D93`, Red `#C8102E` | Semantic theme tokens in `globals.css` with high-contrast Light Mode | Built & Verified |

---

## 3. User Scenarios & Prioritized User Stories

### User Story 1 — 100% Brand Cleanliness & Zero-Artex Residue (Priority: P1)
**Description**:  
As an operator, every screen, label, meta tag, favicon, tooltip, local storage key, and cookie in the Web App must reflect **VirusAI**; zero mentions of "ARTEX" or third-party legacy branding may appear in user-facing UI.

**Acceptance Scenarios**:
1. **Given** the login or setup page, **When** inspected, **Then** page titles, logos, SVG watermarks, and footer notices read `VirusAI` exclusively.
2. **Given** local storage and cookies, **When** signing in, **Then** tokens are stored as `virusai_token` with zero dependence on `artex_token`.
3. **Given** all 22 navigation routes under `web/src/app/`, **When** auditing text strings, **Then** 0 occurrences of ARTEX remain.

---

### User Story 2 — Browser-Native Workspace File Manager (Priority: P1)
**Description**:  
As a security researcher working in the Web App, I need to browse, create, edit, save, rename, and delete files inside my project directory with zero differences from the desktop app.

**Acceptance Scenarios**:
1. **Given** the right-hand file tree in `/ide`, **When** clicking `New File` or `New Folder`, **Then** a sleek modal prompts for the path and creates the file on the server via `/api/workspace/write` or `/api/workspace/mkdir`.
2. **Given** a project directory with subfolders, **When** switching projects or clicking `Select Local Folder`, **Then** an in-app server folder navigation modal allows choosing any server-accessible folder without relying on Electron's native dialog.
3. **Given** markdown notes with embedded screenshots (`notes/img/*.png`), **When** viewing in Review mode, **Then** images resolve cleanly via `/api/workspace/download?path=...`.

---

### User Story 3 — In-Browser Proxied Web View (Priority: P1)
**Description**:  
As a penetration tester, I need to inspect and navigate target web applications inside the Web App's Browser pane without receiving "Embedded browsing needs the desktop app".

**Acceptance Scenarios**:
1. **Given** the Browser pane in `/ide` or `/function/browser`, **When** entering an in-scope URL, **Then** the page renders inside the app and all requests/responses are captured in Proxy History.
2. **Given** targets with `X-Frame-Options: DENY`, **When** requested in web mode, **Then** the engine's proxy stripping middleware or web canvas viewer bypasses framing restrictions safely.
3. **Given** an out-of-scope navigation attempt, **Then** the browser pane displays the VirusAI Fail-Closed Scope 403 page.

---

### User Story 4 — Full Burp-Style Interceptor & Repeater Parity (Priority: P2)
**Description**:  
As an analyst testing web vulnerabilities, I need the Web App's Proxy Workbench (`/function/proxy`) to function identically to Burp Suite Repeater and Intercept:
- Two-way sync: editing the Raw HTTP request line (`POST /api/v1/auth HTTP/1.1`) immediately updates the Method and URL inputs; modifying Method/URL immediately rewrites the Raw HTTP editor.
- Live Intercept: outbound requests pause in Pending state with real-time SSE notifications; operators can edit payloads and click Forward or Drop.

---

### User Story 5 — Omni Agent Copilot with Multi-Context Perception (Priority: P2)
**Description**:  
As an operator, pressing `Ctrl+Space` opens the Omni Agent HUD, smoothly compressing the underlying IDE width without hiding lines or terminal logs. The agent automatically perceives Terminal output, open editor files, proxy history, and findings.

---

## 4. Visual Identity & Theme Specifications

- **Dark Theme Tokens**:
  - Background Canvas: Jet Black `#0B0B0C`
  - Cards & Sidebars: Obsidian `#111215` / Elevated `#181A20`
  - Brand Primary / CTA: Cherry Red `#C8102E` (glow: `rgba(200, 16, 46, 0.4)`)
  - Typography & Borders: Smoke Grey `#8A8D93` / Border `rgba(255, 255, 255, 0.08)`
- **Light Theme Tokens**:
  - Background: Crisp Zinc `#F8FAFC`
  - Cards & Surfaces: `#FFFFFF`
  - Text: Deep Slate `#0F172A`
  - Borders: `#E2E8F0`
  - Accent: `#C8102E`

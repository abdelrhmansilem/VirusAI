# VirusAI — Official Documentation & Architecture Guide

> **VirusAI** is an advanced Offensive Security IDE and Autonomous AI Pentesting Workspace designed for Red Teams, Bug Hunters, and Security Engineers. It unifies code editing, multi-shell terminals, an instrumented proxy, an embedded browser, and autonomous AI agents into a single desktop and web workspace.

---

## 1. System Architecture

```
┌────────────────────────────────────────────────────────────────────────┐
│                        VirusAI Desktop Shell                           │
│                      (Electron + Native Preload)                       │
├────────────────────────────────────────────────────────────────────────┤
│                           Web UI Layer                                 │
│          Next.js Static Bundle · Tailwind CSS · shadcn/ui              │
│   (AppSidebar · IdeShell · ProxyWorkbench · Terminal · OmniAgent HUD)  │
├────────────────────────────────────────┬───────────────────────────────┤
│          Go Engine (virusai.exe)       │     Native Proxy (Port 8791)  │
│   - Embedded PostgreSQL (Port 8792)    │   - Interception & Repeater   │
│   - JWT Auth & RBAC                    │   - Fail-Closed Scope Gate    │
│   - PTY Manager (PowerShell/WSL)       │   - Per-Task Traffic Marker   │
│   - Workspace & Project File APIs      │   - Raw Request/Response Sync │
│   - Disposable Email & OTP Kit (Go)    │   - SSL Bump & CA Generation  │
│   - Hermes Memory & Project DB         │                               │
└────────────────────────────────────────┴───────────────────────────────┘
```

### Network Ports & Endpoints
- **`127.0.0.1:8790`**: Primary REST API & Embedded Web SPA.
- **`127.0.0.1:8791`**: Interception & Recording Proxy (upstream scope gate).
- **`127.0.0.1:8792`**: Embedded PostgreSQL Cluster managed automatically via `pgkit`.

---

## 2. Core Subsystems

### A. Focused Security IDE (`/ide`)
- **Dual Bridge Architecture**: Seamlessly operates in both Electron Desktop mode (via native IPC `window.virusai`) and standard Web browser mode (via Go backend `/api/workspace`).
- **Review-First Markdown Viewer**: Markdown reports and notes open in **Review (preview)** mode by default to prevent visual clutter, with instant toggle to Raw Edit or Split mode.
- **Inline Workspace Creator**: Create files (Markdown, Python scripts, JSON payloads) or folders directly from the tree without leaving the editor.
- **Image Paste Support**: Pasting screenshots (`Ctrl+V`) automatically stores PNG files in `notes/img/` and inserts relative markdown links.

### B. Interceptor & Proxy Workbench (`/function/proxy`)
- **Burp Suite-Style Raw Request Editor**: Full two-way synchronized raw HTTP editor (Request Line + Headers + Body). Changing the HTTP method dropdown immediately updates the request line, and editing the raw text updates method and target URL.
- **Fail-Closed Scope Gate**: Enforces strict domain and CIDR whitelisting. Requests outside scope are refused immediately before DNS dial.
- **Per-Task Traffic Attribution**: Every request passing through the proxy is marked with connection-level task metadata (`X-VirusAI-Task`), preventing tasks from leaking traffic into other tasks.
- **Client Header Scrubbing**: Strips client-supplied task headers to prevent spoofing or authorization bypass.

### C. Multi-Shell Terminal Workspace (`/function/terminal`)
- **Concurrent Shells**: Run native Windows PowerShell and WSL (Linux) instances side-by-side in independent tabs.
- **Interactive PTY**: Full ANSI color, cursor addressing, window resizing, and process reflow.
- **Profile Selector**: Switch seamlessly between PowerShell, Bash, and Command Prompt.

### D. Security Browser (`/function/browser`)
- **Pre-Instrumented Traffic**: Automatically routes all browser navigation through the local proxy (`127.0.0.1:8791`) with CA trust installed.
- **Multi-Tab Support**: Open multiple targets with independent navigation histories and devtools inspection.

### E. Global Omni AI Agent HUD (`Ctrl+Space`)
- **Floating Launcher**: Ultra-compact 32px circular icon badge in the bottom-right corner.
- **Continuous Multi-Surface Context Perception**: The AI Agent continuously inspects and understands the entire workspace (Terminal output, Browser DOM, Files, Proxy history, Findings, Tasks) in the background without manual context attachment bars.
- **Screen Squeeze**: Opening the Omni Agent dynamically squeezes the active workspace horizontally, ensuring open windows are never hidden behind the agent drawer.

### F. Disposable Identities & OTP Engine (Phase 007)
- **Native Go Implementation**: Zero external Python dependencies.
- **Automated Verification Extraction**: Generates temporary disposable email accounts, monitors incoming mailboxes, and automatically extracts OTP codes and verification links for automated sign-up / account recovery tests.

---

## 3. Spec Kit Phase Roadmap

| Phase | Title | Description | Status |
|:---:|---|---|:---:|
| **001** | `001-engine-baseline` | Standalone Go engine, embedded PostgreSQL, auth tokens | **Implemented** ✅ |
| **002** | `002-ide-workspace` | Multi-shell terminal, instrumented browser, file tree & editor | **Implemented** ✅ |
| **003** | `003-interceptor` | Burp-like proxy, scope gate, intercept/forward/replay | **Implemented** ✅ |
| **004** | `004-memory-projects` | Project workspaces, Hermes persistent memory, web workspace bridge | **Implemented** ✅ |
| **005** | `005-providers-skills` | Multi-provider LLMs, offensive skills library, MCP servers | **In Progress (OpenCode)** ⏳ |
| **006** | `006-distribution` | Standalone executable, Windows installer, branding icons | **Implemented (Portable)** ✅ |
| **007** | `007-disposable-identities` | Disposable emails, OTP and link extraction in native Go | **Implemented** ✅ |
| **008** | `008-backend-hardening` | SSRF notify guard, adopted DB cleanup, per-task proxy attribution | **Implemented** ✅ |
| **009** | `009-unified-ide-omni-ui` | Unified AppSidebar, standalone routes, Omni Agent HUD | **Implemented** ✅ |
| **010** | `010-workspace-proxy-omni-polish` | Sticky header anchor, Burp raw request editor, theme harmonization | **Implemented** ✅ |

---

## 4. Build & Run Commands

Run these from a clone of the repository. Windows and Unix differ only in the executable
suffix (`virusai.exe` on Windows) and the data directory you pass.

### Where the store and the keys live

By default both are per-user, so extracting the engine into a folder writes nothing beside the
executable: the data directory (traffic index, task files, transcripts, embedded PostgreSQL cluster)
and `jwt.key` / `secret.key` go to `%APPDATA%\VirusAI` on Windows, `~/Library/Application
Support/VirusAI` on macOS, and `$XDG_DATA_HOME/virusai` (or `~/.local/share/virusai`) on Linux.
`--data`, `VIRUSAI_DATA_DIR` and `VIRUSAI_JWT_KEY_DIR` override them.

`--portable` (or a `portable.flag` file next to the binary, or `VIRUSAI_PORTABLE=1`) keeps both
beside the executable instead, together. That is deliberate: a portable store whose key stayed on the
machine that created it cannot be opened anywhere else. The consequence is real - **a copied or lost
stick is a readable store** - so use it only for a machine you control.

An existing installation that still has `data/` beside the executable is not migrated silently: the
engine refuses to start, names both directories, and offers the three ways forward (move it, point
`--data` at it, or run `--portable`).

### 1. Run Engine Standalone (Go Backend with Embedded UI)
```bash
go build -tags embedui -o virusai ./cmd/virusai
./virusai -addr 127.0.0.1:8790 -proxy 127.0.0.1:8791 -data "<data dir>"
```

### 2. Run Desktop App (Electron)
```bat
run-desktop.bat
```

The packaged desktop shell is Windows-only today. On Linux and macOS the engine serves the same
UI from its embedded bundle, so use `./start.sh` and open `http://127.0.0.1:8790`.

### 3. Build Web Static Bundle
```bash
cd web
npm run build:static
```

---

## 5. Security & Isolation Guidelines
- **Confidentiality**: LLM API keys are stored encrypted at rest via AES-GCM and never returned in plain text via API responses.
- **Fail-Closed Networking**: The proxy will drop requests immediately if target hostname resolution fails or violates the active task's declared scope.
- **Process Isolation**: Embedded PostgreSQL runs under isolated user directories and is gracefully terminated on exit (`pg_ctl stop -m fast`).

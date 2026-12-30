# 🛡️ VirusAI

> **The Sovereign Offensive Security Workspace & Autonomous Pentesting IDE**

[![License: AGPL v3](https://img.shields.io/badge/License-AGPL_v3-red.svg)](LICENSE)
[![Go: 1.26+](https://img.shields.io/badge/Go-1.26+-00ADD8.svg?logo=go)](https://golang.org)
[![Electron: 45](https://img.shields.io/badge/Electron-45-47848F.svg?logo=electron)](https://electronjs.org)
[![Next.js: 16](https://img.shields.io/badge/Next.js-16-black.svg?logo=next.js)](https://nextjs.org)
[![PostgreSQL: 16 Embedded](https://img.shields.io/badge/PostgreSQL-16_Embedded-336791.svg?logo=postgresql)](https://postgresql.org)
[![Scope: Fail--Closed](https://img.shields.io/badge/Scope_Gate-Fail--Closed-success.svg)](#security--defensive-boundaries)
[![VDP: Unpaid](https://img.shields.io/badge/VDP-Unpaid_Disclosure-blue.svg)](SECURITY.md)
[![PRs Welcome](https://img.shields.io/badge/PRs-welcome-brightgreen.svg)](CONTRIBUTING.md)

**VirusAI** is an advanced offensive-security workspace and autonomous penetration testing platform for Red Teams, Bug Bounty Hunters, and Security Engineers. It eliminates the friction of juggling disconnected tools (Burp Suite, VS Code, multiple terminals, browser devtools, and web LLMs) by unifying them into a single, cohesive, privacy-first desktop and web platform.

> [!NOTE]
> **Status (`0.2.0-beta`):** VirusAI is actively completing its `specs/` roadmap toward full open-source release. You can clone, build, run, test, and contribute today. Security researchers are welcome to review the codebase under our [unpaid Vulnerability Disclosure Program (VDP)](SECURITY.md).

---

## 📑 Table of Contents

- [System Architecture](#system-architecture)
- [Key Features](#key-features)
- [Dual-Platform Model (Desktop & Web)](#dual-platform-model-desktop--web)
- [Network Ports & Endpoints](#network-ports--endpoints)
- [Quick Start](#quick-start)
- [Runtime Directory Layout](#runtime-directory-layout)
- [Core Subsystems Deep-Dive](#core-subsystems-deep-dive)
  - [1. Tri-Pane Security IDE](#1-tri-pane-security-ide)
  - [2. Interceptor & Proxy Workbench](#2-interceptor--proxy-workbench)
  - [3. Multi-Shell Interactive Terminal](#3-multi-shell-interactive-terminal)
  - [4. Instrumented Security Browser](#4-instrumented-security-browser)
  - [5. Autonomous Omni AI Copilot HUD](#5-autonomous-omni-ai-copilot-hud)
  - [6. Native Disposable Identities & OTP Engine](#6-native-disposable-identities--otp-engine)
  - [7. Offensive Security Skills Library](#7-offensive-security-skills-library)
  - [8. Vulnerability Findings & Reporting Engine](#8-vulnerability-findings--reporting-engine)
- [Security & Defensive Boundaries](#security--defensive-boundaries)
- [Building from Source](#building-from-source)
- [Repository Layout](#repository-layout)
- [Contributing & Community](#contributing--community)
- [Responsible Use](#responsible-use)
- [Licence & Provenance](#licence--provenance)

---

## System Architecture

```
┌───────────────────────────────────────────────────────────────────────────────────┐
│                                 VIRUSAI WORKSPACE                                 │
│                                                                                   │
│  ┌──────────────────────────────────────┐  ┌───────────────────────────────────┐  │
│  │     Desktop Shell (Electron 45)      │  │      Web Platform (Next.js 16)    │  │
│  │  - Context-Isolated Native Preload   │  │  - Static SPA Export / Browser    │  │
│  │  - ConPTY Multi-Shell Bridge         │  │  - Server Folder Picker Modal     │  │
│  │  - WebContentsView Chromium Tabs     │  │  - WebSocket-streamed Xterm.js    │  │
│  │  - Dynamic Portfinder (:8790/:8791)  │  │  - Streaming Proxy Web View       │  │
│  └──────────────────────────────────────┘  └───────────────────────────────────┘  │
│                                        │    │                                     │
├────────────────────────────────────────┼────┼─────────────────────────────────────┤
│                                        ▼    ▼                                     │
│                           HTTP REST / SSE / WebSocket (:8790)                     │
├───────────────────────────────────────────────────────────────────────────────────┤
│                               CORE ENGINE (virusai.exe)                           │
│                                                                                   │
│  ┌───────────────────┐  ┌────────────────────┐  ┌──────────────────────────────┐  │
│  │  Omni Agent HUD   │  │ Disposable Mailbox │  │   PTY Terminal Supervisor    │  │
│  │  - Autonomous Loop│  │  - Native Go Impl  │  │   - ConPTY / WinPTY          │  │
│  │  - Context Sensor │  │  - OTP Regex Extr. │  │   - Concurrent PowerShell/WSL│  │
│  │  - Safety Guard   │  │  - Evidence Link   │  │   - WebSocket Streaming      │  │
│  └───────────────────┘  └────────────────────┘  └──────────────────────────────┘  │
│  ┌───────────────────┐  ┌────────────────────┐  ┌──────────────────────────────┐  │
│  │ Task Orchestrator │  │ Memory & Projects  │  │   Offensive Skills (50 Lib)  │  │
│  │  - Execution Tree │  │  - Hermes Memory   │  │   - api-recon, bbot, edr     │  │
│  │  - State Machine  │  │  - Finding Retests │  │   - codeaudit, scopesentry   │  │
│  └───────────────────┘  └────────────────────┘  └──────────────────────────────┘  │
│                                        │    │                                     │
├────────────────────────────────────────┼────┼─────────────────────────────────────┤
│                                        ▼    ▼                                     │
│              SQL Connection Pool (:8792)    Upstream Proxy Loop (:8791)           │
│                                        │    │                                     │
│  ┌─────────────────────────────────────▼─┐  ┌──────────────────────────────────▼┐ │
│  │      Embedded PostgreSQL Cluster      │  │     Security Intercept Proxy      │ │
│  │  - Managed via pgkit (Port 8792)      │  │  - Go HTTP/HTTPS MitM Engine      │ │
│  │  - Durability: fsync=on, full_writes  │  │  - Burp Raw 2-Way Request Editor  │ │
│  │  - Isolated to 127.0.0.1              │  │  - Fail-Closed Scope Gate         │ │
│  │  - Zero external DB/Docker required   │  │  - Per-Task Traffic Marker        │ │
│  └───────────────────────────────────────┘  └───────────────────────────────────┘ │
└───────────────────────────────────────────────────────────────────────────────────┘
```

---

## Key Features

- **Zero Prerequisites, Zero Docker:** The engine supervises its own private PostgreSQL 16 cluster (`pgkit`). No external database, no Docker containers, and no administrator rights needed. Release bundles carry the pinned PostgreSQL binaries on **every platform** — the Windows desktop installer and the engine zips (Linux amd64/arm64, macOS amd64/arm64, Windows) all include `pgsql/` next to the engine, and `pgkit` finds it on any OS. `scripts/fetch-postgres.ps1` remains for source builds.
- **Tri-Pane Ergonomic IDE:** Code editor, multi-shell terminal, and instrumented browser live in a unified resizable interface with detachable panels.
- **Burp Suite-Style Proxy Workbench:** Full 2-way synchronized raw HTTP request/response editor, live intercept/pause/forward/drop controls, and Repeater.
- **Fail-Closed Scope Gate:** Strictly drops any out-of-scope egress with an immediate `403 Forbidden` before a DNS dial or socket connection is ever made.
- **Concurrent Multi-Shells:** Run native Windows PowerShell and WSL (Linux) instances concurrently side-by-side in independent tabs with full ANSI color and cursor addressing.
- **Continuous Context Perception (Omni Agent):** The AI Agent (`Ctrl+Space`) automatically inspects the active terminal buffer, open editor files, live browser DOM, and proxy flows without manual copy-pasting.
- **Native Disposable Identities (Go):** Instantly provision temporary email addresses, poll mailboxes in the background, and extract OTP codes and verification links automatically.
- **Bundled Offensive Skills Library:** 50 curated skills for reconnaissance, vulnerability exploitation, EDR evasion, patch diffing, and code auditing.
- **Dynamic Port Collision Discovery:** Probes and assigns sequential ports automatically if default ports (`8790`, `8791`, `8792`) are occupied by existing services.
- **Production Hardened & Audited:** HttpOnly `SameSite=Strict` session cookies (`__Host-` prefixed over TLS), IP rate-limiting, SSRF dial guards, Prometheus metrics (`/metrics`), and persistent 90-day guard audit logs.

---

## Dual-Platform Model (Desktop & Web)

VirusAI delivers 100% functional parity across both deployment targets:

| Subsystem | Desktop Application (Electron 45) | Web Application (Next.js 16 SPA) |
| :--- | :--- | :--- |
| **Terminal** | Native ConPTY / WinPTY | `@xterm/xterm` over WebSocket `/api/pty` |
| **Filesystem** | Scoped Native Electron FS Bridge (`fsbridge.ts`) | Jailed REST Workspace APIs (`/api/workspace/*`) |
| **Folder Selection** | Native OS Dialog (`dialog.showOpenDialog`) | In-app Server-Side Folder Browser Modal |
| **Browser** | Electron `WebContentsView` Chromium tabs | Proxy-Rewriter Web View with Header Stripping |
| **Proxy Workbench** | Burp-style raw request editor & Repeater | Burp-style raw request editor & Repeater |
| **Omni Agent HUD** | `Ctrl+Space` squeezable overlay drawer | `Ctrl+Space` squeezable overlay drawer |
| **Offline Operation** | 100% Local (Embedded Go Engine + DB) | 100% Local — the engine binds to loopback only; remote/LAN access is not supported in `0.2.0-beta` (use it on the machine it runs on) |

---

## Network Ports & Endpoints

| Port | Service | Protocol | Description |
| :---: | :--- | :---: | :--- |
| **`8790`** | **Core Engine API & Web SPA** | HTTP/1.1, SSE, WS | REST endpoints (`/api/v1/*`), Prometheus (`/metrics`), WebSocket PTY, and static Web UI. |
| **`8791`** | **Security Intercept Proxy** | HTTP / HTTPS (MitM) | Intercepts, modifies, and repeats outbound HTTP traffic; enforces scope gate. |
| **`8792`** | **Embedded PostgreSQL Cluster** | PostgreSQL Protocol | Private database managed by `pgkit` with `fsync=on` durability. |

---

## Quick Start

### 0. Download a Beta Build (no source build needed)

Grab `VirusAI Setup <version>.exe` (installer) or `VirusAI <version>.exe` (portable) from the
[GitHub Releases](https://github.com/abdelrhmansilem/VirusAI/releases) page, then verify the
download against `SHA256SUMS` published with the release.

> **Unsigned build (beta):** Windows SmartScreen will warn on first launch — choose
> *More info → Run anyway*. Code signing is planned for the stable release. `0.2.0-beta` is a
> **beta**: run it only against targets you are authorized to test, on a machine you own.

After install, launch VirusAI from the Start menu — the engine, its PostgreSQL cluster and the
UI are bundled; no other prerequisites are needed.

### 1. Launch Desktop Application (from source)

From a clone of this repository:

```bat
run-desktop.bat
```

> **First Run Note:** The initial launch initializes the embedded PostgreSQL 16 cluster (takes ~40s). Subsequent launches adopt the existing cluster and start in under 3 seconds. The desktop shell automatically injects the setup token—simply configure your master password (min 12 characters).

### 2. Run Engine Standalone (Headless / Web Mode)

```powershell
go build -tags embedui -o virusai.exe .\cmd\virusai
.\virusai.exe -addr 127.0.0.1:8790 -proxy 127.0.0.1:8791 -data "$env:APPDATA\VirusAI\data"
```

Open `http://127.0.0.1:8790` in any modern web browser. The setup token is logged to `%APPDATA%\VirusAI\engine.log`.

---

## Runtime Directory Layout

Runtime state lives isolated under `%APPDATA%\VirusAI\`:

| Path | Contents |
| :--- | :--- |
| `data/pg/` | Embedded PostgreSQL 16 database cluster (`fsync = on`) |
| `data/traffic/` | Recorded HTTP flows (`traffic.db`) and Proxy Root CA certificate (`ca.crt`) |
| `keys/` | Cryptographic keys (`jwt.key`, `secret.key`) encrypted at rest |
| `settings.json` | Port mappings, active workspace roots, and LLM provider profiles |
| `engine.log` | Core engine operational logs and initial setup token |

`-data <dir>` relocates `data/` only. `keys/` stays under the base directory (or wherever
`VIRUSAI_JWT_KEY_DIR` points), so the signing key never sits inside the browsable workspace
tree that the file manager can list and download.

---

## Core Subsystems Deep-Dive

### 1. Tri-Pane Security IDE
- **Review-First Markdown Viewer:** Markdown notes open in visual preview mode by default to eliminate syntax clutter; switches instantly to Raw Edit or Split View.
- **Clipboard Image Handler:** Pressing `Ctrl+V` while writing notes automatically writes a PNG image to `notes/img/{timestamp}.png` and inserts a relative markdown link.
- **Jailed File Tree:** Constrained to the active project workspace root, preventing path traversal outside the authorized target folder.

### 2. Interceptor & Proxy Workbench
- **Two-Way Raw HTTP Editor:** Editing the raw HTTP request line immediately updates Method/URL fields; changing the Method/URL dropdown immediately synchronizes the raw HTTP text.
- **Live Interception Queue:** Outbound HTTP requests pause in `Pending` state. Operators inspect headers/body and click **Forward** or **Drop**.
- **HTTP Repeater:** Send any historical request to dedicated Repeater tabs for manual parameter fuzzing and timing attacks.
- **Per-Task Traffic Attribution:** Injects `X-VirusAI-Task` connection metadata to prevent concurrent tasks from mixing traffic logs.

### 3. Multi-Shell Interactive Terminal
- **Native ConPTY:** Full support for Windows pseudo-consoles, cursor navigation, ANSI escape codes, and interactive terminal utilities (`htop`, `vim`, `nano`).
- **Concurrent Tabs:** Run Windows PowerShell 7 and WSL Ubuntu Linux side-by-side in independent tabs or vertical split panes.
- **Low-Latency Streaming:** WebSocket PTY streaming ensures keystroke-to-screen roundtrip latency < 20ms.

### 4. Instrumented Security Browser
- **Pre-Configured Routing:** Browser traffic is automatically funneled through `127.0.0.1:8791` with the local Root CA certificate pre-trusted.
- **Safe Protocol Barrier:** Blocks `file:///`, `javascript:`, and `vbscript:` protocols to prevent local host file disclosures and renderer breakouts.
- **Framing Restriction Bypass:** In Web mode, the proxy strips `X-Frame-Options` and restrictive CSP headers for target site inspection.

### 5. Autonomous Omni AI Copilot HUD
- **HUD Screen Squeeze (`Ctrl+Space`):** The 460px drawer dynamically squeezes the workspace horizontally (`calc(100% - 460px)`), preserving full view of open code and terminal buffers.
- **Multi-Surface Perception:** Observes terminal scrollback, open editor files, live browser DOM, recent proxy requests, and recorded findings simultaneously.
- **Multi-Provider LLM Pooling:** Configurable failover across Claude 3.7 / 3.5 Sonnet, GPT-4o, Gemini 2.5 Pro, DeepSeek R1/V3, and Local Ollama.
- **Human-in-the-Loop Approvals:** High-risk actions (exploit execution, database alteration, broad port scanning) pause and require operator approval.

### 6. Native Disposable Identities & OTP Engine
- **Pure Go Implementation:** Zero Python or external node scripts.
- **Automated OTP & Link Extraction:** Background polling extracts 4/6/8-digit verification codes and activation links using regular expressions.
- **Evidence Attachment:** Captured emails and links are bound directly to vulnerability findings as proof of registration/recovery testing.

### 7. Offensive Security Skills Library
Located in [`skills/`](skills/):
- **`api-recon`**: REST, GraphQL, and SOAP endpoint discovery.
- **`api-security`**: BOLA/IDOR, broken authentication, and mass assignment tests.
- **`bbot-recon`**: Multi-source asset gathering and DNS enumeration.
- **`codeaudit`**: Source code vulnerability auditing (SQLi, RCE, traversal).
- **`edr-bypass-re`**: EDR evasion, API unhooking, and syscall stubs.
- **`patch-diff`**: Differential analysis of pre/post security patches.
- **`php2shell`**: PHP web shell generation and deserialization chains.
- **`playwright-cli`**: Headless browser automation and DOM interactions.
- **`rea`**: Binary reverse engineering assistant (x86_64/ARM).
- **`scopesentry`**: Continuous scope boundary guardian.

### 8. Vulnerability Findings & Reporting Engine
- **Vulnerability Matrix:** Categorizes findings by severity (Critical, High, Medium, Low, Info) with CVSS v3.1 scoring.
- **Traffic Evidence Binding:** Attach raw HTTP transactions directly from the proxy database into findings.
- **One-Click Retesting:** Replay the exact HTTP proof-of-concept against the target to verify remediations.
- **Report Generation:** Export comprehensive reports in Markdown, JSON, and PDF formats.

---

## Security & Defensive Boundaries

VirusAI enforces defense-in-depth across the entire stack:
1. **Fail-Closed Target Scope Gate:** Any connection to an unapproved host is terminated with `403 Forbidden` before a socket is dialed.
2. **SSRF & Loopback Isolation:** Blocks egress dialers from accessing cloud instance metadata (`169.254.169.254`), loopback ranges, and private subnets unless explicitly whitelisted in lab settings.
3. **AES-256-GCM Cryptographic Storage:** LLM API keys and stored credentials are encrypted in PostgreSQL using `enc:v1:` AES-GCM encryption with randomized nonces.
4. **Hardened Electron Shell:** `contextIsolation: true`, `nodeIntegration: false`, strict IPC sender verification, and CSP without `unsafe-eval` in production.
5. **Session Hardening:** `__Host-` HttpOnly Strict cookies, instant password rotation revocation, and IP rate-limiting on authentication routes.

---

## Building from Source

### Prerequisites
- **Go 1.26+**
- **Node.js 20+** and **npm**

### Build Commands

```powershell
# 1. Build the Web Static Frontend
cd web
npm install
npm run build:static
cd ..

# 2. Build the Core Go Engine Executable (with embedded UI)
go build -tags embedui -o virusai.exe .\cmd\virusai

# 3. Build and Launch Desktop Application
cd desktop
npm install
npm run build
cd ..
.\run-desktop.bat
```

---

## Repository Layout

```
VirusAI/
├── agent/                  # Autonomous AI planner and worker execution loop
├── cmd/virusai/            # Engine entry point and command-line flags
├── config/                 # Engine configuration parsers
├── data/                   # Default local runtime data directory
├── db/                     # PostgreSQL database layer, migrations, and queries
├── desktop/                # Electron 45 desktop shell (TypeScript)
│   └── src/
│       ├── main/           # Electron main process (lifecycle, browser, portfinder)
│       └── preload/        # Secure context-isolated IPC bridge
├── docs/                   # System architecture and OpenAPI specifications
├── egress/                 # Outbound network dialers and SSRF guards
├── enrich/                 # Target asset enrichment and fingerprinting
├── evidence/               # Finding evidence store and traffic binding
├── guard/                  # Safety guardrails and command execution approvals
├── identities/             # Native Go disposable email & OTP extraction engine
├── intercept/              # Live HTTP intercept, pause, modify, and drop queue
├── keys/                   # Key store directory (git-ignored)
├── llmpool/                # Multi-provider LLM pool, failover, and key encryption
├── pgkit/                  # Embedded PostgreSQL 16 cluster supervisor
├── pty/                    # ConPTY / WinPTY pseudo-console manager
├── report/                 # Vulnerability report generation engine
├── server/                 # REST API, SSE, WebSocket PTY, and embedded static handler
├── skills/                 # 50 curated offensive security skills (library.json manifest)
├── specs/                  # Spec Kit phase specifications (Phases 001 - 024)
├── traffic/                # HTTP recording proxy engine and fail-closed scope gate
├── web/                    # Next.js 16 / React 19 / TailwindCSS 4 web frontend
├── CHANGELOG.md            # Release history and notable changes
├── CODE_OF_CONDUCT.md      # Community standards and expectations
├── CONTRIBUTING.md         # Local dev setup, checks, and PR guidelines
├── DOCS.md                 # Documentation index and architecture notes
├── LICENSE                 # Full GNU AGPL-3.0 licence text
├── NOTICE                  # Third-party attributions and trademark notice
├── PRD.md                  # Comprehensive Product Requirements Document (Master)
├── SECURITY.md             # Security policy & unpaid VDP disclosure rules
├── Testing.md              # Test suite and verification guide
└── README.md               # This document
```

---

## Contributing & Community

Contributions, bug reports, documentation improvements, and security reviews are all welcome:

- **Contributing guide:** [CONTRIBUTING.md](CONTRIBUTING.md)
- **Code of conduct:** [CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md)
- **Security policy & VDP (unpaid):** [SECURITY.md](SECURITY.md) — anyone may review and report vulnerabilities privately via GitHub Security Advisories.
- **Docs & changelog:** [DOCS.md](DOCS.md), [CHANGELOG.md](CHANGELOG.md), [Testing.md](Testing.md)

---

## Responsible Use

> [!CAUTION]
> **Authorized Testing Only:** VirusAI is an offensive security tool designed strictly for authorized penetration testing, red teaming, and vulnerability research on systems you own or have explicit written permission to assess.
>
> The built-in **Fail-Closed Scope Gate** prevents unintended scanning, but the operator bears ultimate responsibility for adhering to the defined rules of engagement.

---

## Licence & Provenance

VirusAI is an autonomous offensive security workspace licensed under the **GNU Affero General Public License v3.0 (GNU AGPL-3.0)**.

See [NOTICE](NOTICE) for third-party component licenses (including PostgreSQL) and trademark brand reservations. The VirusAI name, logo, and visual identity are reserved and not licensed for reuse by downstream forks.

`LICENSE` contains the full text of the GNU AGPL-3.0 licence.

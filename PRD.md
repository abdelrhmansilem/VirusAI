# 🛡️ VirusAI — Product Requirements Document (PRD)
## Comprehensive Product Requirements Document for WEB & DESKTOP Platforms

---

| **Document Metadata** | **Specification Details** |
| :--- | :--- |
| **Product Name** | **VirusAI — Sovereign Offensive Security Workspace** |
| **Document Version** | `1.0.0 (Production Master)` |
| **Document Status** | `Approved / Active System of Record` |
| **Release Target** | Desktop Shell (Electron 45 / Windows / Linux / macOS), Web Platform (Next.js 16 / React 19), Core Go Engine (:8790/:8791/:8792), Web Landing Page |
| **Last Updated** | November 18, 2026 |
| **Security Classification** | Red Team Confidential / Offensive Security Operational Standard |

---

## 1. Executive Summary & Product Vision

### 1.1 Executive Summary
**VirusAI** is an autonomous, private, offensive-security workspace and penetration testing IDE engineered for Red Teams, Security Researchers, and Bug Bounty Hunters. It consolidates the fragmented modern security toolchain into a single, cohesive, sovereign platform.

Historically, security operators are forced to multitask across disconnected applications:
- A code editor (VS Code, Sublime) for reviewing exploits and taking markdown notes.
- An intercepting proxy (Burp Suite, OWASP ZAP) for analyzing and modifying HTTP/S traffic.
- Multiple terminal emulators for running tools (Nmap, Metasploit, Nuclei, Gobuster).
- A browser with custom developer tools for manual web application testing.
- Cloud-based LLM web interfaces (ChatGPT, Claude) for strategy and script generation—often risking confidentiality and target data leakage.

**VirusAI eliminates this friction entirely.** It delivers a **Tri-Pane Unified Workspace** backed by an autonomous Go engine, a private self-managed PostgreSQL cluster, a recording proxy with a fail-closed scope gate, and an Omni AI Agent with multi-surface workspace perception (`Ctrl+Space`).

VirusAI is distributed across two primary deployment targets:
1. **Desktop Application (Native Shell):** Built on Electron 45, providing direct access to native ConPTY multi-shell terminals (PowerShell and WSL), WebContentsView isolated Chromium browser tabs, and jailed filesystem access.
2. **Web Application (Sovereign Web Platform):** Built on Next.js 16 and React 19, accessible via modern web browsers with 100% functional parity, server-side folder navigation, WebSocket PTY streaming, and dynamic proxy-rewriter web viewing.

Both platforms are supported by the **VirusAI Sovereign Web Landing Page**, a high-performance, zero-dependency static presentation showcase with automated OS detection for 1-click terminal installation.

---

### 1.2 Core Product Principles ("The Sovereign Tenets")
1. **Zero Prerequisites (One App, Zero Friction):** No manual Docker configuration, no external database installation, and no complex service dependencies. The engine supervises its own embedded PostgreSQL 16 cluster (`pgkit`), binds its own ports, and handles its own lifecycle.
2. **Fail-Closed Scope Gate (Absolute Containment):** Out-of-scope traffic is dropped at the proxy level with `403 Forbidden` before a DNS dial or socket connection is ever attempted. Operators and autonomous agents cannot accidentally attack unapproved assets.
3. **Multi-Surface Perception (Context Without Friction):** The autonomous AI agent continuously monitors the active terminal buffer, open editor files, proxy history, live browser DOM, findings, and task trees without requiring manual copy-pasting of context.
4. **Sovereignty & Privacy:** Full local data persistence in `%APPDATA%\VirusAI\`. LLM provider API keys are encrypted at rest using AES-256-GCM. Zero unwanted telemetry, zero external tracking, and zero leakage of target data.
5. **Ergonomic Design for Focus:** Jet Black (`#0B0B0C`), Obsidian (`#111215`), and Cherry Red (`#C8102E`) visual identity, high-contrast light and dark themes, detachable panels, and dynamic horizontal screen-squeezing HUD that never obstructs code or terminals.

---

## 2. Problem Statement & User Personas

### 2.1 The Problem Space
| Pain Point | Traditional Pentest Workflow | VirusAI Solution |
| :--- | :--- | :--- |
| **Tool Sprawl & Context Switching** | Constant switching between Burp Suite, VS Code, multiple terminals, browsers, and AI tabs. | **Unified Tri-Pane IDE:** Editor, multi-shell terminal, proxy workbench, and browser live in a single window. |
| **Accidental Scope Slip** | Manual proxy misconfigurations or rogue automated scripts hitting third-party domains, causing legal liabilities. | **Fail-Closed Scope Gate:** Hard kernel/proxy level gate drops any unauthorized egress with an immediate 403. |
| **Data Leakage to Cloud LLMs** | Operators copy-pasting proprietary source code, credentials, and sensitive vulnerability findings into web LLMs. | **Local Engine & Encrypted Pool:** Encrypted API keys, local Ollama support, privacy-first context bundles. |
| **Complex Environment Setup** | Installing PostgreSQL, setting up Python environments, configuring CA certificates, and Docker containers. | **Self-Contained Executable:** Embedded PostgreSQL (`pgkit`), native Go proxy, and automatic CA certificate generation. |
| **Reproducibility & Evidence Lost** | Disjointed screenshots, messy terminal scrollback, and unorganized notes make report writing painful. | **Integrated Evidence Ledger:** Screenshots paste directly into markdown (`notes/img/`), binding HTTP transactions to findings. |

### 2.2 Target Personas
```
┌────────────────────────────────────────────────────────────────────────┐
│                        VirusAI Target Personas                         │
├────────────────────┬────────────────────┬──────────────────────────────┤
│ 🔴 Red Teamers     │ 🎯 Bug Hunters     │ 🛡️ AppSec Engineers          │
│ - Multi-stage ops  │ - Fast recon       │ - Code auditing              │
│ - EDR evasion      │ - Scope discipline │ - Vulnerability reproduction │
│ - C2 & pivoting    │ - High volume HTTP │ - Automated remediation docs │
└────────────────────┴────────────────────┴──────────────────────────────┘
```

1. **Senior Red Team Operator:** Needs stealth, strict scope enforcement, offline execution capabilities, EDR evasion tooling, and custom command execution across PowerShell and WSL side-by-side.
2. **Bug Bounty Hunter:** Needs rapid recon, instant raw HTTP editing (Burp Suite parity), disposable email identities with OTP automation, and instant finding evidence linkage.
3. **Application Security & DevSecOps Engineer:** Needs deep code review workflows, patch diffing, structured vulnerability registries with CVSS calculation, and automated reporting.

---

## 3. High-Level System Architecture

VirusAI employs a decoupled, multi-tiered architecture that operates identically across native Desktop and Web environments.

```
┌───────────────────────────────────────────────────────────────────────────────────────┐
│                                   PRESENTATION LAYER                                  │
│                                                                                       │
│  ┌─────────────────────────────────────────┐  ┌────────────────────────────────────┐  │
│  │       Desktop Shell (Electron 45)       │  │       Web Platform (Browser)       │  │
│  │  - Context-Isolated Native Preload      │  │  - Next.js 16 Static Bundle / SPA  │  │
│  │  - ConPTY Native Process Bridge         │  │  - Server-Side Folder Modal        │  │
│  │  - WebContentsView Chromium Tabs        │  │  - WebSocket-streamed Xterm.js     │  │
│  │  - Dynamic Free Port Finder             │  │  - Proxied Web Canvas / Rewriter   │  │
│  │  - Auto-Updater (electron-updater)      │  │  - Responsive Resizable Panels     │  │
│  └─────────────────────────────────────────┘  └────────────────────────────────────┘  │
│                                           │    │                                      │
├───────────────────────────────────────────┼────┼──────────────────────────────────────┤
│                                           ▼    ▼                                      │
│                                    HTTP REST / SSE / WS (:8790)                       │
├───────────────────────────────────────────────────────────────────────────────────────┤
│                                 CORE ENGINE (virusai.exe)                             │
│                                                                                       │
│  ┌───────────────────┐  ┌────────────────────┐  ┌──────────────────────────────────┐  │
│  │  Omni Agent HUD   │  │ Disposable Mailbox │  │   PTY Terminal Supervisor        │  │
│  │  - Autonomous Loop│  │  - Native Go Impl  │  │   - ConPTY / WinPTY              │  │
│  │  - Context Sensor │  │  - OTP Regex Extr. │  │   - Concurrent PowerShell & WSL  │  │
│  │  - Safety Guard   │  │  - Evidence Link   │  │   - WebSocket Streaming          │  │
│  └───────────────────┘  └────────────────────┘  └──────────────────────────────────┘  │
│  ┌───────────────────┐  ┌────────────────────┐  ┌──────────────────────────────────┐  │
│  │ Task Orchestrator │  │ Memory & Projects  │  │   Offensive Skills Library       │  │
│  │  - Execution Tree │  │  - Hermes Memory   │  │   - api-recon, bbot, edr-bypass  │  │
│  │  - State Machine  │  │  - Finding Retests │  │   - codeaudit, scopesentry, rea  │  │
│  └───────────────────┘  └────────────────────┘  └──────────────────────────────────┘  │
│                                           │    │                                      │
├───────────────────────────────────────────┼────┼──────────────────────────────────────┤
│                                           ▼    ▼                                      │
│               SQL Connection Pool (:8792)       Upstream Proxy Routing (:8791)        │
│                                           │    │                                      │
│  ┌────────────────────────────────────────▼─┐  ┌───────────────────────────────────▼┐  │
│  │       Embedded PostgreSQL Cluster        │  │      Security Intercept Proxy      │  │
│  │  - Managed via pgkit (Port 8792)         │  │  - Built-in Go HTTP/HTTPS MitM     │  │
│  │  - Durability: fsync=on, full_page_writes│  │  - Burp Raw 2-Way Request Editor   │  │
│  │  - Isolated to 127.0.0.1                 │  │  - Fail-Closed Scope Gate          │  │
│  │  - Storage in %APPDATA%\VirusAI\data\pg  │  │  - Per-Task Traffic Marker         │  │
│  └──────────────────────────────────────────┘  └────────────────────────────────────┘  │
└───────────────────────────────────────────────────────────────────────────────────────┘
```

### 3.1 Network Topology & Port Allocation
VirusAI isolates all internal communication to `127.0.0.1` (loopback) to prevent unauthorized network exposure:

| Port | Service | Protocol | Description |
| :---: | :--- | :---: | :--- |
| **`8790`** | **Core Engine API & Web SPA** | HTTP/1.1, SSE, WebSocket | Serves REST endpoints (`/api/v1/*`), Server-Sent Events, PTY WebSocket streams, and the embedded Next.js static single-page app. |
| **`8791`** | **Security Intercept Proxy** | HTTP, HTTPS (MitM) | Intercepts, records, edits, and repeats outbound web traffic. Evaluates requests against the fail-closed scope gate. |
| **`8792`** | **Embedded PostgreSQL** | PostgreSQL Wire Protocol | Private PostgreSQL 16 cluster managed by `pgkit`. Stores projects, assets, tasks, findings, users, memory, and audit logs. |

> [!NOTE]
> **Dynamic Port Collision Handling:** In environments where ports `8790`, `8791`, or `8792` are occupied, the desktop portfinder probing module discovers sequential available ports and configures the engine runtime automatically.

---

## 4. Platform Parity Matrix (Web vs. Desktop)

VirusAI is engineered so that operators achieve identical security outcomes whether running inside the native Electron shell or over a standard web browser:

| Capability | Desktop Application (Electron) | Web Application (Browser SPA) | Technical Parity Solution |
| :--- | :--- | :--- | :--- |
| **Runtime Packaging** | Electron 45 Native Executable (`virusai.exe` + Electron Shell) | Pure Browser SPA (`localhost:8790` or remote hosting) | Both served from the same embedded Next.js static bundle compiled into Go. |
| **Shell / Terminal** | ConPTY / WinPTY via Electron IPC & WebSocket | `@xterm/xterm` connected directly to Go engine WebSocket `/api/pty` | Identical terminal rendering, ANSI color support, resize reflow, and PowerShell/WSL concurrency. |
| **File Management** | Native Electron FS Bridge (`fsbridge.ts`) scoped to project directory | REST Workspace APIs (`/api/workspace/*`) with modal dialogs | Identical file browsing, editing, saving, renaming, and image preview. |
| **Folder Selection** | Native OS Dialog (`dialog.showOpenDialog`) | In-app Server-Side Folder Browser Modal (`/api/workspace/dirs`) | Web operators can browse and select directories on the server without native OS dialogs. |
| **Security Browser** | Electron `WebContentsView` Chromium tabs routed through `:8791` | Server-Side Proxy Rewriter / Streamed Web View Canvas | Web browser bypasses `X-Frame-Options` and `CSP` via proxy stripping, rendering targets in-app. |
| **Proxy Workbench** | Burp-style raw request editor, 2-way sync, intercept queue | Burp-style raw request editor, 2-way sync, intercept queue | 100% shared React CodeMirror components and REST/SSE endpoints. |
| **Omni Agent HUD** | `Ctrl+Space` squeezable overlay with global OS hotkey | `Ctrl+Space` in-browser hotkey and bottom-right floating trigger | Squeezes workspace width to `calc(100% - 460px)`, avoiding overlapping content. |
| **Authentication** | Auto-injected setup token / JWT Cookie | Setup wizard with token / `__Host-` HttpOnly Strict Cookie | Identical session security, rate-limiting, and instant password rotation revocation. |
| **Offline Execution** | 100% Offline (Local engine + local PostgreSQL) | 100% Offline if hosted locally; accessible over LAN/VPN if remote | Zero cloud dependencies required for core functionality. |

---

## 5. Detailed Functional Specifications

---

### 5.1 Authentication, Access Control & User Management
```mermaid
sequenceDiagram
    autonumber
    actor User as Operator / Admin
    participant UI as VirusAI Frontend
    participant Server as Go Engine (:8790)
    participant DB as PostgreSQL (:8792)

    Note over User,DB: First-Run Initialization Flow
    Server->>DB: Check if users table has admin
    DB-->>Server: No admin found
    Server->>Server: Generate Cryptographic Setup Token (32-byte entropy)
    Server->>UI: Redirect to /setup (Desktop passes ?token=... automatically)
    User->>UI: Enter Master Password (min 12 chars)
    UI->>Server: POST /api/v1/auth/init (with token + password)
    Server->>Server: Verify token, Hash password (Argon2id / bcrypt)
    Server->>DB: INSERT INTO users (username, password_hash, role='admin')
    Server->>UI: Set-Cookie: __Host-virusai_token (HttpOnly, SameSite=Strict)
    UI->>User: Navigate to /ide Workspace
```

#### Functional Requirements:
- **FR-AUTH-01 (First-Run Setup):** The engine generates a 32-byte cryptographic setup token printed to `%APPDATA%\VirusAI\engine.log`. The desktop app passes this token seamlessly via URL/bridge to `/setup`. The web app allows manual entry.
- **FR-AUTH-02 (Password Strength):** Passwords must be at least 12 characters. Initialization creates the default `admin` account in the `users` table.
- **FR-AUTH-03 (Secure Cookie Handling):** Authentication tokens use `HttpOnly`, `SameSite=Strict`, and the `__Host-virusai_token` prefix in secure production contexts, with a fallback to `virusai_token` in local HTTP development.
- **FR-AUTH-04 (Brute Force Protection):** Strict rate limiting:
  - `POST /api/v1/auth/login`: Maximum 10 requests per minute per IP.
  - `POST /api/v1/auth/init`: Maximum 5 requests per minute per IP.
  - `POST /api/v1/auth/change-password`: Maximum 10 requests per minute per IP.
  - Returns `429 Too Many Requests` with a valid `Retry-After` header upon violation.
- **FR-AUTH-05 (Instant Session Revocation):** Changing a password immediately rotates the internal auth secret/epoch, invalidating all issued JWT tokens across all desktop and web sessions.
- **FR-AUTH-06 (Role-Based Access Control):** The `users` schema supports `admin`, `operator`, and `viewer` roles, establishing multi-user readiness.

---

### 5.2 Tri-Pane Unified Security IDE (`/ide`)
The IDE serves as the central mission control for operators, integrating code editing, note taking, terminal execution, and browser inspection into a single responsive view.

```
┌───────────────────────────────────────────────────────────────────────────────────┐
│                                VIRUSAI IDE WORKSPACE                              │
├─────────┬───────────────────────────────────────┬───────────────────────┬─────────┤
│ Left    │ Center: Top                           │ Center: Bottom        │ Right   │
│ Nav     │ File Editor / Markdown Viewer         │ Multi-Shell Terminal  │ File    │
│ Bar     ├───────────────────────────────────────┼───────────────────────┤ Tree    │
│         │ - Monaco Code Editor                  │ - PowerShell Tab      │ & Proj  │
│ [IDE]   │ - Review-First Markdown Preview       │ - WSL / Linux Tab     │ Notes   │
│ [Term]  │ - Image Paste Handler (notes/img/)    │ - ConPTY Streaming    │         │
│ [Proxy] ├───────────────────────────────────────┴───────────────────────┤ [New F] │
│ [Browse]│ Squeezable Omni Agent HUD (Ctrl+Space)                        │ [New D] │
│ [Find]  │ - Continuous perception: Terminal + Files + Proxy + DOM       │         │
└─────────┴───────────────────────────────────────────────────────────────┴─────────┘
```

#### Functional Requirements:
- **FR-IDE-01 (Layout & Splitting):** Tri-pane layout powered by `react-resizable-panels` with draggable dividers, collapsible sections, and responsive resizing.
- **FR-IDE-02 (Monaco Editor):** Full syntax highlighting for Python, Go, Bash, PowerShell, JavaScript, JSON, SQL, YAML, and Markdown. Supports autosave and line-number jumping.
- **FR-IDE-03 (Review-First Markdown Viewer):** Markdown files (`.md`) default to rendered **Review Mode** upon opening to eliminate visual markup noise. Operators can switch between Review, Raw Edit, and Split View with a single click.
- **FR-IDE-04 (Clipboard Image Paste):** Pressing `Ctrl+V` while editing markdown automatically saves pasted image data as a PNG file in `notes/img/{timestamp}.png` and inserts a relative markdown link (`![Image](notes/img/{timestamp}.png)`).
- **FR-IDE-05 (Jailed Workspace Explorer):** Right-hand directory tree constrained to the active project's workspace. Users can create new files, create directories, rename, and delete items. All paths are validated against directory traversal attacks (`../`).
- **FR-IDE-06 (Web Server-Side Folder Picker):** For web operators, an in-app modal (`/api/workspace/dirs`) enables server-side folder navigation and selection without relying on native Electron dialogs.

---

### 5.3 Interceptor & Proxy Workbench (`/function/proxy`)
VirusAI features an integrated security proxy on port `8791` providing full parity with dedicated tools like Burp Suite.

```
┌───────────────────────────────────────────────────────────────────────────────────┐
│                          PROXY WORKBENCH & INTERCEPTOR                            │
├──────────────────────────────────────────────────────────┬────────────────────────┤
│ [Intercept: ON] [Forward] [Drop] [Scope: fail-closed]    │ Target Scope Manager   │
├──────────────────────────────────────────────────────────┴────────────────────────┤
│ Raw HTTP Request Editor (2-Way Synchronized)                                      │
│ ┌───────────────────────────────────────────────────────────────────────────────┐ │
│ │ POST /api/v1/auth/login HTTP/1.1                                              │ │
│ │ Host: target.corp.local                                                       │ │
│ │ Content-Type: application/json                                                │ │
│ │ X-VirusAI-Task: 42                                                            │ │
│ │                                                                               │ │
│ │ {"username": "admin", "password": "password123"}                              │ │
│ └───────────────────────────────────────────────────────────────────────────────┘ │
├───────────────────────────────────────────────────────────────────────────────────┤
│ History & Traffic Filter                                                          │
│ [Filter: 200, 302, 403, 500] [Search regex: .*token.*] [Method: POST, PUT]       │
└───────────────────────────────────────────────────────────────────────────────────┘
```

#### Functional Requirements:
- **FR-PRX-01 (Burp-Style Two-Way Raw Editor):** Full bidirectional synchronization:
  - Editing the HTTP Method or URL dropdown instantly modifies the raw HTTP request line.
  - Modifying the raw HTTP request text in CodeMirror immediately parses and synchronizes the Method, URL, Host, Headers, and Body inputs.
- **FR-PRX-02 (Live Interception Queue):** Outbound requests pause in the engine's `intercept_pending` table. Real-time notifications stream to the UI via SSE. Operators can modify headers/body and click **Forward**, or click **Drop** to terminate the connection.
- **FR-PRX-03 (HTTP Repeater):** Send any historical or intercepted request to Repeater tabs for manual iterative testing, payload fuzzing, and timing analysis.
- **FR-PRX-04 (Fail-Closed Scope Gate):** Outbound connections are matched against active project scope rules (`company_scope` and `task_scope`). Any request targeting an unapproved host is dropped immediately with `403 Forbidden` and logged as a scope violation.
- **FR-PRX-05 (Per-Task Traffic Attribution):** All requests passing through the proxy carry connection metadata (`X-VirusAI-Task`). Client-supplied spoofed headers are stripped at the engine boundary.
- **FR-PRX-06 (Dynamic TLS MitM & CA Management):** Automatically generates a root CA certificate (`ca.crt`) in `%APPDATA%\VirusAI\data\traffic\`. Dynamically mints TLS certificates for intercepted target domains.

---

### 5.4 Multi-Shell Terminal Workspace (`/function/terminal`)
```
┌───────────────────────────────────────────────────────────────────────────────────┐
│                         MULTI-SHELL TERMINAL WORKSPACE                            │
├───────────────────────────────────────────────────────────────────────────────────┤
│ [Tab 1: PowerShell 7 (Win)] [Tab 2: WSL (Ubuntu 24.04)] [+] [Split Vertical]      │
├───────────────────────────────────────────────────────────────────────────────────┤
│ PS D:\Security\VirusHunt> nmap -sC -sV -p 80,443 target.corp.local                │
│ Starting Nmap 7.94 ( https://nmap.org ) at 2026-11-18 21:30 EET                   │
│ Nmap scan report for target.corp.local (192.168.1.105)                            │
│ Host is up (0.0021s latency).                                                     │
│ PORT    STATE SERVICE  VERSION                                                    │
│ 80/tcp  open  http     nginx 1.24.0                                               │
│ 443/tcp open  ssl/http nginx 1.24.0                                               │
│                                                                                   │
│ PS D:\Security\VirusHunt> _                                                       │
└───────────────────────────────────────────────────────────────────────────────────┘
```

#### Functional Requirements:
- **FR-TRM-01 (Concurrent Native Shells):** Run Windows PowerShell and WSL (Linux) instances concurrently side-by-side in independent tabs or split panes.
- **FR-TRM-02 (Interactive ConPTY Backend):** Full ANSI color rendering, cursor addressing, interactive programs (`htop`, `vim`, `nano`), and dynamic window resize reflow.
- **FR-TRM-03 (WebSocket Streaming):** Shell sessions communicate with the engine over `/api/pty` WebSockets, enabling low-latency (< 20ms) streaming in both Desktop and Web modes.
- **FR-TRM-04 (Profile Selector):** Support for PowerShell, Command Prompt, WSL Bash, and custom shell executable profiles.
- **FR-TRM-05 (Omni Agent Terminal Buffer Access):** The AI Agent can read the current scrollback buffer to analyze command outputs, diagnose tool errors, and extract discovered credentials or hosts.

---

### 5.5 Instrumented Security Browser (`/function/browser`)
#### Functional Requirements:
- **FR-BRW-01 (Pre-Configured Proxy Route):** All browser navigations automatically route through `127.0.0.1:8791` with the local VirusAI Root CA trusted, capturing all web traffic directly into the Proxy Workbench.
- **FR-BRW-02 (Desktop WebContentsView Isolation):** In Desktop mode, Chromium tabs run within Electron's `WebContentsView` architecture with strict context isolation (`contextIsolation: true`) and zero Node integration.
- **FR-BRW-03 (Web Mode Framing Bypass):** In Web mode, an intelligent proxy rewriter strips `X-Frame-Options` and restrictive `Content-Security-Policy` headers, allowing operators to preview target sites directly within the web workspace.
- **FR-BRW-04 (Safe Protocol Filtering):** The browser strictly permits `http:`, `https:`, and `about:blank`. Navigation attempts to `file:///`, `javascript:`, or `vbscript:` are blocked to eliminate host file leaks and sandbox breakouts.
- **FR-BRW-05 (Multi-Tab Navigation):** Support for multiple tabs with independent browsing histories, cookie jars, and DOM inspection capabilities.

---

### 5.6 Autonomous Omni AI Agent HUD (`Ctrl+Space`)
The Omni AI Agent acts as an autonomous offensive security copilot and executor.

```
┌───────────────────────────────────────────────────────────────────────────────────┐
│                             OMNI AGENT HUD OVERLAY                                │
├───────────────────────────────────────────────────────────────────────────────────┤
│ Context Sensor (Auto-Attached):                                                   │
│ [Terminal: 142 lines] [Editor: exploit.py] [Proxy: 4 flows] [Findings: 2 open]    │
├───────────────────────────────────────────────────────────────────────────────────┤
│ Reasoning Stream:                                                                 │
│ > Target returned 403 on /admin. Testing for X-Original-URL path bypass...        │
│ > Executing: customtool_curl -H "X-Original-URL: /admin" https://target.corp/     │
│ > Success: Admin dashboard reached. Bypassed authorization barrier.               │
│                                                                                   │
│ [Ask Operator Modal: Allow exploitation of discovered SQL injection?]            │
│ [Approve] [Deny] [Modify Parameter]                                               │
├───────────────────────────────────────────────────────────────────────────────────┤
│ Model: claude-3-7-sonnet | Temperature: 0.2 | Token Budget: 42,100 / 100,000      │
└───────────────────────────────────────────────────────────────────────────────────┘
```

#### Functional Requirements:
- **FR-AI-01 (HUD Trigger & Screen Squeeze):** Pressing `Ctrl+Space` (or clicking the bottom-right circular badge) smoothly toggles the 460px Omni Agent drawer. The underlying workspace is squeezed to `calc(100% - 460px)` rather than covered, preserving visibility of code and logs.
- **FR-AI-02 (Multi-Surface Context Perception):** The agent automatically inspects:
  - Active terminal scrollback buffer.
  - Active editor file and cursor selection.
  - Live browser DOM and active URL.
  - Recent HTTP/S proxy traffic flows.
  - Registered findings and active task states.
- **FR-AI-03 (Multi-Provider LLM Pooling):** Configurable failover pool supporting Anthropic (Claude 3.7 / 3.5 Sonnet), OpenAI (GPT-4o), Google (Gemini 2.5 Pro / Flash), DeepSeek (R1 / V3), and Local Ollama. API keys are encrypted at rest with AES-256-GCM (`enc:v1:`).
- **FR-AI-04 (Human-in-the-Loop Safety Approvals):** High-risk actions (e.g., executing exploit payloads, dropping database tables, scanning broad network segments) trigger an interactive **Ask Operator** modal requiring explicit user confirmation before proceeding.
- **FR-AI-05 (Autonomous Execution Loop):** Planner/Worker engine loop with strict token budgeting, timeout controls, turn limits, and automatic step checkpointing in PostgreSQL.
- **FR-AI-06 (Hermes Memory & Cross-Engagement Recall):** Findings, target behaviors, and confirmed bypasses are recorded into the `rsi_lessons` table, allowing the agent to recall tactics across future engagements on the same target.

---

### 5.7 Disposable Identities & Verification Engine
#### Functional Requirements:
- **FR-DSP-01 (Native Go Implementation):** Standalone disposable email generator implemented directly in Go with zero Python or Node dependencies.
- **FR-DSP-02 (Mailbox Provisioning):** Generates temporary disposable email addresses with a single click or API call (`POST /api/v1/disposable/provision`).
- **FR-DSP-03 (Automated Verification Extraction):** Continuously polls the disposable mailbox in the background. Uses regex matching to automatically parse:
  - 4-digit, 6-digit, and 8-digit numeric One-Time Passwords (OTPs).
  - Alphanumeric activation tokens.
  - Magic login links and email confirmation URLs.
- **FR-DSP-04 (Evidence Attachment):** Extracted emails and verification links are linked directly to active tasks and findings as reproducible proof of account registration and authentication flows.

---

### 5.8 Pre-Bundled Offensive Skills Library
VirusAI includes 10 pre-bundled offensive security skills located in `VirusAI/skills/`:

| Skill | Purpose | Execution Capabilities |
| :--- | :--- | :--- |
| **`api-recon`** | API Surface Mapping | Discovers REST, GraphQL, and SOAP endpoints; parses OpenAPI/Swagger specifications. |
| **`api-security`** | API Vulnerability Testing | Evaluates BOLA/IDOR, broken authentication, mass assignment, and rate-limiting gaps. |
| **`bbot-recon`** | Recursive Subdomain & Asset Discovery | Executes multi-source asset gathering, DNS bruteforcing, and port scanning. |
| **`codeaudit`** | Static Code Analysis (SAST) | Audits source code for SQL injection, command execution, path traversal, and unsafe deserialization. |
| **`edr-bypass-re`** | EDR Evasion & Reverse Engineering | Analyzes binary hooks, unhooking techniques, syscall stubs, and memory evasion strategies. |
| **`patch-diff`** | Security Patch Differential Analysis | Compares pre-patch and post-patch binaries or code to discover undisclosed 1-day vulnerabilities. |
| **`php2shell`** | PHP Web Shell & Deserialization Exploits | Generates memory-only PHP stubs, phar deserialization chains, and file upload bypasses. |
| **`playwright-cli`** | Headless Browser Automation | Automates complex multi-step browser flows, DOM scraping, and screenshot capture. |
| **`rea`** | Reverse Engineering Assistant | Disassembles and analyzes x86_64/ARM binaries, extracting hardcoded strings and crypto keys. |
| **`scopesentry`** | Continuous Scope Guardian | Enforces boundary verification on all targets and active subnet ranges. |

---

### 5.9 Vulnerability Findings & Reporting Engine (`/function/findings`)
#### Functional Requirements:
- **FR-FND-01 (Findings Registry):** Centralized repository storing discovered security vulnerabilities with fields: `title`, `severity` (Critical, High, Medium, Low, Informational), `cvss_score`, `cwe_id`, `description`, `reproduction_steps`, `impact`, and `remediation`.
- **FR-FND-02 (Traffic Evidence Binding):** Bind raw HTTP request/response transactions directly from the proxy database into findings via `finding_traffic_bindings`, ensuring indisputable proof of vulnerability.
- **FR-FND-03 (Automated Retesting):** One-click retesting triggers the agent to replay the exact HTTP proof-of-concept against the target and record verification results in `finding_retests`.
- **FR-FND-04 (Professional Report Generation):** Export engagement reports in Markdown, JSON, and PDF formats with executive summaries, CVSS severity breakdowns, and detailed technical exhibits.

---

### 5.10 Attack Surface & Asset Management (`/function/assets`)
#### Functional Requirements:
- **FR-AST-01 (Asset Taxonomy):** Tracks assets across six distinct types: `root_domain`, `subdomain`, `ip`, `c_segment` (CIDR), `app`, and `service`/`endpoint`.
- **FR-AST-02 (Automated Fingerprinting):** Identifies open ports, service names, HTTP response status codes, page titles, Favicon MurmurHash3, and technology stacks (e.g., Nginx, Express, React, Spring).
- **FR-AST-03 (Scope Association):** Associates assets with defined companies and projects, continuously feeding the fail-closed scope gate to ensure strict operational boundaries.

---

## 6. Database Schema & Data Durability

### 6.1 Database Architecture
VirusAI utilizes a dual-database design:
1. **Embedded PostgreSQL 16 (Port 8792):** Managed via `pgkit`. Stores relational business logic, users, projects, tasks, findings, assets, memory, and audit logs.
2. **SQLite Traffic Database (`data/traffic/traffic.db`):** High-throughput, write-ahead-logged (WAL) local database dedicated exclusively to storing raw HTTP request/response payloads without degrading core PostgreSQL transactional performance.

### 6.2 PostgreSQL Durability Standards
> [!IMPORTANT]
> **Data Loss Prevention:** To prevent database corruption during sudden process termination or power failure, `pgkit` strictly enforces:
> - `fsync = on`
> - `synchronous_commit = on`
> - `full_page_writes = on`

### 6.3 Core Relational Schema Map
```
┌────────────────────────────────────────────────────────────────────────┐
│                      VirusAI Core Database Tables                      │
├────────────────────┬────────────────────┬──────────────────────────────┤
│ 🏢 Organization    │ 🎯 Operations      │ 🛡️ Security & Audit          │
│ - companies        │ - tasks            │ - intercept_rules            │
│ - assets           │ - task_scope       │ - intercept_pending          │
│ - company_scope    │ - task_templates   │ - target_pins                │
│ - users            │ - explorations     │ - guard_audit_log (90d)      │
│ - settings         │ - conversations    │ - server_logs                │
├────────────────────┼────────────────────┼──────────────────────────────┤
│ 🧠 Intelligence    │ 🔍 Vulnerabilities │ 📡 Infrastructure            │
│ - llm_profiles     │ - findings         │ - mcp_servers                │
│ - rsi_lessons      │ - finding_retests  │ - notification_channels      │
│ - skill_usage      │ - traffic_evidence │ - scheduler_state            │
│ - tool_usage       │ - finding_bindings │ - coverage_ledger            │
└────────────────────┴────────────────────┴──────────────────────────────┘
```

---

## 7. Security, Hardening & Threat Modeling

VirusAI enforces defense-in-depth across the entire application stack:

### 7.1 Security Controls Matrix
| Layer | Threat | Mitigation Control |
| :--- | :--- | :--- |
| **Proxy / Egress** | Unintended Target Scanning / Scope Creep | **Fail-Closed Scope Gate:** Drops unapproved host requests with 403 before DNS resolution. |
| **Proxy / Egress** | SSRF & Cloud Metadata Extraction | **Dial Guards:** Explicit block on `169.254.169.254`, `127.0.0.0/8`, and private RFC 1918 subnets unless explicitly whitelisted in lab settings. |
| **Auth / Session** | Session Hijacking & XSS Token Theft | **Strict Cookies:** `HttpOnly`, `SameSite=Strict`, `__Host-` prefix; tokens are unreadable by client JavaScript. |
| **Auth / API** | Brute Force Password Cracking | **IP Rate Limiting:** Enforced on `/login`, `/init`, and `/change-password` endpoints with 429 Retry-After. |
| **Desktop Shell** | Renderer Sandbox Escape / Remote Code Exec | **Electron Isolation:** `contextIsolation: true`, `nodeIntegration: false`, strict IPC sender verification, and blocked dangerous protocols (`file:`, `javascript:`). |
| **Web Frontend** | Cross-Site Scripting (XSS) | **Strict CSP:** Elimination of `unsafe-eval` in production static exports; sanitized markdown rendering. |
| **Data at Rest** | Compromise of LLM Provider API Keys | **AES-256-GCM Encryption:** Keys encrypted in database using a 256-bit machine-derived master secret. |
| **Agent / Shell** | Host OS Directory Traversal | **Jailed Workspace Guard:** All filesystem read/write operations must resolve within the project directory root. |

---

## 8. Non-Functional Requirements (NFRs)

### 8.1 Performance & Latency Benchmarks
- **Cold Engine Startup:** Under 45 seconds on first run (including PostgreSQL `initdb` cluster creation).
- **Warm Engine Startup:** Under 3 seconds on subsequent launches.
- **PTY Terminal Latency:** Keystroke-to-screen response latency under 20 milliseconds over WebSocket.
- **Proxy Throughput:** Handles at least 1,200 concurrent HTTP requests per second without memory leaks.
- **Memory Footprint:** Base desktop application + Go engine + PostgreSQL idling at under 350 MB total RAM.
- **UI Animation Responsiveness:** 60 FPS transitions during Omni Agent HUD drawer squeeze (`Ctrl+Space`).

### 8.2 Reliability & Availability
- **Graceful Shutdown:** Engine captures `SIGINT`/`SIGTERM` and executes `pg_ctl stop -m fast`, guaranteeing zero database corruption.
- **Crash Recovery:** Automatic re-adoption of running PostgreSQL clusters on process restart without requiring manual lockfile deletion.
- **Log Retention:** Automated pruning of operational server logs and guard audit records older than 90 days.

### 8.3 Portability & Packaging
- **Windows:** Standalone portable binary (`virusai.exe`) and Electron NSIS installer.
- **Linux / WSL:** Self-contained executable with systemd service descriptor and shell installer (`install.sh`).
- **Web SPA:** Fully static HTML/CSS/JS export capable of running directly from Go embed, Nginx, or static CDN providers.

---

## 9. Phased Implementation Roadmap & Status

```mermaid
gantt
    title VirusAI Development & Spec Kit Roadmap
    dateFormat  YYYY-MM-DD
    section Completed Core
    001 Engine Baseline       :done, 2026-10-01, 2026-10-15
    002 IDE Workspace         :done, 2026-10-16, 2026-10-31
    003 Interceptor & Scope   :done, 2026-11-01, 2026-11-10
    004 Memory & Projects     :done, 2026-11-05, 2026-11-12
    006 Portable Distribution :done, 2026-11-10, 2026-11-15
    007 Disposable Identities :done, 2026-11-12, 2026-11-16
    008 Backend Hardening     :done, 2026-11-14, 2026-11-17
    009 Unified Omni HUD      :done, 2026-11-15, 2026-11-17
    010 Burp Raw Editor Polish:done, 2026-11-16, 2026-11-18
    011 Web App Platform      :done, 2026-11-17, 2026-11-18
    012 Desktop Hardening     :done, 2026-11-18, 2026-11-18
    013 Code Review Fixes     :done, 2026-11-18, 2026-11-18
    section Future Roadmap
    014 Asymmetric RS256 Auth :2026-12-01, 2026-12-15
    015 gVisor Tool Sandbox   :2026-12-16, 2027-01-15
    016 Team Collab & Cloud   :2027-01-16, 2027-03-01
```

### 9.1 Phase Status Summary
- **Phase 001 (`001-engine-baseline`):** Go engine, embedded PostgreSQL supervisor, JWT auth. **[Implemented & Verified ✅]**
- **Phase 002 (`002-ide-workspace`):** Multi-shell terminal, instrumented browser, file tree & Monaco editor. **[Implemented & Verified ✅]**
- **Phase 003 (`003-interceptor`):** Burp-like proxy, fail-closed scope gate, intercept/forward/drop. **[Implemented & Verified ✅]**
- **Phase 004 (`004-memory-projects`):** Project workspaces, Hermes persistent memory, finding recall. **[Implemented & Verified ✅]**
- **Phase 005 (`005-providers-skills`):** Multi-provider LLMs, offensive skills library, MCP server registry. **[Implemented ✅]**
- **Phase 006 (`006-distribution`):** Portable standalone distribution, Windows launcher, brand hygiene. **[Implemented ✅]**
- **Phase 007 (`007-disposable-identities`):** Disposable email mailboxes, native OTP extraction, link clicking. **[Implemented & Verified ✅]**
- **Phase 008 (`008-backend-hardening`):** SSRF dial guards, PostgreSQL cleanup, per-task proxy attribution. **[Implemented & Verified ✅]**
- **Phase 009 (`009-unified-ide-omni-ui`):** Unified AppSidebar, standalone routes, squeezable Omni Agent HUD. **[Implemented & Verified ✅]**
- **Phase 010 (`010-workspace-proxy-omni-polish`):** Sticky headers, Burp raw request editor, theme harmonization. **[Implemented & Verified ✅]**
- **Phase 011 (`011-web-app-platform`):** Complete adaptation of Web App to VirusAI, folder modal, proxy view. **[Implemented & Verified ✅]**
- **Phase 012 (`012-desktop-production-hardening`):** PostgreSQL durability (`fsync=on`), portfinder, auto-update. **[Implemented & Verified ✅]**
- **Phase 013 (`013-code-review-fixes`):** API versioning (`/api/v1/`), Prometheus `/metrics`, persistent audit log. **[Implemented & Verified ✅]**

---

## 10. Key Performance Indicators (KPIs) & Acceptance Criteria

| Metric | Target Goal | Verification Method |
| :--- | :--- | :--- |
| **Scope Slip Violations** | **0 Unapproved Requests** (100% Fail-Closed) | Automated E2E test scanning unapproved domain produces immediate 403. |
| **First-Run Setup Time** | **< 60 seconds** to active workspace | Clean system installation to authenticated `/ide` state. |
| **Crash Rate** | **< 0.01%** of sessions | Zero unhandled panic terminations in `engine.log`. |
| **Proxy Raw Editor Sync Accuracy** | **100% Roundtrip Fidelity** | Automated fuzz test comparing parsed AST vs raw HTTP bytes. |
| **Terminal Compatibility** | **100% ANSI / xterm Compliance** | Running `htop`, `vim`, and interactive CLI tools over PowerShell and WSL. |
| **Code Review & Typecheck Health** | **0 TypeScript Errors, 0 Lint Warnings** | `tsc --noEmit` and `go vet ./...` passing on all modules. |

---

> **End of Document.**  
> *VirusAI — The Sovereign Offensive Security Workspace.*

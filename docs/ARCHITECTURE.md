# VirusAI Architecture Overview

VirusAI is an autonomous, AI-driven security engineering and penetration testing platform packaged as a high-performance single desktop/server executable.

```
+-----------------------------------------------------------------------------------+
|                                 VirusAI Desktop UI                                 |
|  (Next.js 16 + TailwindCSS + Monaco Editor + Xterm.js + Embedded Webview Browser) |
+-----------------------------------------+-----------------------------------------+
                                          |
                      HTTP API & SSE / WebSocket (:8790)
                                          |
+-----------------------------------------v-----------------------------------------+
|                               VirusAI Go Engine (:8790)                           |
|                                                                                   |
|  +--------------------+  +----------------------+  +---------------------------+  |
|  |  Omni Agent Brain  |  | Disposable Identity  |  |   PTY Terminal Manager    |  |
|  |  (Planner/Worker)  |  |  (Temp Email / OTP)  |  |   (PowerShell / WSL)      |  |
|  +--------------------+  +----------------------+  +---------------------------+  |
|  |  Task Orchestrator |  | Project & Memory Mgr |  |   Target Gate Evaluator   |  |
|  +--------------------+  +----------------------+  +---------------------------+  |
+-----------------------------------------+-----------------------------------------+
                    |                                             |
     Internal SQL Pool (:8792)                       Proxy Loop & Interception (:8791)
                    |                                             |
+-------------------v---------------+         +-------------------v-----------------+
|   Embedded PostgreSQL Cluster     |         |     Security Recording Proxy        |
|  (Automatic initdb, port 8792,    |         |  (Port 8791, TLS MitM, Repeater,    |
|   zero external dependencies)     |         |   fail-closed target scope gate)    |
+-----------------------------------+         +-------------------------------------+
```

---

## 1. Core Subsystems

### 1.1 Backend Engine (`virusai.exe` on `:8790`)
- **Language:** Go 1.22+
- **HTTP Routing:** Standard Go library `net/http` with pattern matching.
- **Embedded Web Assets:** Compiles the entire pre-built Next.js frontend into Go binary with Go `embed` (`-tags embedui`), running standalone without Node.js in production.
- **Auth:** JWT token authentication with instantaneous revocation upon password rotation.

### 1.2 Security Recording & Intercept Proxy (`:8791`)
- **Engine:** Built-in Go HTTP/HTTPS MitM proxy.
- **Port:** `127.0.0.1:8791`.
- **Capabilities:**
  - Full request/response logging to PostgreSQL.
  - Live intercept, edit-and-forward, and drop controls.
  - Built-in Repeater engine for manual exploration.
  - **Fail-Closed Scope Gate:** Inspects every outbound request against the active task/project scope. Requests outside permitted domains receive `403 Forbidden` immediately.

### 1.3 Embedded Database Cluster (`:8792`)
- **Engine:** Standalone PostgreSQL cluster initialized dynamically on first boot.
- **Storage:** Local user application directory (`%AppData%/VirusAI/data/pg`).
- **Isolation:** Bound strictly to `127.0.0.1:8792` with cryptographic password generated at startup.

---

## 2. Unified User Experience & UI Structure

VirusAI features a consolidated, ergonomic interface designed for seamless security workflows:

1. **Global Sidebar:**
   - Unified navigation across **IDE**, **Console Dashboard**, **Terminal**, **Browser**, **Proxy**, **Tasks**, and **Findings**.
   - Integrated **Project Switcher & Creator** allowing instant multi-target workspace switching.
   - High-contrast, fatigue-free **Ergonomic Light and Dark Themes**.

2. **Unified IDE Workspace:**
   - **Right-Side Workspace Tree:** Clean folder and file manager with one-click **New File** and **New Folder** modal creation.
   - **Editor Core:** Full Monaco code editor with live syntax highlighting, autosave, and side-by-side Markdown rendering.
   - **Detachable Floating Omni Copilot:** Collapsible HUD (`Ctrl+Space`) that smoothly squeezes the workspace rather than covering critical code or terminals.

3. **Multi-Source Omni Perception:**
   - The AI agent simultaneously observes:
     - Active Terminal buffers
     - Live Browser DOM & URLs
     - Open Files and note scratchpads
     - Recorded HTTP Proxy flows
     - Active Vulnerability Findings
     - Current Task Execution Trees
   - **Attach All & Auto-Sync:** One-click instant context bundle feeding straight into the LLM reasoning loop.

4. **Disposable Identities Engine (Phase 007):**
   - Native disposable email mailbox provisioning.
   - Automatic background polling for verification links and OTP codes.
   - Autonomous verification flow execution for testing sign-up, account recovery, and BOLA/IDOR scenarios.

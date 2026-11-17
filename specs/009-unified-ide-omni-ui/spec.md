# Spec — Phase 009: Unified IDE & Omni Agent UI

---
owner: gemini-antigravity
created: 2026-11-17
updated: 2026-11-17
status: implemented
---

## 1. Goal & Context

Phase 009 consolidates the entire VirusAI user experience into a unified, ergonomic, and seamless workflow. Previously, the IDE workspace and console dashboard felt disconnected, the tools (Terminal, Browser, Proxy) were scattered across separate sub-screens, context attachment for the AI agent was single-select and clunky with overflow scrollbars, and Light Mode suffered from low contrast and unreadable text.

Phase 009 solves these challenges across four core dimensions:
1. **Unified Application Navigation:** The IDE workspace and the Console are integrated into a single application shell under a persistent AppSidebar.
2. **Dedicated Function Pages:** First-class standalone routes for `/function/terminal`, `/function/browser`, and `/function/proxy` directly adjacent to Dashboard, Tasks, and Findings.
3. **Right-Aligned Workspace File Explorer:** File and folder management moved to the right panel with modal-based quick creation (`New File`, `New Folder`), leaving the left for global application navigation.
4. **Squeezable Omni Agent Copilot HUD (`Ctrl+Space`):** A floating, multi-source perception HUD that smoothly compresses the underlying workspace (preventing code/terminal obscuration) and supports universal multi-source context perception (`@Terminal`, `@Browser`, `@File`, `@Proxy`, `@Findings`, `@Tasks`) with `Attach All` and `Auto-Sync Omni`.
5. **Ergonomic Eye-Friendly Light & Dark Themes:** Harmonized neutral zinc color palette, high-contrast typography, and unified visual identity without external branding references.

---

## 2. Functional Requirements

### FR-01: Unified Navigation & Project Switcher
- The AppSidebar persists across all application views including `/ide`.
- Includes a dedicated **Project Selector & Creator** dropdown in the header, allowing the operator to switch between penetration testing targets or provision new project workspaces instantly.
- The top-bar inside the IDE no longer duplicates global console links (`Dashboard`, `Findings`, `Tasks`).

### FR-02: Consolidated Standalone Function Routes
- `/function/terminal`: Full-screen xterm.js terminal session supporting PowerShell and WSL.
- `/function/browser`: Full-screen proxied webview browser with live address bar, navigation controls, and dev inspection.
- `/function/proxy`: Dedicated security proxy workbench (HTTP History, Live Intercept, Forward/Drop, Repeater).

### FR-03: Right-Side File Explorer & File Creation
- The file explorer sits on the right side of the IDE workspace.
- The file tree header provides:
  - `New File` button: Opens a sleek modal prompt for filename/path.
  - `New Folder` button: Opens a modal prompt for folder creation.
  - Refresh and collapse controls.
- Left-click opens files in Monaco editor; Markdown files render in side-by-side or preview mode.

### FR-04: Squeezable Omni Agent HUD
- Keybinding `Ctrl+Space` or header button opens the Omni Agent HUD.
- When opened, the underlying IDE workspace (or function view) smoothly reduces its width (`calc(100% - 460px)`), ensuring all editor text, terminal logs, or browser content remain 100% visible and interactive.
- Supports simultaneous multi-source context capture:
  - `@Terminal`: Grabs the latest 1,200 characters of terminal buffer.
  - `@Browser`: Grabs active URL, page title, and DOM snapshot.
  - `@File`: Grabs active editor file path and content.
  - `@Proxy`: Grabs recent HTTP proxy flows.
  - `@Findings`: Grabs active vulnerability findings.
  - `@Tasks`: Grabs running task status and steps.
- Provides `Attach All` to capture all 6 sources simultaneously.
- Provides `Auto-Sync Omni` toggle to automatically maintain fresh perception without manual tagging.

### FR-05: Ergonomic Light/Dark Theme System
- Full synchronization between IDE editor themes and Console UI.
- Dark theme: Slate/Zinc deep obsidian (`#09090b` / `#121214`) with crimson accents (`#C8102E`).
- Light theme: Crisp zinc backgrounds (`#f8fafc` / `#ffffff`), deep slate text (`#0f172a`), high-contrast borders (`#e2e8f0`), and soft crimson highlights.

---

## 3. Verification & Acceptance Criteria

- [x] **V-01 (Navigation):** Navigating between `/ide`, `/function/dashboard`, `/function/terminal`, `/function/browser`, `/function/proxy` maintains persistent AppSidebar and active project state.
- [x] **V-02 (Right Explorer):** Creating files (`test.py`) and directories (`recon/`) creates entries in the workspace tree and opens them in Monaco editor without refresh.
- [x] **V-03 (Omni HUD Squeeze):** Toggling Omni Agent HUD via `Ctrl+Space` animates the layout, reducing workspace width without obscuring editor lines or scrollbars.
- [x] **V-04 (Multi-Context):** Clicking `Attach All` populates all active sources into the prompt staging chips with individual remove controls.
- [x] **V-05 (Branding Cleanliness):** Zero mentions of "ARTEX" or "Burp" exist in user-facing UI elements.
- [x] **V-06 (Theme Toggle):** Switching to Light Mode renders crisp, easily readable text across both console tables and Monaco editor.

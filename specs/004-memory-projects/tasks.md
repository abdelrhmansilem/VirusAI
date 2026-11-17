# Tasks: Phase 004 — Notes & Documentation + Workspace Toggles + Burp Workbench + AI Agent

**Feature Branch**: `004-memory-projects`
**Status**: Completed

## Tasks

### Component 1: Workspace Pane Toggles (Activity Bar / Header Controls)
- [x] T001: Implement toggle state management in `ide-shell.tsx` for `files`, `terminal`, `browser`, and `agent`.
- [x] T002: Add Header Pane Toggle Bar with icons, badges, and tooltips in `ide-shell.tsx` (shortcuts: Ctrl+B, Ctrl+J, Ctrl+Shift+B, Ctrl+Shift+A).
- [x] T003: Dynamic split calculation: gracefully hide panels while preserving active PTY sessions and WebContentsView tabs.
- [x] T004: Support single-pane full screen mode when only one panel is active.

### Component 2: Editor Modes & Controls (Edit, Markdown Review, Split, Test/Run)
- [x] T005: Add Toolbar to `files-pane.tsx` with `Edit`, `Review (Preview)`, `Split`, and `Test/Run` modes.
- [x] T006: Build rich Markdown Preview component (`markdown-preview.tsx`) supporting GitHub Flavored Markdown, code blocks with syntax highlighting, tables, callouts, and local image previews (`virusai-file://`).
- [x] T007: Build Side-by-Side Split View (Code on left, Live Rendered Markdown on right) for real-time document drafting.
- [x] T008: Implement `Test / Run` action: sends script contents or shell commands to the active Terminal tab via WebSocket PTY.

### Component 3: Notes & Documentation Module
- [x] T009: Create dedicated `notes/` workspace structure with quick "New Note" and templates dropdown (`notes-templates.ts`):
  - Security Finding / Bug Bounty PoC template
  - Target Recon & Attack Surface template
  - Methodology Checklist template
- [x] T010: Implement Clipboard Image Paste (`Ctrl+V`) directly in editor: saves to `notes/img/<stamp>.png` and auto-inserts Markdown image link.
- [x] T011: Connect Browser Screenshot (`Camera` button) to auto-save and copy/insert directly into active note.

### Component 4: In-App AI Attack Agent (`agent-pane.tsx`)
- [x] T012: Integrated 4th pane in IDE Workspace with conversation management and LLM profile selection.
- [x] T013: Context Bridge Chips:
  - `@Terminal`: Injects active terminal buffer.
  - `@Browser`: Injects active proxied URL and status.
  - `@File`: Injects active editor code/note.
  - `@ProxyTraffic`: Injects live mitmproxy transactions from `127.0.0.1:8791`.
  - `@Findings`: Injects confirmed target vulnerabilities.
- [x] T014: Interactive execution: AI Agent can trigger commands directly into the active Terminal.
- [x] T015: Browser navigation: AI Agent can steer the proxied browser to target endpoints.

### Component 5: In-App Burp Workbench (`burp-workbench.tsx`)
- [x] T016: HTTP History inspector for Proxy port 8791 with Method badges, Status codes, Duration, and Scope Gate verification.
- [x] T017: Request & Response split inspector with raw headers, body, and status metrics.
- [x] T018: In-App Repeater: craft and send raw HTTP requests with method, headers, and body, with response analysis.
- [x] T019: Target Scope Gate manager: real-time visualization of fail-closed boundaries enforced by `traffic/scope_gate.go`.
- [x] T020: Direct Bridges: "Send to Repeater", "AI Vulnerability Audit", and "Open in Browser".
- [x] T025: Live Proxy Intercept Queue with real-time Forward / Drop and on-the-fly request tampering (Headers & Body editing).

### Component 6: Findings Hub & Unified Experience (`findings-hub.tsx` & `globals.css`)
- [x] T021: In-App Findings Hub with severity badges (Critical, High, Medium, Low, Info) and search filtering.
- [x] T022: Quick PoC generator: generates a structured Markdown PoC note directly in the editor from any finding.
- [x] T023: Seamless Navigation: 1-click transit between IDE Workspace, Burp Workbench, Findings Hub, and Console.
- [x] T024: Global Theme Unification: Jet Black (`#0B0B0C`), Smoke Grey (`#8A8D93`), and Cherry Red (`#C8102E`) enforced across both `:root` and `.dark`.
- [x] T026: Project & Engagement Switcher (`api.tasks` / `api.setActive`) integrated into IDE Header with live scope synchronization.
- [x] T027: AI Agent Dynamic Injected Prompt Bridge (`injectedPrompt`) from Repeater, History, and Findings.

### Component 7: Multi-Source Perception & Global Omni Agent (`global-omni-agent.tsx` & `omni-agent-store.ts`)
- [x] T028: Multi-Context Staging State (`ActiveContextMap`): simultaneous attachment of Terminal, Browser, Active File, Proxy Traffic, Target Findings, and Tasks/Scope.
- [x] T029: 1-Click `[⚡ Attach All Active Context]` button: concurrent asynchronous resolution of all 6 perception streams.
- [x] T030: Expandable Context Staging Inspector & Auto-Sync Omni Mode (`useOmniAgentStore`).
- [x] T031: Global Omni Agent Drawer: accessible from any route across both IDE and Console views via hotkey (`Ctrl+Space`) and Cyber Launcher floating badge.
- [x] T032: Actionable Agent Cards: inline command execution in terminal (`[▶ Run in Terminal]`), browser steering (`[🌐 Navigate Browser]`), and findings registration.

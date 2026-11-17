# Spec — Phase 010: Workspace Multi-Project, Proxy Burp-Style Editor & Ergonomic UI Polish

---
owner: gemini-antigravity
created: 2026-11-17
updated: 2026-11-17
status: in_progress
---

## 1. Goal & Context

Phase 010 addresses critical user experience refinements across project workspace isolation, IDE layout stability, AI omni-context presentation, and the Proxy Workbench editing workflow:

1. **Local Project Folder Selection & Directory Isolation:**
   - Allow operators to pick an exact local directory path on their machine when creating a project.
   - When switching projects, immediately re-root the IDE file tree to that project's folder instead of leaving old files open.
2. **Review-First IDE Default:**
   - Default note / markdown viewing mode in the IDE to **Review** (`preview`) instead of **Split**.
3. **Sticky Global Header & Unbroken Split Controls:**
   - Make the top application header unconditionally sticky so search, sidebar trigger (`[ 🗖 ]`), settings, and theme controls stay fixed at the top during scrolling.
   - Ensure the sidebar trigger button never disappears when the sidebar collapses.
   - Hide the project switcher cleanly inside the collapsed sidebar icon mode (`group-data-[collapsible=icon]:hidden`).
   - Remove redundant second Light/Dark button from inside the IDE secondary toolbar.
4. **Native Background Omni Context & UI Decoupling:**
   - Remove the clunky `CONTEXT PERCEPTION` attachment bar, pills, and scrollbar from the AI Agent chat panel.
   - Make Omni context (Terminal, Browser, Files, Proxy, Findings, Tasks) permanently active and synced in the background by default.
5. **Burp Suite-Style Full Raw Request Editing in Proxy:**
   - Provide a full HTTP request editor (Headers + Body) in both Repeater and Intercept.
   - Two-way sync: changing the method dropdown updates the raw request line immediately; editing the raw request line updates the method dropdown and target URL.
6. **Responsive Proxy Layout with Omni Agent:**
   - Prevent UI breaking and awkward text wrapping when the Omni Agent HUD is open adjacent to the Proxy Workbench.
7. **Complete Theme Harmonization (Light & Dark Modes):**
   - Eliminate all hardcoded black/white classes in `proxy-workbench.tsx`, replacing them with semantic theme tokens (`bg-card`, `bg-background`, `text-foreground`, `border-border`).

---

## 2. Verification Plan

- [ ] V-01: Creating a project with a custom folder switches the IDE file tree to that folder immediately.
- [ ] V-02: Opening a markdown note in the IDE opens in Review mode by default.
- [ ] V-03: Scrolling down keeps the top header pinned at the top (`sticky`).
- [ ] V-04: Collapsing the sidebar hides the project dropdown button cleanly without horizontal overflow, and the split trigger button remains visible to re-expand.
- [ ] V-05: Redundant Light button in the IDE secondary bar is removed.
- [ ] V-06: AI Agent chat interface is clean without the context attachment bar, but receives full omni context in sent prompts.
- [ ] V-07: Proxy Repeater allows editing full raw requests, and changing the method dropdown updates the raw request.
- [ ] V-08: Light mode in Proxy renders crisp cards and readable text without dark-on-dark or white-on-white bugs.
- [ ] V-09: TypeScript typecheck passes with 0 errors (`npx tsc --noEmit`).

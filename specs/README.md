# VirusAI â€” phase map

Spec Kit is the system of record. One directory per phase, in build order. A phase is specified
before it is built and is only closed when its gate evidence is written down.

| # | Phase | Purpose | Status |
|---|-------|---------|--------|
| 001 | `001-engine-baseline` | Fork, decouple, owner of its own database, desktop shell that starts it | Implemented â€” gates G-build / G-run / G-auth green |
| 002 | `002-ide-workspace` | Terminal (PowerShell + WSL), proxied browser, file tree/editor, splits and detachable tabs | In progress — browser cert-pin defect fixed (G-build green; SC-006 live run pending, see `002-ide-workspace/verify-2026-11-19-certpin.md`) |
| 003 | `003-interceptor` | Burp-like proxy inside the app: capture, pause, edit, forward, replay, hard scope gate | Implemented + verified â€” fail-closed gate built, 12/12 tests + live e2e (allow + deny); G-scope GREEN |
| 004 | `004-memory-projects` | Projects, sessions, notes with images, durable memory across runs | 004A implemented + verified at `ce77af5` (projects/sessions/memory/recall); UI (notes/IDE) in flight in `web/` (Gemini, uncommitted); 004B per-project roots deferred |
| 005 | `005-providers-skills` | AI providers, the important skills from `D:\skills`, MCP servers | Complete - providers, MCP registry, skill loader, visibility and platform CRUD shipped; 10 bundled skills. Content curation continues in 005A |
| 006 | `006-distribution` | Signed installer, auto-update, first-run experience, licence compliance | Portable built + clean-install health 200 (G-ship GREEN). NOT a completed "Signed installer": code signing, auto-update and app icon are open follow-ups |
| 007 | `007-disposable-identities` | Disposable email identities, OTP/verification-link extraction, evidence linkage â€” native Go, direct egress | Implemented â€” engine COMPLETE at `6af8c52` (REST APIs, 7 agent tools, guards; 7 slices gated PASS); UI panel integrated |
| 008 | `008-backend-hardening` | Close the backend-review items still open at HEAD, plus retained hardening notes (no confirmed findings) | Implemented - 4 FR closures (FR-A/B/C/D), 10/10 tasks, adversarial SURVIVED, QA ship, 0 confirmed findings |
| 009 | `009-unified-ide-omni-ui` | Unified IDE inside persistent AppSidebar, standalone function routes (Terminal/Browser/Proxy), Project Switcher, right-side explorer, squeezable Omni Agent HUD (Ctrl+Space), and ergonomic Light/Dark themes | Implemented & verified |
| 010 | `010-workspace-proxy-omni-polish` | Local project folder selection, review-first IDE default, sticky header, split collapse fix, background omni-context, Burp-style raw request editor, and full Light/Dark proxy theme audit | In progress |
| 011 | `011-web-app-platform` | Complete adaptation of ARTEX web frontend to VirusAI: in-app FolderPickerModal, dual-engine proxied browser, Burp-style raw editor, full brand cleansing, and static export | Implemented & verified |
| 005A | `005A-skill-library` | Curated import of 40 external skills plus the 10 bundled, with provenance manifest, requirement validation, role binding and a Skills page | Approved 2026-11-19 as a planning baseline - no code |
| 012 | `012-desktop-production-hardening` | Desktop distribution, data durability, port collision, onboarding, schema and auto-update fixes plus AGPL attribution | In progress |
| 013 | `013-code-review-fixes` | 15 code-review items across security quick wins, maintainability and observability | In progress |
| 014 | `014-platform-control-plane` | Agents gain audited, scope-gated control of files, terminal, proxy, browser and IDE | Approved 2026-11-19 as a planning baseline - no code |
| 015 | `015-project-context` | `tasks.project_id`, one workspace root for operator and AI, per-project dashboard, Workspace page retired | Approved 2026-11-19 as a planning baseline - no code |
| 016 | `016-agent-squad` | Role registry, delegation contract, finding state machine, separated critic and validator | Approved 2026-11-19 as a planning baseline - no code |
| 017 | `017-security-hardening` | Close the R2 review blockers: browser token leak, SSRF and scope-gate bypass, tool re-enable, demo-auth branch | Planning baseline - no code written |

Statuses above were reconciled against HEAD `6af8c52` by the backend review engagement
`virusai-backend-review-2026-11-17` (T-08). Phase 008 neither renumbers nor replaces an earlier
phase; it closes the still-open review items VAI-SRV-01 (partial), VAI-DB-03 and VAI-R6-01. The
review produced **0 confirmed findings** â€” these are correctness/hardening closures of
`needs_validation` items, not confirmed vulnerabilities.

Active plan: `PLAN-2026-11-19.md` orders the open work as 017 (release blockers), then 002 defect fix, then 015 S1-S2, 014, 016, 005A, and finally 015 S3-S4. 017 is a prerequisite, not a parallel track: no external target is browsed before SH-01 and SH-02 are closed.
## Rules for the table

- `Implemented` means the phase's acceptance scenarios pass on a clean data directory and the
  evidence is in the engagement plan.
- A phase may start before the previous one is closed only when it does not import that phase's
  unfinished behaviour.
- Renumbering is not allowed. A dropped phase keeps its directory and gains `status: dropped`.

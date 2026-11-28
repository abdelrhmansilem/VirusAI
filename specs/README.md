# VirusAI Ã¢â‚¬â€ phase map

Spec Kit is the system of record. One directory per phase, in build order. A phase is specified
before it is built and is only closed when its gate evidence is written down.

| # | Phase | Purpose | Status |
|---|-------|---------|--------|
| 001 | `001-engine-baseline` | Fork, decouple, owner of its own database, desktop shell that starts it | Implemented Ã¢â‚¬â€ gates G-build / G-run / G-auth green |
| 002 | `002-ide-workspace` | Terminal (PowerShell + WSL), proxied browser, file tree/editor, splits and detachable tabs | In progress â€” browser cert-pin defect fixed (G-build green; SC-006 live run pending, see `002-ide-workspace/verify-2026-11-19-certpin.md`) |
| 003 | `003-interceptor` | Burp-like proxy inside the app: capture, pause, edit, forward, replay, hard scope gate | Implemented + verified Ã¢â‚¬â€ fail-closed gate built, 12/12 tests + live e2e (allow + deny); G-scope GREEN |
| 004 | `004-memory-projects` | Projects, sessions, notes with images, durable memory across runs | 004A implemented + verified at `ce77af5` (projects/sessions/memory/recall); UI (notes/IDE) in flight in `web/` (Gemini, uncommitted); 004B per-project roots deferred |
| 005 | `005-providers-skills` | AI providers, the important skills from `D:\skills`, MCP servers | Complete - providers, MCP registry, skill loader, visibility and platform CRUD shipped; 10 bundled skills. Content curation continues in 005A |
| 006 | `006-distribution` | Signed installer, auto-update, first-run experience, licence compliance | Portable built + clean-install health 200 (G-ship GREEN). NOT a completed "Signed installer": code signing, auto-update and app icon are open follow-ups |
| 007 | `007-disposable-identities` | Disposable email identities, OTP/verification-link extraction, evidence linkage Ã¢â‚¬â€ native Go, direct egress | Implemented Ã¢â‚¬â€ engine COMPLETE at `6af8c52` (REST APIs, 7 agent tools, guards; 7 slices gated PASS); UI panel integrated |
| 008 | `008-backend-hardening` | Close the backend-review items still open at HEAD, plus retained hardening notes (no confirmed findings) | Implemented - 4 FR closures (FR-A/B/C/D), 10/10 tasks, adversarial SURVIVED, QA ship, 0 confirmed findings |
| 009 | `009-unified-ide-omni-ui` | Unified IDE inside persistent AppSidebar, standalone function routes (Terminal/Browser/Proxy), Project Switcher, right-side explorer, squeezable Omni Agent HUD (Ctrl+Space), and ergonomic Light/Dark themes | Implemented & verified |
| 010 | `010-workspace-proxy-omni-polish` | Local project folder selection, review-first IDE default, sticky header, split collapse fix, background omni-context, Burp-style raw request editor, and full Light/Dark proxy theme audit | In progress |
| 011 | `011-web-app-platform` | Complete adaptation of ARTEX web frontend to VirusAI: in-app FolderPickerModal, dual-engine proxied browser, Burp-style raw editor, full brand cleansing, and static export | Implemented & verified |
| 005A | `005A-skill-library` | Curated import of 40 external skills plus the 10 bundled, with provenance manifest, requirement validation, role binding and a Skills page | In progress 2026-11-28 - manifest/importer/QA being landed (see specs/HANDOFF-2026-11-28.md) |
| 012 | `012-desktop-production-hardening` | Desktop distribution, data durability, port collision, onboarding, schema and auto-update fixes plus AGPL attribution | In progress |
| 013 | `013-code-review-fixes` | 15 code-review items across security quick wins, maintainability and observability | In progress |
| 014 | `014-platform-control-plane` | Agents gain audited, scope-gated control of files, terminal, proxy, browser and IDE | Implemented 2026-11-27 (code T-01..T-08 + verify + QA); packaged-desktop G-ship gate owned by the 023 release work |
| 015 | `015-project-context` | `tasks.project_id`, one workspace root for operator and AI, per-project dashboard, Workspace page retired | Implemented + UI landed 2026-11-28 (fabc622) - QA verdict: Implemented (engine + UI) |
| 016 | `016-agent-squad` | Role registry, delegation contract, finding state machine, separated critic and validator | Implemented 2026-11-28 (d89e4c3, ported from the validated integration line; migration 0010_agent_squad.sql) |
| 017 | `017-security-hardening` | Close the R2 review blockers: browser token leak, SSRF and scope-gate bypass, tool re-enable, demo-auth branch | Implemented 2026-11-21 (8851c02, S1-S8) |

| 005B | `005B-strix-skill-pack` | Strix skill pack: sourced skills, tool-agnostic conversion, skill budget (spec complete, no code) |
| 018 | `018-agent-squad-runtime` | Native agent graph: spawn, mailboxes, wait, lifecycle, budget, graph view | In progress 2026-11-28 (8277e32: store+coordinator+tools+11 coordinator tests green; remaining: budget policy, idle resume, graph API+UI, verify) |
| 019 | `019-hunting-methodology` | Shared threat model, scan modes, finding chain, coverage reconciliation (spec complete, no code) |
| 020 | `020-finding-integrity` | Strict report schema, server-side CVSS, FP gate, dedupe, SARIF and exports (spec complete, no code) |
| 021 | `021-external-strix-engine` | Optional external Strix engine behind a default-deny scope fence (spec complete, no code) |
| 022 | `022-headless-ci` | One-shot CLI, exit codes, GitHub Action PR gating (spec complete, no code) |
| 023 | `023-v0.2.0-beta-hardening` | Close the 20 issues from the 0.1.0-beta.1 QA pass and ship 0.2.0-beta.1 (spec + plan + tasks complete, no code) |

Statuses above were reconciled against HEAD `6af8c52` by the backend review engagement
`virusai-backend-review-2026-11-17` (T-08). Phase 008 neither renumbers nor replaces an earlier
phase; it closes the still-open review items VAI-SRV-01 (partial), VAI-DB-03 and VAI-R6-01. The
review produced **0 confirmed findings** Ã¢â‚¬â€ these are correctness/hardening closures of
`needs_validation` items, not confirmed vulnerabilities.

Active plan: `PLAN-2026-11-19.md` orders the open work as 017 (release blockers), then 002 defect fix, then 015 S1-S2, 014, 016, 005A, and finally 015 S3-S4. 017 is a prerequisite, not a parallel track: no external target is browsed before SH-01 and SH-02 are closed.
## Rules for the table

- `Implemented` means the phase's acceptance scenarios pass on a clean data directory and the
  evidence is in the engagement plan.
- A phase may start before the previous one is closed only when it does not import that phase's
  unfinished behaviour.
- Renumbering is not allowed. A dropped phase keeps its directory and gains `status: dropped`.
## Strix integration (2026-11-22)

The Strix-to-VirusAI phases are specified in `STRIX-INTEGRATION-PLAN.md` (coverage matrix, port modes, phase order and gates). They extend the frozen plan; they do not replace or renumber any phase. 018 is in progress (see specs/HANDOFF-2026-11-28.md for exact remaining work); 019, 020, 005B, 021, 022 remain spec-complete with no code. Build order: 018, 019, 020, 005B (parallel with 018), 021, 022.

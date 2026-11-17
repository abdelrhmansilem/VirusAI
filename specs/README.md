# VirusAI â€” phase map

Spec Kit is the system of record. One directory per phase, in build order. A phase is specified
before it is built and is only closed when its gate evidence is written down.

| # | Phase | Purpose | Status |
|---|-------|---------|--------|
| 001 | `001-engine-baseline` | Fork, decouple, owner of its own database, desktop shell that starts it | Implemented â€” gates G-build / G-run / G-auth green |
| 002 | `002-ide-workspace` | Terminal (PowerShell + WSL), proxied browser, file tree/editor, splits and detachable tabs | In progress |
| 003 | `003-interceptor` | Burp-like proxy inside the app: capture, pause, edit, forward, replay, hard scope gate | GREEN - fail-closed gate built, 12 tests + live e2e verified (allow + deny) |
| 004 | `004-memory-projects` | Projects, sessions, notes with images, durable memory across runs | **Done (004A engine)** - projects/sessions/memory/recall landed (commit pending); notes + IDE UI in `web/` (Gemini, uncommitted) |
| 005 | `005-providers-skills` | AI providers, the important skills from `D:\skills`, MCP servers | Not started |
| 006 | `006-distribution` | Signed installer, auto-update, first-run experience, licence compliance | Portable built (146.6 MB) and run from isolated data -> health 200. Signing and an app icon are follow-ups |
| 007 | `007-disposable-identities` | Disposable email identities, OTP/verification-link extraction, evidence linkage - native Go, direct egress | Not started |

## Rules for the table

- `Implemented` means the phase's acceptance scenarios pass on a clean data directory and the
  evidence is in the engagement plan.
- A phase may start before the previous one is closed only when it does not import that phase's
  unfinished behaviour.
- Renumbering is not allowed. A dropped phase keeps its directory and gains `status: dropped`.


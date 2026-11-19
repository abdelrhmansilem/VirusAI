# Changelog

All notable changes to **VirusAI** are documented here.  
Format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/).

---

## [Unreleased]

### Security (Phase 017 — S1–S8 hardening)

- **S1 — JWT removed from browser-proxy view**: `browserProxyView` no longer injects the session token into proxy-view URLs or inline `<script>` blocks. Added `Referrer-Policy: no-referrer` and `X-Content-Type-Options: nosniff` on all proxied HTML responses.
- **S2 — SSRF / DNS-rebinding protection**: `browser_proxy.go` now validates all target hosts through `intercept.IsBlockedOrPrivate` both pre-DNS and at socket-connect time via `net.Dialer.Control`, blocking RFC1918, loopback, link-local, and cloud-metadata addresses. Removed `InsecureSkipVerify: true`; proxy CA cert is now loaded into `RootCAs`.
- **S2 — Exported `IsBlockedOrPrivate`** in `intercept/target_exempt.go` for use by the browser proxy.
- **S3 — Tool escalation guard**: `update_custom_tool` now rejects attempts to re-enable a disabled tool, escalate `kind` to `command`/`script` while enabled, or silently flip `enabled` on; model cannot approve its own tool upgrades.
- **S4 — Mock auth bypass dev-only**: `NEXT_PUBLIC_MOCK=1` bypass in `proxy.ts` and mock token in `auth.ts` are both guarded by `process.env.NODE_ENV !== "production"` and have no effect in production builds.
- **S5 — `?token=` query param scoped to streaming/WS routes**: `extractToken` in `auth.go` only reads `?token=` on paths matching `/api/pty`, `/events`, `/stream`, `/ws`; all other paths require cookie or `Authorization` header.
- **S8 — PTY WebSocket origin hardening**: `ptyUpgrader.CheckOrigin` requires `X-VirusAI-Client: desktop` for empty-origin or `file://` connections, and validates localhost origin ports against the server port or known dev ports.

### Added

- **Phase 014 — Tool catalog seeds** (`agent/toolcatalog.go`): +64 lines of built-in tool definitions.
- **Phase 014 — Toolaudit subsystem** (`server/toolaudit/`): `dbsink.go` + `toolaudit.go` for persistent tool-call audit logging.
- **Phase 014 — FS tools** (`server/tools_fs/tools_fs.go`): sandboxed filesystem access tools.
- **Phase 014 — Proxy tools** (`server/tools_proxy/`): raw HTTP proxy tools with deps wiring.
- **Phase 014 — Workspace root API** (`server/workspace_root.go`, `/api/workspace/root` route): resolves the canonical workspace root with fallback.
- **Phase 014 — Bash cwd decorator** (`server/assembly.go`): decorates Bash tool with working directory context.
- **Phase 015 — Project context indexer** (`internal/context/`): background doc indexer for agent context enrichment (complementary to DB-layer 015 spec; not yet wired to server).
- **Phase 002 — Desktop cert-pin** (`desktop/src/main/certpin.ts`): extracts and verifies proxy CA cert against DER fingerprint with explicit rejection codes.
- **Spec 017** (`specs/017-security-hardening/`): security hardening spec, plan, tasks, and review triage.

### Changed

- `docs/reviews/`: superseded code reviews archived here. `VirusAI_Code_Review_v1_superseded.md` advice on `proxy.ts` deletion is **incorrect and must not be followed** (it would remove the auth gateway).
- `sidequestion/README.md`: renamed feature header from upstream name to VirusAI branding.

### Fixed

- `server/browser_proxy.go`: scheme enforcement — only `http`/`https` accepted as target schemes.
- `server/pty_api.go`: localhost origin port validation prevents foreign-port WebSocket upgrades.
- `web/src/proxy.ts`: mock bypass no longer active in production.
- `web/src/lib/auth.ts`: mock token no longer returned in production.

---

## [0.1.0] — Initial Release (baseline)

> Engine baseline, intercept proxy, unified IDE, web platform, desktop hardening.  
> See `specs/001-engine-baseline/` through `specs/012-desktop-production-hardening/` for full feature details.

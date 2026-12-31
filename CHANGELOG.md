# Changelog

All notable changes to **VirusAI** are documented here.  
Format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/).

---

## [0.2.0-beta.1] — unreleased

Tag it `v0.2.0-beta.1` when the release checklist in
`specs/023-v0.2.0-beta-hardening/checklist.md` is complete. The version lives in
`VERSION`; `scripts/check-version.sh` fails the build when a shipped surface
disagrees with it.

### Added (since 0.1.0-beta.1)

- **Finding integrity (spec 020, 020b)**: a finding is checked before it is written - the false-positive gate runs inside the write transaction in `off` / `shadow` / `enforce` modes (`VIRUSAI_FINDING_GATE`), the duplicate judge answers deterministically when no profile is configured and says so, and evidence is bound to the task that captured it: a quote from another engagement's traffic is refused, not verified.
- **Export set (020b)**: a task's artifacts - report, findings JSON/CSV, SARIF, coverage, run facts - are served with a manifest whose size and SHA-256 are measured from the files on disk, and are listed and downloadable from an Exports tab on the task page.
- **Threat model view (019)**: the run's threat models and their amendments are readable from the API and a Threat model tab, with folded and unfolded state; the run's tools remain the only writer.
- **Agent squad runtime (spec 018)**: a child's scope is a strict subset of its parent's, one blocking wait per node per turn, and a critic gate over both claims.
- **Agent families and validation tiers (spec 024)**: family-scoped roles, the candidate ledger, and the tier machine, with the report gate and replay label on top.
- **Headless CI (spec 022)**: the engine runs without the desktop shell.
- **Hunting methodology (spec 019, partial)**: scan modes, threat model tools, chain enforcement for discovery/validation/reporting, run notes and todos, and the root directive that replaced Strix's prompt wording with our own mechanism.

### Changed (since 0.1.0-beta.1)

- **The false-positive gate defaults to `shadow`, not off.** Off is not neutral: a finding filed while the gate is off carries no verdict, so a report cannot tell "nobody looked" from "looked and it held" without knowing which mode was set that day. Shadow judges every finding, refuses nothing and stores the verdict, so enabling `enforce` later is a decision made on data. Enforce is not the default because it fails closed on evidence that cannot be attributed, and a beta that refuses findings out of the box reads as broken rather than strict. `VIRUSAI_FINDING_GATE` still takes `off`, `shadow` or `enforce`; a typo falls back to shadow, never to enforce.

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

### Still open in this beta

- Binaries are **unsigned** (issue 3): the code-signing certificate is an owner action, so SmartScreen will warn.
- The packaged installer and standalone archive have not been exercised on Windows (issues 1, 2, 15).
- macOS is request-only.
- The finding gate ships in **shadow** by default: every finding is judged and the verdict is stored beside it, but nothing is refused. `VIRUSAI_FINDING_GATE=enforce` refuses findings the gate cannot verify; `off` records that nobody judged them.
- SARIF structure is proven by tests; schema conformance is a test behind a flag whose CI step is pending.

### Fixed

- `server/browser_proxy.go`: scheme enforcement — only `http`/`https` accepted as target schemes.
- `server/pty_api.go`: localhost origin port validation prevents foreign-port WebSocket upgrades.
- `web/src/proxy.ts`: mock bypass no longer active in production.
- `web/src/lib/auth.ts`: mock token no longer returned in production.

---

## [0.1.0-beta.1] — First public beta (2026-11-21)

### Changed

- **The Security Browser pane ships disabled ("Coming soon")**: the desktop `WebContentsView` + certpin pairing failed open questions under live conditions (issuer-cert plumbing differs between Electron's verify proc and the served chain), so the beta shows a placeholder page instead. The engine-side recording proxy, capture, scope gate and agent-driven browsing stay fully live — only the interactive pane is parked. Everything is kept behind a single `BROWSER_PANE_DISABLED` flag for the next beta.
- **The updater banner is unmounted**: the updater itself still runs in the main process, but with no release channel yet the amber strip only rendered an empty bar above the app.

### Fixed

- **Desktop launches no longer show a login form**: with the admin password already set, the engine mints a one-time desktop session token at startup (printed to the same log channel the shell already watches). The shell consumes `GET /api/auth/desktop-session` — loopback peers only, single use, 10-minute TTL — which sets the session cookie and redirects straight into the IDE. First-run setup already signed the operator in. Web mode in a normal browser keeps the login page.
- **Recording-proxy MITM pages died with ERR_FAILED**: go-mitmproxy served each minted leaf alone, so the desktop certpin (which pins by issuer DER) never saw the proxy CA in the presented chain and Chromium rejected every intercepted page. The CA now serves leaf + root (mirroring mitmproxy), with the cached leaf never mutated in place; covered by `traffic/chainedca_test.go`.
- **cert-reject reasons were lost on www/non-www redirects**: the pin verifier records under the TLS connection's hostname while `did-fail-load` carries the renderer's URL; both variants are tried before giving up (`certRejectForUrl`).
- **In-app updater was unreachable**: the main process ran electron-updater (background check, manual download, quit-and-install IPC) but the preload never exposed it and no UI surfaced its state. The preload now exposes `checkUpdate/downloadUpdate/installUpdate/onUpdateStatus`, a desktop-only banner in the main layout shows update-available → download → restart-and-install, and the NSIS/portable `artifactName`s are space-free so `latest.yml` matches the released file — electron-updater can actually resolve the download on GitHub Releases.
- **P0 — Security Browser rejected every domain (regression)**: `validateTargetHost` ran the IP-only check `intercept.IsBlockedOrPrivate` on hostnames; since it reports any non-IP string as blocked, the web-mode browser 403'd all named sites (literal IPs only). Literal IPs are now checked directly and hostnames go through DNS resolution with per-address validation plus the dial-time `Control` check. Regression-proofed by `server/browser_proxy_test.go`.
- **P0 — proxy-view lacked origin isolation**: every `/api/browser/proxy-view` response now carries `Content-Security-Policy: sandbox allow-scripts allow-forms allow-popups allow-modals`, so opening the proxied page as a top-level document (`window.open` or a pasted URL) gives target JS an opaque origin — no engine-origin cookies, `/api/*`, or PTY access. `no-referrer`/`nosniff` moved to the handler head so landing and error pages get them too.
- **P0 — approval-gate hang**: `dbTargetStore.ActivePins` called the proxy scope gate's `ScopeAllowsHost` unconditionally; a task with no declared scope rows admits nothing, so an approved target was never honored — the call re-opened a fresh approval request after every human decision until the wait bound. The prefilter again applies only when the task declares its own direct scope rows (a click cannot widen a declared scope); scope-less tasks rely on the approval itself.
- **P0 — `authInit` panic**: `loginLimiter.allow/reset` are now nil-safe for a `Server` built without the constructor (server tests panicked on the setup endpoint).
- **P1 — proxy port plumbing**: the proxied browser and the desktop `setProxy` call use the recording proxy address the engine actually bound (`s.m.ProxyAddr()` / the traffic API), not the hardcoded `8791` literal, which broke proxied browsing whenever the port collided.
- **P2 — `crossorigin` mangling**: the blanket string replace of the bare word corrupted scripts/JSON containing it; removal is now attribute-shaped (including `use-credentials`).
- **db tests**: `assertEmbeddedApplied` derives the expected migration rows from the embedded migration set itself, so adding a migration can no longer leave the schema untested.

### Changed

- **Target approval gate defaults on**: new tasks and conversations start with the human target-approval gate enabled (fail-closed, as `docs/SECURITY-MODEL.md` documents); an explicit `target_gate: false` opts out and is logged as an audited waiver.
- **Zero-prerequisites release bundles on every platform**: engine zips (Linux amd64/arm64, macOS amd64/arm64, Windows amd64) now carry the pinned PostgreSQL 16.16 binaries (`build.sh` bundles `VIRUSAI_PGSQL_DIR`; the release workflow fetches the matching zonky build per target — same source as `scripts/fetch-postgres.ps1`). `pgkit` already resolves `<exeDir>/pgsql/bin/postgres` on all OSes, so a Linux/macOS zip runs with no system PostgreSQL.

## [0.1.0] — Initial Release (baseline)

> Engine baseline, intercept proxy, unified IDE, web platform, desktop hardening.  
> See `specs/001-engine-baseline/` through `specs/012-desktop-production-hardening/` for full feature details.

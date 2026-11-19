# Phase 017 - Implementation plan

**Spec**: `spec.md` | **Status**: planning only, no code written | **Owner**: chief

## 1. Strategy

Four blockers first, in one branch, because they touch the same two surfaces (the browser proxy and
the auth gate). Everything else is independent and can follow. No feature from 014, 015 or 016 is
allowed to land on top of the current proxy-view or the current `update_custom_tool`.

Order:

```
P0  SH-01 + SH-02   (browser proxy: credential and target validation)
P1  SH-03           (tool registry: disable is sticky)
P1  SH-04           (web: mock out of the production path)
P2  SH-05 + SH-06   (auth: scoped query credentials, revocation, identity)
P2  SH-08 + SH-09   (PTY origin, metrics/docs exposure)
P3  SH-07, SH-10..13 (docs truth, residue, hygiene, CI)
```

Dependencies:

- SH-02 must land before SH-01's proxy session is wired, because the session credential must not be
  usable to reach an internal address even if leaked.
- SH-03 is independent of the browser work and can run in parallel.
- SH-04 must land before any public build; it has no dependency on the rest.
- SH-05 depends on SH-06's `jti` only if the ticket is implemented as a JWT; the preferred design is
  an opaque server-side ticket, so they can be parallel.
- SH-07's "TargetGate default ON" should land after SH-02, otherwise the default would be a promise
  the browser still bypasses.

## 2. SH-01 - Proxy session credential

### Design

Replace every use of the JWT in `browser_proxy.go` and `browser-pane.tsx` with a `proxy_session`.

- `POST /api/browser/session` (authenticated, cookie or bearer): creates
  `{id, secret, expires_at}`. `secret` is 32 random bytes, base64url. The server stores only a
  SHA-256 of the secret.
- Row fields: `id`, `secret_hash`, `task_id`, `pane_id`, `created_at`, `expires_at`,
  `last_used_at`, `revoked_at`. Storage: in-memory map with a mutex is sufficient for a single
  process; if the engine restarts, sessions die, which is acceptable and safer.
- `GET /api/browser/proxy-view?...&ps=<id>.<secret>`: the only route that accepts `ps`. It looks the
  session up, checks expiry, idle timeout, task binding and revocation, then touches `last_used_at`.
  It never accepts the JWT.
- The injected interceptor builds `proxyBase` from `ps=` only. The iframe `src` carries `ps=`.
- Rotation: every top-level navigation calls `POST /api/browser/session/rotate` and the old secret is
  invalidated after a short grace window (5 s) so in-flight subresources do not break.
- Revocation: pane unmount, task switch and logout call `POST /api/browser/session/revoke`.

### Why not cookie-only

The proxied document is sandboxed without `allow-same-origin`, so it has an opaque origin. Its
subresource requests to `/api/browser/proxy-view` are cross-site, and a `SameSite=Strict` cookie is
not attached. Cookie-only would break every asset on the page. A scoped, short-lived credential is
the only option that keeps the pane functional without handing out the session token.

### Tests

- Unit: session lookup rejects expired, revoked, wrong-task and wrong-pane secrets.
- Unit: `proxy-view` with `ps` for task A cannot fetch while task B is active.
- Attack test: take the HTML returned by proxy-view, extract every URL and script literal, assert no
  JWT and no cookie value appears.
- Attack test: replay `ps` against `/api/tasks`, `/api/pty`, `/api/tools` - all 401.
- Regression: a page with relative assets, absolute assets, inline scripts, forms and links still
  renders through the proxy (the existing manual scenario in 002).

## 3. SH-02 - Target validation and the scope gate

### Design

One validator, two call sites.

- New `traffic/ssrf.go` (or an exported helper in `intercept`) exposes
  `ValidateTarget(ctx, rawURL) ([]netip.Addr, error)`:
  - parse, require `http`/`https`, require a host;
  - reject hosts that `intercept.ValidateExemptionHost` rejects;
  - resolve with `net.Resolver.LookupNetIP`;
  - reject if any resolved address satisfies `IsPrivate`/`IsLoopback`/`IsLinkLocal`/`IsUnspecified`/
    `IsMulticast` or is one of `metadataAddrs`;
  - return the addresses for the dialer.
- Dial with `net.Dialer{Control: func(network, address string, c syscall.RawConn) error}`: parse the
  address, compare against the validated set (or re-run the IP checks). This is the anti-rebinding
  check; it sees the actual IP the socket will use.
- Redirect policy re-runs `ValidateTarget` on every hop (replace the current `isBlockedHost` call).
- TLS: build a `tls.Config` with `RootCAs` containing the proxy CA when `proxied=1`, otherwise nil.
  Delete `InsecureSkipVerify`.
- `isProxied` defaults to true. The UI toggle is persisted per task and labelled "direct (bypasses
  the scope gate)" so the operator knows what it does.
- Response limits: keep the 8 MiB HTML cap; add a 32 MiB cap for non-HTML and a 30 s timeout (already
  present).

### Tests

- Table-driven `ValidateTarget`: the eight cases in `spec.md` plus a public host that must pass.
- Fake resolver test: name resolves to `10.0.0.1` - rejected before dial; the dial hook is never
  called with that IP.
- Redirect test: `302` to `http://169.254.169.254/` - rejected, body not fetched.
- Scheme test: `file:///etc/passwd`, `gopher://`, `//evil` - 400.
- Live test against a local HTTPS server with a self-signed cert: without the proxy CA in `RootCAs`
  the request fails; with it, it succeeds. Proves the removal of `InsecureSkipVerify` did not break
  proxied browsing.

## 4. SH-03 - Sticky disable

### Design

In `toolUpdateCustomTool`:

```
next := toDBTool(a)            // keep as a value object, not the source of truth
next.Enabled = existing.Enabled // never from the model
if a.Kind != existing.Kind && (a.Kind == "command" || a.Kind == "script") {
    reject
}
if a.Enabled != nil && *a.Enabled && !existing.Enabled {
    reject
}
```

`toDBTool` keeps defaulting to `true` for the create path; the update path stops calling it for
`Enabled`. Add a `db.UpdateCustomTool` variant that takes an explicit `Enabled` argument so the
handler cannot accidentally pass a model value.

Audit: `guard` already records human approvals. Add an event `tool.enable` written only by the UI
handler, not by the AI tool.

### Tests

- Create command tool -> disabled.
- Model update with `enabled=true` -> 200 with an error result, row still disabled.
- Model update changing `shell` -> `command` -> rejected.
- Operator enable through `PATCH /api/tools/{key}` -> enabled + audit row.
- Model update of description only -> enabled state unchanged.

## 5. SH-04 - Mock out of production

### Design

- Delete the `NEXT_PUBLIC_MOCK` branch from `web/src/proxy.ts`, `web/src/lib/auth.ts` and
  `web/src/lib/api/core.ts`.
- Move `web/src/lib/mock/*` behind `web/src/lib/mock/dev-entry.ts` and a `web-mock` script that uses
  a module alias (`@/lib/api/core` -> mock core). The production entry never imports the mock tree.
- CI: after `npm run build`, run a Node script that scans `.next/static/**/*.js` for a marker string
  exported by `dev-entry.ts`. Fail if found.
- If the owner wants a hosted demo: separate `web-demo` project, no backend, explicit banner.

### Tests

- `npm run build` then the marker scan: absent.
- `NEXT_PUBLIC_MOCK=1 npm run build` then the marker scan: still absent (the variable has no effect).
- `npm run dev:mock` still serves the demo.

## 6. SH-05 / SH-06 - Auth

### Design

- `extractToken(r, allowQuery bool)`; the router calls it with `true` only for the streaming routes.
- Streaming ticket: `POST /api/auth/stream-ticket` returns an opaque 32-byte ticket valid 30 s,
  single use, bound to the route prefix. SSE/WS connect with `?ticket=`.
- `jti`: add a random claim per token. `token_version` is an integer stored in settings, bumped on
  logout (all sessions) and on password change. `verifyJWT` checks the version. This revokes every
  token without a denylist table.
- `sub` = `usr_admin` (the user row that already exists). `role` = `admin` for that row; middleware
  maps it to the existing permission checks.
- `/api/auth/me` returns claims. Remove the literals.

### Tests

- Query token on `/api/tasks` -> 401; on `/api/logs/stream` -> 200.
- Logout then reuse -> 401.
- Password change then reuse an old token -> 401 (already true through key rotation; keep a test that
  proves both mechanisms).
- Stream ticket replay -> 401.
- Guard audit row carries `usr_admin` / `admin`.

## 7. SH-08 / SH-09 - Local surface

### Design

- PTY `CheckOrigin`: exact match against the configured app origins
  (`http://127.0.0.1:<port>`, `http://localhost:<port>`) plus the desktop origin sent as a signed
  header. Reject empty Origin unless a valid desktop token header is present. Move the allowed
  origin set into config so a port collision does not break it.
- PTY requires a one-time ticket in the query, same mechanism as SH-05.
- `/metrics`: if the listen address is loopback, allow; otherwise require a scrape token
  (`Authorization: Bearer <metrics token>` generated at first run and shown once in the UI).
- `/api/docs` and `/api/openapi.yaml`: require auth. Keep them out of the embedded production UI
  unless the operator is logged in.

### Tests

- Origin `http://localhost:3000` (web dev) accepted when configured; `http://localhost:9999`
  rejected; empty Origin without desktop header rejected; `file://` rejected.
- PTY with a valid cookie but no ticket -> 401.
- `/metrics` from a non-loopback bind without a token -> 401; with the token -> 200.

## 8. SH-07, SH-10..13 - Truth and hygiene

- SH-07: default `target_gate=true` in `CreateConversationGated`/task creation; UI shows the toggle
  as "approval required" and an explicit "waive for this task" action that is audited. Update
  `SECURITY.md` and `README.md` to describe the gate precisely (which layer enforces it, what is
  opt-in).
- SH-10: move `VirusAI_Code_Review.md` and `VirusAI_CODE_REVIEW_2026-11-19.md` to
  `docs/reviews/superseded/` and add a header to each: `Superseded by R2 (2026-11-19). Do not apply
  the proxy.ts recommendation: Next.js 16 uses proxy.ts by convention.` Keep the R2 file at the repo
  root until this phase closes, then move it too.
- SH-11: rewrite `CHANGELOG.md` so it describes VirusAI only; move the ARTEX history to
  `docs/legacy/ARTEX.md`; retitle `sidequestion/README.md` and replace `/private/tmp/artex-*` paths
  with generic ones. `specs/001,009,011,012` references get the same treatment.
- SH-12: add `*.exe` to `.gitignore`, move the two binaries out of the tree, align the Go version
  statement with `go.mod`, and set one product version (web, desktop, Go) or document why they
  differ.
- SH-13: add `govulncheck ./...` to CI, enable Dependabot for Go and npm, and make `npm run check`
  green (run `biome check --write` once, then keep it enforced).

## 9. Files expected to change

| Area | Files |
|---|---|
| Browser proxy | `server/browser_proxy.go`, new `server/browser_session.go`, `server/router.go`, `web/src/components/ide/browser-pane.tsx` |
| Target validation | new `traffic/ssrf.go` (or `intercept/validate.go`), `server/browser_proxy.go`, `server/platform_tools.go` |
| Tool registry | `server/platform_tools.go`, `db/tools.go`, `guard/*` |
| Web mock | `web/src/proxy.ts`, `web/src/lib/auth.ts`, `web/src/lib/api/core.ts`, `web/src/lib/mock/*`, `web/package.json`, `.github/workflows/ci.yml` |
| Auth | `server/auth.go`, `server/router.go`, `server/pty_api.go`, `server/conversations.go` |
| Docs | `SECURITY.md`, `README.md`, `CHANGELOG.md`, `docs/reviews/**`, `sidequestion/README.md`, `specs/**` |

## 10. Risk and rollback

- The proxy session rewrite is the riskiest change: if it is wrong, the browser pane goes blank.
  Mitigation: keep the old path behind a build flag for one release, but the flag defaults to the new
  path, and the old path is deleted before the phase closes.
- Removing `InsecureSkipVerify` can break browsing if the proxy CA is not found. Mitigation: log a
  distinct reason code (`ca-missing`, `ca-parse`, `verify-failed`) and surface it in the pane; the
  cert-pin defect work in 002 already established that vocabulary.
- SH-06 version bump logs out every session once, on upgrade. Document it in the release notes.
- Rollback is per-commit: each finding is one commit with its tests, so a bad one can be reverted
  without touching the others.

## 11. Evidence to produce

`specs/017-security-hardening/evidence/` gets, per blocker:

- the control request and response;
- the attack request and response;
- the server log line for the rejection (or the absence of a dial, for SSRF);
- the test name that encodes the pair.

No screenshots of secrets. Redact cookies and tokens in every artifact, as the evidence-hygiene
rules require.
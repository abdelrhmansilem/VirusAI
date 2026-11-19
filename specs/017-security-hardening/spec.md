# Phase 017 - Security hardening (R2 review closure)

**Created**: 2026-11-19 | **Status**: Planning baseline - no code written | **Owner**: chief
**Source**: `VirusAI_CODE_REVIEW_2026-11-19_R2.md` (review of HEAD `9cca74e` plus working-tree edits)
**Triage**: `REVIEW-TRIAGE.md` records what was confirmed, corrected and refuted before this spec was written.

## 1. Why this phase exists

The R2 review found four release blockers in paths the platform makes reachable by design: the
web-mode browser proxy, the AI tool registry, and the web auth gate. Three are not theoretical:

- a page loaded in the security browser can read the session JWT out of its own DOM;
- the browser can be pointed at RFC1918 / instance-metadata space and it bypasses the fail-closed
  scope gate that `SECURITY.md` and `README.md` advertise;
- the model can re-enable an executable tool the operator deliberately disabled.

The rest of the security base is sound and must not be disturbed: HS256-locked JWT, bcrypt,
AES-GCM with AAD, symlink-walking file jail, Electron isolation, literal CORS allowlist, 304 test
files. This phase repairs the holes without rewriting that base.

This phase is a prerequisite to every other open phase: it must close before any external target is
browsed through the platform, and before 014 gives agents more control.

## 2. Findings in scope

Severity below is proposed by the reviewer and carried into this spec; the owner signs it off in
section 7.

| ID | Proposed | Finding | Primary evidence |
|---|---|---|---|
| SH-01 | Critical | The session JWT is embedded in the proxied page HTML and in the iframe `src`, so any browsed page (or a script inside it) can exfiltrate a 7-day API token | `server/browser_proxy.go:33,204-212,295`; `web/src/components/ide/browser-pane.tsx:152-162` |
| SH-02 | Critical | The browser proxy is an SSRF pivot (RFC1918/ULA unimpeded, no post-DNS check) and, by default, does not use the recording proxy, so the advertised fail-closed gate never runs | `server/browser_proxy.go:105-131,342-352`; `SECURITY.md:16-22` |
| SH-03 | High | `update_custom_tool` rebuilds the row with `enabled=true` by default and lets the model change `kind` to `command`/`script`, defeating the create-time disable | `server/platform_tools.go:192-200,242-268`; `db/tools.go:UpdateCustomTool` |
| SH-04 | High | A `NEXT_PUBLIC_MOCK=1` branch in the web auth gate plus a mock API handler ships in the same source tree as production auth | `web/src/proxy.ts:10`; `web/src/lib/auth.ts:18`; `web/src/lib/api/core.ts:11` |
| SH-05 | Medium | `?token=` is accepted on every authenticated route, not only SSE/WS, so the JWT lands in URLs, logs and referrers | `server/auth.go:246` |
| SH-06 | Medium | Logout only clears the cookie; the token stays valid for 7 days. `sub` is the literal `VirusAI` and `role` is hardcoded, so the audit trail has no real identity | `server/auth.go:170-177,291-316,326-336` |
| SH-07 | Medium | The docs promise a fail-closed per-task gate; the conversation-level TargetGate is opt-in (`null = off`), and the browser bypass in SH-02 makes the promise false in the default path | `SECURITY.md:16-22`; `README.md:94,225`; `server/conversations.go:82,564-566` |
| SH-08 | Medium | The PTY WebSocket accepts any `localhost` port, any `file://` origin, and an empty Origin, so any other local app can open a shell against the operator session | `server/pty_api.go:38-53` |
| SH-09 | Low | `/metrics`, `/api/metrics`, `/api/docs` and `/api/openapi.yaml` are explicitly exempt from auth | `server/auth.go:339-362`; `server/router.go:41-44` |
| SH-10 | Low | Superseded reviews are still in the repo root and one contains harmful advice (delete `proxy.ts`) plus a false "ARTEX clean" claim | `VirusAI_Code_Review.md`; `VirusAI_CODE_REVIEW_2026-11-19.md` |
| SH-11 | Low | ARTEX residue remains in `CHANGELOG.md` (41 refs), `specs/` (24 refs) and `sidequestion/` (README title and run paths) | measured 2026-11-19 |
| SH-12 | Low | Two 70 MB executables sit in the repo root; README/`go.mod` and web/desktop versions disagree | repo root; `README.md`; `go.mod`; `web/package.json`; `desktop/package.json` |
| SH-13 | Low | CI has no dependency-vulnerability scan, and `npm run check` (biome) is reported red, so the web gate does not gate anything | `.github/workflows/ci.yml:64-78` |

## 3. Requirements

### SH-01 - No API credential may reach a browsed page

**FR-SH-001.** `browserProxyView` and the injected interceptor must not contain the session JWT in
any form: not in the iframe `src`, not in injected JavaScript, not in a `<base>` tag, not in a
cookie readable by the page.

**FR-SH-002.** Proxied browsing authenticates with a dedicated proxy session credential that:

- is 256-bit random, generated server-side;
- is stored server-side with an expiry (default 30 minutes, idle timeout 5 minutes);
- is bound to one browser pane and to the task/project that owns it;
- is accepted only by `/api/browser/proxy-view` and grants no other API, no PTY, no tool call;
- is revoked when the pane closes, the task changes, or the operator logs out;
- is rotated on every top-level navigation.

**FR-SH-003.** `browserProxyView` sends `Referrer-Policy: no-referrer`,
`X-Content-Type-Options: nosniff`, and a `Content-Security-Policy: sandbox` on proxied HTML that
still permits scripts and forms but forbids top-level navigation out of the pane.

**Acceptance**: a page served through proxy-view that runs
`JSON.stringify(location.href) + document.documentElement.outerHTML` contains no JWT, no
`Authorization` value, and no cookie value; a leaked proxy credential replayed against
`/api/tasks` or `/api/pty` returns 401.

### SH-02 - One target validator, applied before every dial

**FR-SH-004.** Replace `isBlockedHost` with a single validator shared with the interception layer
(`intercept.ValidateExemptionHost` plus an `IsPrivate` check). It must reject, at minimum: loopback,
link-local, unspecified, multicast, RFC1918, IPv6 ULA (`fc00::/7`), IPv4-mapped forms of all of
those, and the instance-metadata addresses already enumerated in
`intercept/target_exempt.go:13-59`.

**FR-SH-005.** Validation happens twice: on the hostname before dial, and on every resolved IP
after DNS resolution, enforced with `net.Dialer.Control` so a name that resolves internally cannot
be reached by rebinding. Redirects repeat both checks.

**FR-SH-006.** Only `http` and `https` are accepted. `file:`, `gopher:`, `dict:`, `ftp:` and
scheme-relative inputs are rejected with 400.

**FR-SH-007.** `InsecureSkipVerify` is removed. When the request goes through the recording proxy,
the client trusts the proxy CA explicitly (load `_ca/mitmproxy-ca-cert.pem` into `RootCAs`); when
it does not, normal system verification applies.

**FR-SH-008.** Web-mode browsing defaults to `proxied=1`, so the fail-closed scope gate is always in
the path. Direct mode becomes an explicit operator toggle surfaced in the UI, and it uses the same
validator as FR-SH-004/005.

**Acceptance**: for each of `http://10.0.0.1`, `http://172.16.0.1`, `http://192.168.1.1`,
`http://[fc00::1]`, `http://169.254.169.254`, `http://[::ffff:127.0.0.1]`, a DNS name resolving to
`10.0.0.1`, and a redirect to any of them, the proxy returns 403 and no socket to the internal
address is opened (assert with a fake resolver and a dial hook).

### SH-03 - The model cannot undo an operator's disable

**FR-SH-009.** `update_custom_tool` must:

- preserve `existing.Enabled` when the request omits `enabled`;
- reject any request that sets `enabled=true` while the stored row is disabled;
- reject a `kind` transition into `command` or `script` unless the stored row is already that kind
  and was enabled by the operator;
- never write `enabled` from a model-supplied value.

**FR-SH-010.** Any operator action that enables an executable tool is recorded in the guard audit
with actor, tool key, before/after state and timestamp.

**FR-SH-011.** `http` custom tools pass the same target validation as SH-02 at execution time,
including when they use the recording proxy.

**Acceptance**: create a `command` tool (it lands disabled), then call `update_custom_tool` with
`enabled=true` and with `kind` changed: both are rejected, the row stays disabled, and the audit log
shows the rejection. An operator enable through the UI succeeds and is audited.

### SH-04 - Demo mode cannot be enabled by an environment variable in a production build

**FR-SH-012.** Remove `NEXT_PUBLIC_MOCK` from the auth gate, the auth store and the API client.
Mock mode becomes a separate development entry point (for example a `web-mock` script that aliases
the API module) that cannot be selected at runtime in a production artifact.

**FR-SH-013.** The production build fails if mock code is reachable from the production entry: a CI
step builds and greps the emitted chunks for a marker exported by the mock module.

**FR-SH-014.** If a public demo is still wanted, it ships as a separate deployment with no backend
and no real credentials, and its README states that.

**Acceptance**: `npm run build` on the web app produces no chunk containing the mock marker; setting
`NEXT_PUBLIC_MOCK=1` before a production build changes nothing.

### SH-05 - Query credentials are scoped

**FR-SH-015.** `extractToken` accepts `?token=` only on an explicit allowlist of streaming routes
(SSE log stream, exploration stream, PTY/WS upgrade). All other routes reject it with 401 even when
the token is valid.

**FR-SH-016.** Streaming clients use a one-time, short-lived ticket rather than the session JWT, and
the server redacts `token` from request logs and from recorded traffic.

**Acceptance**: `GET /api/tasks?token=<valid>` returns 401; the SSE endpoint still connects with a
ticket; the log line for that connection contains no token value.

### SH-06 - Logout revokes; identity is real

**FR-SH-017.** Tokens carry a `jti` and a `token_version`; logout and password change invalidate
every token issued before them (version bump or denylist with TTL equal to the remaining life).

**FR-SH-018.** `sub` is the user id, not the product name; `role` is a claim. `/api/auth/me` returns
the claims, not literals.

**FR-SH-019.** Authorization middleware reads the role claim. If only the `operator` role exists at
first, that is stated in the docs instead of being implied by a hardcoded string.

**Acceptance**: a token captured before logout returns 401 afterwards; a token captured before a
password change returns 401 afterwards; the guard audit shows the real user id and role.

## 4. Non-goals

- Rewriting the auth base (HS256, bcrypt, AES-GCM, cookie flags) - it is correct.
- A full RBAC matrix with per-project permissions - only the claim and the middleware are in scope;
  the matrix belongs to 016.
- Replacing the recording proxy or the interceptor.
- Re-auditing every SQL statement. The R2 review spot-checked the dangerous paths and found them
  parameterized; a full pass belongs to a later code-audit phase.

## 5. Invariants that must not regress

1. `__Host-virusai_token` stays `HttpOnly`, `SameSite=Strict`, `Secure` on TLS.
2. The file jail keeps rejecting traversal after symlink evaluation.
3. Electron keeps `sandbox`, `contextIsolation`, `nodeIntegration=false` and the `senderFrame` guard.
4. CORS stays a literal allowlist, never `*`.
5. `/api/health` stays public; everything else that mutates state stays authenticated.
6. The existing 304 test files still pass; no test is deleted to make a gate green.

## 6. Definition of done

- Every FR above has a test that fails before the change and passes after; the test names are
  referenced in `tasks.md`.
- `go build ./...`, `go vet ./...`, `go test ./...`, `go test -race` on the touched packages, and
  `npm run check` are green.
- The four blockers (SH-01..SH-04) are demonstrated closed with a control/attack pair recorded in
  `specs/017-security-hardening/evidence/`.
- `SECURITY.md` and `README.md` describe what the code actually does; no claim remains that the code
  does not satisfy.
- `REVIEW-TRIAGE.md` is updated if any verdict changes during implementation.

## 7. Open decisions (owner)

| # | Decision | Recommendation |
|---|---|---|
| D1 | Keep a public demo mode at all? | Keep it as a separate dev-only entry, never an env var in a production build |
| D2 | RBAC depth now | Ship the `role` claim and middleware; document a single role until 016 adds the matrix |
| D3 | Metrics/docs exposure | Require auth for `/api/docs` and `/api/openapi.yaml`; bind `/metrics` to loopback or require a scrape token when `-addr` is not loopback |
| D4 | Direct (non-proxied) browser mode | Keep it, but behind an explicit operator toggle and the SH-02 validator; default is proxied |
| D5 | TargetGate default for new tasks | Default ON (fail-closed), with an explicit per-task opt-out |
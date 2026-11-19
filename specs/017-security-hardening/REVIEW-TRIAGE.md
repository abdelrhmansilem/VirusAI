# R2 review - independent triage

**Review under test**: `VirusAI_CODE_REVIEW_2026-11-19_R2.md` (2026-11-19)
**Triage date**: 2026-11-19 | **Tree**: HEAD `9cca74e` plus uncommitted spec edits
**Method**: every claim that drives a finding was traced to source and re-read in this session;
claims that are counted (lines, references) were re-measured; build/test claims were re-run where the
environment allowed it, and are marked otherwise.

A claim is only allowed into `spec.md` after it appears here with a verdict.

## 1. Verdict table

| # | Claim | Verdict | Basis |
|---|---|---|---|
| 1 | S1: the JWT is written into the proxied page and the iframe URL and can be read by the target page | **CONFIRMED** | `server/browser_proxy.go:20,33,204,208-212,295` builds `proxyBase` with `token=` inside a `<script>`; `web/src/components/ide/browser-pane.tsx:152-162` appends the token to the iframe src; the iframe at line 383 has `sandbox` without `allow-same-origin`, which does not stop its own scripts from reading `location` or the injected script |
| 2 | S1 impact: full API access for 7 days, including `/api/pty` | **CONFIRMED** | `jwtTTL = 7*24h` (`server/auth.go:28`); `extractToken` accepts the same JWT on every route (`auth.go:246`); `/api/pty` is behind the same middleware (`router.go:26`, `pty_api.go`). CORS does not help: the stolen token is used out-of-browser |
| 3 | S2: the proxy is an SSRF pivot; the host filter misses RFC1918 and does no post-DNS check | **CONFIRMED, wording corrected** | `isBlockedHost` (`browser_proxy.go:342-352`) covers loopback, link-local, unspecified and multicast via `net.IP`, not only four strings - but it does **not** cover `10/8`, `172.16/12`, `192.168/16`, `fc00::/7`, and it validates the hostname string, never the resolved IP. `InsecureSkipVerify: true` at line 113 |
| 4 | S2 impact: the embedded browser bypasses the fail-closed scope gate | **CONFIRMED, stronger than stated** | `isProxied` is only true when `proxied=1` (`browser_proxy.go:105`); the UI passes it conditionally (`browser-pane.tsx:162`). Default web-mode browsing fetches directly, so the recording proxy and its 403 gate never run. `SECURITY.md:16-22` and `README.md:94,225` claim all egress passes the proxy |
| 5 | S2: `intercept` already has a stronger validator that is unused here | **CONFIRMED** | `intercept/target_exempt.go:13-59` enumerates metadata addresses; `voidsExemption` (line 173-179) rejects `IsPrivate` too. The browser proxy imports none of it |
| 6 | S3: `update_custom_tool` can re-enable a disabled executable tool | **CONFIRMED** | `toDBTool` defaults `enabled=true` (`platform_tools.go:192-200`); `toolUpdateCustomTool` calls it and writes `Enabled` (`platform_tools.go:242-268`); `db.UpdateCustomTool` writes `enabled=$5` (`db/tools.go`). No check against the stored row |
| 7 | S3: the model can change `kind` to `command`/`script` | **CONFIRMED** | Same handler: `a.Kind` is validated only against the allowed set, never against `existing.Kind` |
| 8 | S4: a `NEXT_PUBLIC_MOCK` auth bypass exists in the web gate | **CONFIRMED, severity adjusted** | `web/src/proxy.ts:10` returns `NextResponse.next()`; `web/src/lib/auth.ts:18` returns `mock-demo`; `core.ts:11` routes every API call to the mock handler. This is a build-time demo switch, not a remote bypass: it only applies when the production build sets `NEXT_PUBLIC_MOCK=1`. Rated High as release hygiene, not Critical |
| 9 | S4: ~6,727 lines of mock ship in the production bundle | **PARTLY CONFIRMED** | Line counts re-measured: `data.ts` 4,137 + `handler.ts` 2,400 = **6,537** (review said 6,724). Whether the mock tree is tree-shaken out of the production build was **not** verified; `core.ts` imports it statically, so it is at risk. Tracked as a check in T12/T13 |
| 10 | S5: `?token=` is accepted on every route | **CONFIRMED** | `server/auth.go:238-248` falls back to `r.URL.Query().Get("token")` with no path restriction |
| 11 | S6: logout only clears the cookie; the token stays valid | **CONFIRMED** | `authLogout` (`auth.go:291-316`) sets `MaxAge:-1` only. No `jti`, no version, no denylist |
| 12 | S6: password change revokes tokens | **CONFIRMED (review understated)** | `authChangePassword` calls `rotateJWTKey()` and reissues a cookie (`auth.go:486-513`). The `SECURITY.md` claim holds for password change; the gap is logout |
| 13 | S6: identity is fake (`sub="VirusAI"`, `role="operator"`) | **CONFIRMED** | `signJWT` (`auth.go:170-177`); `/api/auth/me` (`auth.go:326-336`) returns literals |
| 14 | S7: docs promise fail-closed per-task scope; TargetGate is opt-in | **CONFIRMED as a docs/behaviour mismatch** | TargetGate is a conversation flag (`conversations.go:82`, `564-566`); `SECURITY.md:16-22` and `README.md:94` describe an unconditional gate. The sharper defect is #4 (the browser skips the gate entirely) |
| 15 | S8: the PTY Origin check is weak | **CONFIRMED** | `pty_api.go:38-53` accepts an empty Origin, any `file://`, and any `localhost`/`127.0.0.1` port |
| 16 | Low: `/metrics` and `/api/docs` are unauthenticated | **CONFIRMED** | `requireAuth` whitelists `/metrics`, `/api/metrics`, `/api/docs`, `/api/openapi.yaml` (`auth.go:339-362`) |
| 17 | Low: key files are 0644 on disk | **REFUTED** | `loadOrCreateJWTKey` creates the directory `0700` and the file `0600` (`auth.go:79-105,141`); `writeNewJWTKey` is 0600. On Windows the POSIX bits shown by a stat are synthesized; the real control is the NTFS ACL on `%APPDATA%\VirusAI`. Not a finding as written |
| 18 | Low: old review says delete `proxy.ts` and restore `middleware.ts` | **REFUTED (harmful if applied)** | `web/package.json` pins `next ^16.4.6`. Next.js 16 renames the middleware convention to `proxy.ts`; the file also exports `middleware` for compatibility. Deleting it would remove the auth gate. The old review must be marked superseded |
| 19 | Low: old review claims ARTEX is 100% clean | **REFUTED** | 41 references in `CHANGELOG.md`, 24 under `specs/`, `sidequestion/README.md` titled `# ARTEX /btw`, plus `/private/tmp/artex-*` paths in `sidequestion/CONTEXT_BUDGET.md` |
| 20 | Low: 27 ARTEX references under `specs/` | **CORRECTED** | Re-measured: 24 (recursive over `specs/**/*.md`) |
| 21 | Low: `npm run check` is red (329 errors) | **NOT REPRODUCED** | The run was started and exceeded a 240 s budget in this session; CI does run `npm run check` (`.github/workflows/ci.yml:77`). Keep as an open check, not a fact |
| 22 | Base claims: `go build` clean, 304 test files, no SQL injection in the audited queries | **NOT RE-VERIFIED HERE** | Reported by the reviewer; the DB layer spot-checks in this session showed parameterized statements (`db/tools.go`, `target_pins.go`). A full pass belongs to a later audit phase |

## 2. What the review got right and matters most

1. The S1 chain is real and is the single highest-risk defect in the tree: a browsed page inherits a
   7-day API credential. It defeats the HttpOnly cookie design completely.
2. The S2 finding is worse than "missing CIDR checks": the default browser path does not use the
   proxy at all, so the promise in `SECURITY.md` is false for the most-used surface.
3. The S3 bypass is a clean privilege escalation from "model" to "operator-approved execution".
4. The review correctly identified the strong parts of the base (HS256 lock, bcrypt, AES-GCM + AAD,
   symlink-walking jail, Electron isolation, literal CORS) and did not propose rewriting them.

## 3. What this triage changes

- S4 is downgraded from Critical to High and re-scoped to "demo mode must not be selectable in a
  production artifact". The bundle question is a task, not a finding.
- The key-permission item is dropped. Replaced by a documentation note: on Windows, protect the data
  directory with an ACL; the code already writes 0600 where the platform honours it.
- The old review's `proxy.ts` advice is explicitly marked harmful; SH-10 now includes that warning.
- The mock line count and the ARTEX spec count are corrected.
- S6 is narrowed: password change already revokes; only logout does not.

## 4. Not verified, and why

- `npm run check` result: killed at 240 s. Not evidence either way.
- Production bundle contents: needs a build and a chunk scan (T13).
- Full SQL surface: not re-audited; only the paths named in the review were spot-checked.
- Windows ACL on `jwt.key` / `secret.key`: not inspected. If the owner wants this closed, capture
  `icacls` output in the evidence folder and decide the expected principals.
- `WebLandingPage` (nested repository): out of scope for this triage, as the review itself noted.

## 5. Rule going forward

A finding enters `spec.md` only with a `CONFIRMED` line here and a `file:line` basis. A claim that
cannot be reproduced stays in this file as `NOT VERIFIED` and does not become a requirement.
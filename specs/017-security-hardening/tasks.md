# Phase 017 - Task graph

**Status**: planning only. Nothing below is authorised until the owner says go.
**Rule**: one commit per task, tests in the same commit; a task is done only when its acceptance test
is green and its evidence file exists.

## Task table

| ID | Finding | Task | Depends | Owner | Evidence |
|---|---|---|---|---|---|
| T01 | SH-02 | Build the shared target validator: scheme allowlist, `ValidateExemptionHost`, `IsPrivate`, metadata set, resolved-IP list | - | `webapp-security` | table test + fake-resolver test |
| T02 | SH-02 | Add `net.Dialer.Control` IP check and a redirect policy that re-validates every hop | T01 | `webapp-security` | dial-hook test + redirect test |
| T03 | SH-02 | Remove `InsecureSkipVerify`; load the proxy CA into `RootCAs` for `proxied=1`; add reason codes | T02 | `webapp-security` | self-signed live test |
| T04 | SH-02 | Make `proxied=1` the default; add the per-task direct toggle and its warning label | T03 | `webapp-security` + UI | browser pane regression |
| T05 | SH-01 | Proxy session store: mint, hash, lookup, expire, idle timeout, revoke, task/pane binding | T04 | `webapp-security` | unit suite |
| T06 | SH-01 | `POST /api/browser/session`, `.../rotate`, `.../revoke`; restrict `ps` to proxy-view | T05 | `webapp-security` | route tests |
| T07 | SH-01 | Rewrite the injected interceptor and iframe src to use `ps` only; remove every JWT occurrence | T06 | `webapp-security` | HTML/script scan test |
| T08 | SH-01 | Add `Referrer-Policy`, `nosniff`, CSP sandbox on proxied HTML | T07 | `webapp-security` | header test |
| T09 | SH-03 | Make `update_custom_tool` preserve the stored `enabled` and reject enable/kind escalation | - | `webapp-security` | handler tests |
| T10 | SH-03 | Audit `tool.enable`; add the `db` update variant that cannot receive a model-supplied `Enabled` | T09 | `webapp-security` | audit row test |
| T11 | SH-03 | Route `http` custom tools through the SH-02 validator | T01, T09 | `webapp-security` | execution test |
| T12 | SH-04 | Remove the mock branch from `proxy.ts`, `auth.ts`, `core.ts`; add `dev:mock` alias entry | - | `webapp-security` | dev-mock smoke test |
| T13 | SH-04 | CI marker scan of `.next/static`; fail on mock reachability | T12 | `builder` | CI step log |
| T14 | SH-05 | `extractToken(allowQuery)` + streaming-route allowlist | - | `webapp-security` | 401/200 route tests |
| T15 | SH-05 | One-time stream ticket; redact `token` from logs and recorded traffic | T14 | `webapp-security` | replay test + log assertion |
| T16 | SH-06 | `jti` + `token_version`; bump on logout and password change; verify in middleware | - | `webapp-security` | logout-reuse test |
| T17 | SH-06 | `sub` = user id, `role` claim, `/api/auth/me` from claims | T16 | `webapp-security` | claim test |
| T18 | SH-08 | Exact PTY origin allowlist from config; desktop signed header; reject empty Origin otherwise | T14 | `webapp-security` | origin matrix test |
| T19 | SH-08 | PTY ticket in the WS query | T15, T18 | `webapp-security` | no-ticket 401 test |
| T20 | SH-09 | Auth or loopback-bind `/metrics`; auth for `/api/docs` and `/api/openapi.yaml` | - | `webapp-security` | exposure matrix test |
| T21 | SH-07 | Default `target_gate=true`, explicit audited waiver, docs corrected | T04 | `webapp-security` | default test + doc diff |
| T22 | SH-10 | Move superseded reviews; add the "do not apply proxy.ts advice" header | - | `scribe` | file paths |
| T23 | SH-11 | CHANGELOG rewrite, ARTEX archive, sidequestion retitle, spec refs | - | `scribe` | grep count = 0 |
| T24 | SH-12 | Binaries out, `.gitignore`, version alignment | - | `builder` | `git status`, version table |
| T25 | SH-13 | `govulncheck` CI, Dependabot, `biome check` green | T12 | `builder` | CI run |
| T26 | all | Adversarial pass: `critic` tries to disprove each closed blocker from a clean context | T01-T21 | `critic` | critique file per blocker |
| T27 | all | Independent replay: `validator` replays the control/attack pairs | T26 | `validator` | verdict file |
| T28 | all | QA gate before the phase closes | T27 | `qa` | sign-off |

## Suggested parallel lanes

- Lane A (browser, sequential): T01 -> T02 -> T03 -> T04 -> T05 -> T06 -> T07 -> T08.
- Lane B (tools, independent): T09 -> T10 -> T11 (T11 waits on T01).
- Lane C (web/CI, independent): T12 -> T13 -> T25.
- Lane D (auth/local, after T14): T14 -> T15/T16 -> T17/T18 -> T19 -> T20.
- Lane E (docs/hygiene, anytime): T22, T23, T24.

## Gate rules

- G0 scope: this phase touches only the files in `plan.md` section 9. A new file outside that list
  must be added to the plan before it is touched.
- G2 evidence: no blocker is marked closed without the control/attack pair in `evidence/`.
- G3 adversarial: `critic` must attack each blocker; the discoverer cannot sign it off.
- G4 replay: `validator` replays from a clean process; a replay that differs from the report blocks.
- G5 ship: `qa` checks the doc claims against the code; a doc that overstates coverage blocks.
# VirusAI — Comprehensive Code Review

---
owner: chief
created: 2026-11-19
source_ref: 4258d9b76395577176e321ffb66ec82ef8ccbe81
review_type: source-only (no target execution — no OS-enforced sandbox on this host)
qa_gate: G5 green — ship (07-report/QA.md, 0 blockers)
---

> **Scope of this report.** A source-grounded review of the whole VirusAI repository at the pinned
> commit `4258d9b` (clean worktree): architecture, module/file structure, and security. Every claim
> cites `file:line` at that commit. No builds, tests, fuzzers, or runtime probes were run. Where a
> decisive fact needs execution, the item is `needs_validation` with **no severity** — this is a
> coverage-and-risk review, not a vulnerability-submission package.

## 1. Executive summary

VirusAI is a multi-language offensive-security workspace: a **Go 1.26 engine** (~1,150 source files)
serving a REST/SSE/WebSocket API on :8790, an intercepting **MITM proxy** on :8791, and a supervised
embedded **PostgreSQL** on :8792; an **Electron 45 desktop shell** (TypeScript) and a **Next.js 16 /
React 19 web SPA**; plus a native disposable-identity engine, an autonomous LLM agent with tool
execution, and a bundled skills library.

**Verdict on the code:** the codebase is materially hardened and well-structured for a project of
its size. Authentication, cryptography, secret storage, CORS, Electron isolation, and the workspace
jail were re-derived and found sound at source. The prior 18-Nov review's claims were mostly either
already resolved or, in two notable cases, **inverted** — its recommendation to delete
`web/src/proxy.ts` would have removed the only auth gate.

**Verdict on risk:** no finding is *confirmed*, because confirming impact requires runtime and this
engagement could not execute the target. The review surfaced **9 `needs_validation` items** — claims
whose source path is proven but whose consequence is blocked on execution or an owner decision. The
three highest-impact are: the Security-Browser proxy-view combining an SSRF-prone host filter with
framing/CSP removal (C-01/U-01); the scope/target/approval safety gates being off or inert on a
fresh install despite documentation promising fail-closed containment (C-02/U-02); and custom
executable tools bypassing the guard/approval chain (C-04/U-04). Two candidates were disproven
(U-03, U-09) and eight were rejected at consolidation.

| Metric | Value |
|---|---|
| Raw candidates → canonical → validator units | 37 → 18 → 11 |
| Confirmed | **0** |
| Rejected (disproven) | **2** (U-03, U-09) |
| Needs validation (no severity) | **9** |
| Owner-intent decisions required | 4 (U-02, U-05, U-08, U-10) |
| Replay failures | 0 |

## 2. Architecture & structure review

Detailed maps: `03-recon/STRUCTURE.md`, `05-evidence/ARCHITECTURE.md`.

### 2.1 Process & trust-boundary model
```
[ Browser / Web SPA : web/src ]  ──HTTP/SSE/WS + __Host- cookie──▶  [ Go engine :8790 ]
[ Electron main/preload : desktop ] ──contextBridge IPC──▶ [ engine ]        │
                                                                            ├──▶ [ MITM proxy :8791 ] ──▶ target hosts
[ autonomous agent : agent/ ] ──tool calls──▶ [ guard/ + intercept/ ]        ├──▶ [ PostgreSQL :8792 ]
                                                     │                       └──▶ host command exec (customtool)
                                          approval / target pins / scope
```
- **Entry points (untrusted input):** API route table `server/router.go:24`; auth `server/auth.go:414,552`;
  WebSocket PTY `server/pty_api.go:96`; proxy-view `server/router.go:116` → `server/browser_proxy.go:19`;
  custom-tool exec `server/customtool.go:442-586`; Electron IPC `desktop/src/main/index.ts:253`;
  web auth gate `web/src/proxy.ts:8`.
- **Privileged sinks:** host command/Python exec, arbitrary server-side egress, workspace file
  read/write, MITM traffic capture, DB management, agent tool installation.

### 2.2 Stack & size
- Go module `github.com/abdelrhmansilem/virusai`; deps: golang-jwt v5.3.1, gorilla/websocket,
  go-mitmproxy v1.9.2, pgx/v5, norma (WebFetch), conpty.
- Web: Next.js 16.4.6 / React 19.2.7 / TypeScript 5.9.3, App Router. Mobile/desktop parity via
  shared embedded static bundle.
- Desktop: Electron 45.3.3, electron-updater, `contextIsolation:true`, `nodeIntegration:false`,
  `sandbox:true` per browser pane.

### 2.3 Structural assessment
- **Strengths:** clean subsystem separation (auth/proxy/intercept/agent/db); `server/` and `db/`
  split with ~half of files being tests; fail-closed error handling; secret scrubbing before child
  process spawn; loopback defaults in source/dev configs; literal CORS allowlist (no wildcard).
- **Weakness (architectural):** the desktop Security Browser isolates hostile content in a
  preload-free, sandboxed `WebContentsView`; the **web** path does not mirror this — the proxy-view
  fetches arbitrary target HTML server-side and returns it from the engine's own authenticated
  origin with the target's framing/CSP headers stripped (`browser_proxy.go:171-189`). This is the
  root of U-01/C-01.
- **Documentation drift:** `SECURITY.md:16-18` and `docs/SECURITY-MODEL.md:7-19` promise a
  fail-closed scope gate, while `guard/guard.go:1-7` records that the RoE authorization-scope
  mechanism was removed and the gate is off by default — false assurance (U-02).

## 3. Findings summary

No item below is a confirmed vulnerability. Severity column is intentionally empty for all rows.

| Unit | Origin | Title | Verdict | Severity |
|---|---|---|---|---|
| U-01 | C-01 (A-01+PG-02+SE-01) | Proxy-view: SSRF string deny-list + framing/CSP strip | needs_validation | — |
| U-02 | C-02 (PG-01+SE-02/04+AG-03+SP-02) | Scope/target/approval gates off or inert by default | needs_validation (owner intent) | — |
| U-03 | C-03 (A-02) | MITM proxy all-interface / no transport auth | **rejected** | — |
| U-04 | C-04 (AG-01/02+PG-03/04) | Custom/executable tools bypass guard + approval | needs_validation | — |
| U-05 | C-05 (AG-05, rescoped) | Auto agent can self-authorize an MCP server (two-write chain) | needs_validation (owner intent) | — |
| U-06 | C-06 (+C-07+C-14) | Long-lived JWT/setup token in URLs; no logout revocation; postMessage fold | needs_validation | — |
| U-07 | C-08 (AU-02) | Per-IP-only login throttle, no per-account lockout | needs_validation | — |
| U-08 | C-09 (SE-03) | MCP SSE client trusts server-supplied endpoint | needs_validation (owner intent) | — |
| U-09 | C-11/12/13 | Desktop nav / jail / symlink cluster | **rejected** | — |
| U-10 | C-17 (AG-04) | Untrusted-content steering mitigated only at model layer | needs_validation (owner intent) | — |
| U-11 | C-18 (PG-06) | DNS rebinding / TOCTOU in gate-on target covers | needs_validation | — |

### 3.1 The priority items

**U-01 — Proxy-view SSRF + trust-boundary collapse (needs_validation).**
`GET /api/browser/proxy-view` (`server/router.go:116` → `server/browser_proxy.go:19`) fetches an
attacker-influenced URL into the engine's own origin. `isBlockedHost` (`browser_proxy.go:342-352`) is
a hostname-string deny-list: it omits RFC1918/IPv6-ULA/metadata ranges, never checks the resolved IP
at dial (CNAME/DNS-rebinding bypass), does not canonicalize decimal/hex/octal IP forms, reuses the
weak check on every redirect (`:125-133`), and pairs with `InsecureSkipVerify:true` (`:113`). The
handler also strips the target's CSP/X-Frame-Options (`:171-189`) and embeds the session JWT in the
page (`:201-212`). *The critic killed the "origin collapse" leg* — the pane iframe has no
`allow-same-origin` (`web/src/components/ide/browser-pane.tsx:372`), so target script cannot reach
the ambient cookie. The surviving risk is server-side SSRF to internal/metadata hosts plus JWT text
disclosure (folded into U-06). **Verify:** request a private-literal / metadata-resolving URL and
observe response bytes; confirm iframe sandbox in a browser. **Fix:** reject private/link-local/
metadata addresses post-resolution; serve proxied content from a distinct cookie-less origin; stop
embedding the JWT; make proxied mode the only mode.

**U-02 — Safety gates off/inert by default (needs_validation, owner decision).**
`server/server.go:1284` makes `TargetGate` opt-in (null = off); `server/manager.go:1015,1024` flows
no-gate tasks to an early allow. `intercept/target_gate.go:98-101` fails open on nil scope; the judge
and exfil rules are off (`intercept/intercept.go:456`, `db/db.go:648-653`); the MITM gate is only
wired when capture is on (`server/manager.go:492-502,534`). Docs promise fail-closed. **Owner
decision:** is fail-open default-autonomy the intended contract for an offensive-automation
platform, or is the documentation wrong? **Fix:** default-on / fail-closed, or correct the docs.
No severity assigned pending that ruling.

**U-04 — Custom/executable tools bypass guard + approval (needs_validation).**
`create_custom_tool` forces command/script tools disabled for human review
(`server/platform_tools.go:227-237`), but `update_custom_tool` rewrites `enabled`/`kind`/`exec` from
model input with no re-check (`:242-267` → `db/tools.go:181-198`). The resulting key is outside
`defaultEnabledTools` (`intercept/intercept.go:253-257`), so no intercept rule or judge fires, and
the command/Python executes via `server/customtool.go:462/495`. The `script` kind has no rendered-
body gate at all. **Verify:** re-enable a tool via update and confirm it becomes callable; determine
whether untrusted tool output can steer the model (confabulation not assumed). **Fix:** re-disable on
update; gate the rendered executable body; add these tools to the approval allowlist.

### 3.2 Owner-intent decisions (no severity)

- **U-05:** can the auto agent write a visible skill's `mcps:` field to self-authorize a freshly
  created MCP server (`server/platform_tools.go:366-397`, `assembly.go:80,88`, `db/config.go:1118-1125`)?
  The direct "create→callable" path was killed (AgentVisible default-hide); only the two-write chain remains.
- **U-08:** is MCP configuration a trust boundary? The SSE client accepts a server-supplied `messageURL`
  and replays bearer headers with no same-host check (`mcphttp/client.go:194-220,544-553`). Token
  theft is self-impact; only the internal SSRF pivot is incremental.
- **U-10:** is prompt-injection steering in scope or accepted LLM risk? All cited controls are
  advisory/model-layer (`untrusted_boundary.go:8-18`, `untrusted_prompt.go:11-36`,
  `ask_operator.go:122-157`, `guard.go:273-287`); no deterministic sink-level backstop found. No
  injection→tool-call chain was proven — confabulation is excluded.

### 3.3 Other needs_validation items
- **U-06:** JWT accepted from `?token=` (`server/auth.go:246`) and appended to SSE/proxy-view URLs
  (`web/src/lib/api/core.ts:93`, `browser-pane.tsx:151-163`); logout clears only cookies (`:293-316`),
  so a captured token is valid for the 7-day TTL. Same-origin log/history exposure, not cross-origin.
- **U-07:** per-IP throttle with no per-account lockout (`server/login_limit.go`) — explicitly
  justified in source to avoid attacker-driven admin lockout (`auth.go:562-563`); XFF spoofing
  blocked without a trusted proxy. Distributed guessing against one admin identity needs runtime proof.
- **U-11:** gate-**on** DNS rebinding — `coverDerived`/`coverNameOnly` dial by hostname and re-resolve
  at connect (`intercept/target_dial.go:103-107`), so the connected IP can differ from the checked one.

### 3.4 Disproven / rejected (with mechanism)
- **U-03:** all shipped defaults are loopback (`cmd/virusai/main.go:47`, `docker-compose.yml:45-47`,
  `.env.example:3-5`); all-interface bind is Docker-internal/bench-host-mode only; the MITM gate
  fails closed for no-task requests (`traffic/scope_gate_test.go:63-90`). Residual exposure needs two
  operator choices = self-impact.
- **U-09:** all three desktop prerequisites are absent at the pin — no lower-trust `initialUrl`, no
  renderer XSS (only compile-time `dangerouslySetInnerHTML` constants), no symlink primitive (no
  production `os.Symlink`; archive unpacker skips symlinks). Sinks are real but need a precondition
  the source does not supply — hardening notes, not a chain.

## 4. What was verified sound (credit to the code)

Re-derived at source; these are **not** findings: 128-bit one-time setup token with constant-time
compare, spent-on-use and `ON CONFLICT DO NOTHING`; bcrypt cost 10 with password policy; HS256 JWT
with HMAC-only method check (blocks `alg:none` / RS256→HS256 confusion) and 256-bit crypto-random
key, 0600/0700 storage, rotation on password change; correct `__Host-`/Secure/`SameSite=Strict`/Path
cookies; per-IP limiter with exponential backoff, trusted-proxy-aware XFF, all auth routes covered;
literal CORS allowlist; nosniff/X-Frame-Options/HSTS; AES-256-GCM `enc:v1:` secret storage with random
nonces, AAD column binding and fail-closed key handling (`db/secrets.go`); gitignored/untracked key
files; fail-closed DB errors; full `requireAuth` coverage; `http.ServeMux` path canonicalization
defeating a suspected auth-exemption bypass; Electron `sandbox:true`/`contextIsolation:true`/no
preload on browser panes; CSP `unsafe-eval` dev-gated; workspace-jail traversal checks in the Go
layer (`wsResolve`/`skillRelPath`).

## 5. Prior-review triage

`VirusAI_Code_Review.md` (18-Nov) was treated as a lead list only. Of 23 claims
(`03-recon/PRIOR-REVIEW-TRIAGE.md`): **17 re-derived-confirmed** (fixes already present at the pin),
**2 already-resolved**, **2 inverted**, **1 open**, **1 not-applicable**. The two inversions matter:
1. It recommended deleting `web/src/proxy.ts` and creating `middleware.ts`. Installed Next **16.4.6**
   docs confirm `proxy.ts` is the active auth-gate convention since v16; deleting it would remove the
   only gate. **Do not apply.**
2. It claimed documentation was "100% ARTEX-clean"; 13 files still carry ARTEX references at the pin.

## 6. Coverage limits (what was NOT tested)

- **No runtime behavior** — no target build/test/fuzz/probe (no OS sandbox). All 9 needs_validation
  items are impact-blocked on this fact; each carries a safe verification plan in its U-*.json.
- **No dependency CVE/SCA scan** — Electron 45, electron-updater, golang-jwt v5.3.1, Next 16.4.6
  (snyk/trivy out of scope).
- **Third-party `norma` WebFetch client** — scheme restriction and IP pinning are out of repo.
- **Deployed-host facts** — file modes, volume mounts, Docker/TLS trust, network exposure.
- **WebLandingPage** — separate gitignored nested repo (HEAD `18850d8`), outside the `4258d9b` pin.
- **Excluded** per scope: `pgsql/`, `node_modules/`, build caches, `*.exe`, `.github/` CI workflows.

## 7. Methodology & artifacts

Pipeline: brief → scope → plan (15 tasks) → recon → 9 parallel deep reviewers → consolidation
(37 raw → 18 canonical) → 2 critic agents (18 disproof files + re-scope map) → 2 fresh validators
(11 verdict JSONs) → QA ship gate → scribe closeout. Finder never validated; critic and validator
were distinct from discovery. Full trail in the engagement folder: `00-brief.md`, `01-scope.md`,
`02-plan.md`, `TASKS.md`, `03-recon/`, `05-evidence/`, `06-validation/`, `07-report/QA.md`,
`RUN-LOG.md`, `DECISIONS.md`, `_knowledge/`.

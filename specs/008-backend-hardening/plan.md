# Technical plan — phase 008: backend hardening (implementation plan)

---
owner: planner
created: 2026-11-17
updated: 2026-11-17
status: draft
---

Read with `spec.md` (source of truth). Every statement about existing code below was read on disk
at HEAD `6af8c52` on 2026-11-17, not remembered. This is a correctness/hardening plan, not a
finding: it closes three still-open `needs_validation` verdicts and records retained notes.

## 1. Objective and scope lock

Close the three open backend-review items that remain at HEAD, in this order of execution risk:
FR-C (notify target guard) → FR-B (adopted cluster lifecycle) → FR-A (per-task proxy attribution)
→ FR-D (documentation register). No new finding is asserted, no rating value is assigned, and no
gate is invented. Every task traces to one of:

| Open ID | Short name | Where it is closed |
|---|---|---|
| `VAI-R6-01` | notify guard checks proxy, not target | FR-C |
| `VAI-DB-03` | adopted cluster left without lifecycle owner | FR-B |
| `VAI-SRV-01` | proxy scope keyed on one global active task | FR-A |

`VAI-SRV-02` (JWT revocation) is **fixed at HEAD** (`rotateJWTKey()`); only its residual logout
observation is retained in FR-D. `VAI-DB-03` is **not** double-counted with `VAI-R6-04`; the latter
stays in the FR-D register.

Out of scope for this plan: running builds/tests (read-only here), editing any `.go`, `web/**`,
`desktop/**`, earlier phases' plan/tasks files, `.specify/**`, and `03-recon/`, `05-evidence/`,
`06-validation/`, `07-report/`. The live instance on `8790/8791/8792` is never touched.

## 2. Coverage matrix — ordered by expected value

Statuses are grounded: `covered-existing` means an on-disk test already proves that cell;
`planned` means a task below owns it; `needs-decision` means the plan permits two outcomes and the
builder must record which was taken; `out-of-scope` is an explicit non-goal.

| # | Surface × class | Owner | Status | Why this value / cell |
|---|---|---|---|---|
| 1 | Agent egress → scope gate: cross-task attribution (FR-A) | builder (T-06/T-07/T-08/T-09) | planned | Highest value: two concurrent tasks are still judged against one active task; this is the P1 correctness gap. |
| 2 | Proxy gate loader: missing/stale task hint (FR-A) | builder (T-08) | planned | Fail-closed promise is currently defeated by the `ActiveTask()` fallback at `server/manager.go:504-506`. |
| 3 | Task hint read + strip at `scopeGate.Requestheaders` (FR-A) | existing (`traffic/scope_gate.go:84-93`) | covered-existing | Read/strip already implemented; `TestScopeGateWithTaskHint` asserts the strip. Reuse, do not rewrite. |
| 4 | Notify transport: target-vs-proxy SSRF (FR-C) | builder (T-01/T-02) | planned | Self-contained, lowest execution risk; do first so the line moves early. |
| 5 | Adopted PostgreSQL lifecycle (FR-B) | builder (T-03/T-04) | needs-decision | Two acceptable outcomes; builder must name one and record it. |
| 6 | Fresh (non-adopted) cluster stop path | existing (`pgkit/pgkit.go:138-149`) | covered-existing | Must not regress; control path for T-04. |
| 7 | Rejected-candidate register / non-goal markers (FR-D) | builder (T-10) | planned | Prevents a later phase reopening disposed items; no gate attached. |
| 8 | JWT logout residual note (FR-D) | planner (pre-populated here) + builder T-10 | covered-existing | Revocation already fixed at HEAD; note only. |
| 9 | Live 8790/8791/8792 / `web/**` / `desktop/**` | — | out-of-scope | Owned elsewhere; never part of this phase. |

## 3. Concrete code changes

### FR-C — notify delivery validates the target, not the proxy (`VAI-R6-01`)

**Primary change (C1, preferred — smallest).** In `notify/http.go`, symbol `notifyTransport`
(lines 98-109): after `clone := t.Clone()`, set `clone.Proxy = nil` with a comment stating that the
dial-time `blockInternalDial` guard must see the **resolved delivery target**, and that with a
non-nil `Proxy` the `Control` hook receives the proxy address instead. This matches the existing
stated intent at `notify/http.go:111-117` ("IM pushes go direct", deliberately not the global
egress proxy). `httpClient` (line 125) keeps the same transport; no other channel changes.

**Alternative (C2), use only if C1 is rejected for an operational need to honour a system proxy.**
Keep the proxy but guard the resolved target *after* proxy selection: add a resolution step in
`doJSON`/transport construction that resolves the target hostname with `net.DefaultResolver`,
runs each returned IP through `isBlockedDialIP` (line 58), and refuses before any dial; never
treat the `Control` hook's address as the target. Do **not** add a "localhost proxy exemption" to
the target allowlist (`spec.md` Edge Cases). C2 is larger and must also handle DNS rebinding at
dial time; record the choice in `verify/FR-C.md`.

- Fail-closed: with C1, `HTTP_PROXY`/`HTTPS_PROXY` are ignored by this transport, so an attacker
  who sets those variables cannot move the guard's view off the target. Link-local/metadata
  targets are still refused by `blockInternalDial`.
- No-body guarantee: refusal happens at dial time, before `doJSON` reads a response, so no
  `snippet(raw)` can reach `notification_deliveries.last_error` (the write path described at
  `notify/http.go:28-30,187-209`).

### FR-B — adopted cluster lifecycle (`VAI-DB-03`)

**Site:** `pgkit/pgkit.go`, symbol `(*Cluster).Stop` (lines 135-149), guarded by `c.adopted`
(line 139); supporting symbols `(*Cluster).Adopted` (line 130), `(*Cluster).port` (lines 251-265,
reads the adopted port from `postmaster.pid`), and the deferred caller
`cmd/virusai/main.go:102-106`.

Two acceptable outcomes — builder must pick one and record the pick in
`verify/FR-B-decision.md`:

- **B1 — stop adopted cluster on exit.** Remove the `c.adopted` early return in `Stop()`, so the
  existing `pg_ctl -D <DataDir> -m fast -w stop` runs for adopted clusters too. Use `c.port()`
  (not `c.cfg.Port`) when asserting the listener is gone, because an adopted cluster may listen
  on the port recorded in `postmaster.pid`. Keep `Adopted()` for the log line at
  `cmd/virusai/main.go:108-112`. Do not change `Start()`'s adopt-vs-init decision at
  lines 98-107. Control path (fresh cluster) must still stop.
- **B2 — name the external supervisor.** Keep the no-op, but explicitly document, by name, the
  owner responsible for stopping adopted clusters (both in the `pgkit` package doc at
  lines 1-14 and in the FR-B section of `verify/FR-B-decision.md`), and explain how the
  `adopted → stopped` contract is honoured by that owner. An unnamed "some other process" is
  **not** an acceptable outcome.

In either outcome, update the `Stop()` doc comment (lines 135-137) so no lower-level comment
overrides the `adopted → stopped` contract from the spec.

### FR-A — per-task attribution on the real proxy egress path (`VAI-SRV-01`)

The header plumbing exists but is never populated in production. Fix it at the single choke point
that **all captured egress already traverses**, without depending on per-tool header support:

1. **Marker carries the task ID** — `egress/pace.go`, `MarkProxyURL` (lines 22-31) and the
   `PaceUser`/`IsPaceMarker` helpers (lines 19-46). Extend the existing userinfo so one marker
   carries both pacing and attribution, e.g. `http://virusai-pace:<taskID>@<proxy>`. Keep
   `IsPaceMarker` matching on the user (`virusai-pace`) so pacing is unchanged; add
   `egress.TaskIDFromProxyAuthorization(string) string` returning the password field. No new
   header is trusted from a client: the marker is written only by production wiring below.
2. **Agent wiring stamps the marker** —
   - `agent/worker.go`: `proxyEnv(proxyAddr, caCert string)` (lines 230-253) gains a `taskID`
     parameter and calls `egress.MarkProxyURL(proxyAddr, taskID)` where it currently calls
     `MarkProxyURL(proxyAddr)` at line 235. Add `taskID` to `(*Worker).SetProxy` (line 209).
     Bash subcommands then send the marker as `Proxy-Authorization` (line 238 env block).
   - `agent/webfetch.go`: `withWebFetch(ctx, tools, proxy, caCert)` (lines 25-31) reads the task
     ID from `intercept.TargetScopeFromContext(ctx)` — already imported and already used at
     line 26; `intercept.TargetScope.TaskID` is set at `server/manager.go:1008` — and passes
     `egress.MarkProxyURL(proxy, taskID)` to `actool.NewWebFetch` when capture is on (`caCert
     != ""`). Norma's Go client sends the userinfo as `Proxy-Authorization`; verify this in T-06.
   - `agent/planner.go` (`SetProxy` line 100), `agent/mainagent.go` (line 76), `agent/chat.go`
     (line 68): update the `SetProxy` signature / call sites that feed `proxyEnv`. The
     chat/session agents at `server/server.go:508,651` have **no task ID** — see Risks; T-06 must
     make an explicit decision (leave un-attributed and fail closed, or assign a named synthetic
     principal) and record it.
   - `server/task_llm.go:752,763,780`: pass `t.ID` (available from the `taskLLMRuntime` built at
     lines 739-742) into the three `SetProxy` calls. This is the production source of the ID.
3. **Proxy injects the header before the gate** — `traffic/pace.go`, `(*sink).Requestheaders`
   (lines 26-41). The sink stays `Addons[0]` (`traffic/traffic.go:265`; `pace_test.go` type-asserts
   it). Extend the sink with a conn-id → taskID `sync.Map` alongside `s.paced`: on `CONNECT`, read
   `egress.TaskIDFromProxyAuthorization` from `Proxy-Authorization` **before** the existing
   `Del` at line 34 and store it under `f.ConnContext.ClientConn.Id`; on non-CONNECT requests,
   `f.Request.Header.Set("X-VirusAI-Task", taskID)` from the stored value. This mirrors the pace
   marker's connection-scoped behaviour exactly, including HTTPS tunnels. Add a unit test in
   `traffic/scope_gate_test.go`/new `traffic/task_attribution_test.go` that drives the real addon
   hook from a marker and asserts the header is present when `scopeGate.Requestheaders` runs.
4. **Strip before forwarding** — no new code: `traffic/scope_gate.go:90-92` already deletes both
   `X-VirusAI-Task` and `X-Task-ID` from `f.Request.Header` immediately after reading the hint,
   before any upstream dial. T-07 asserts this end to end (header at gate, absent after gate).
5. **Fail-closed loader** — `server/manager.go`, the `SetScopeLoaderWithTask` closure
   (lines 499-526). Change the fallback at lines 504-506:
   - no hint (`taskHint == ""`) → deny with reason `no task attribution`;
   - hint present but `m.ResolveTask(taskHint)` returns nil (deleted/renamed/stale task) → deny
     with reason `stale task attribution`;
   - valid hint → evaluate **that** task's scope with `as.ScopeAllowsHost(taskID, host)`; the
     `m.ActiveTask()` fallback is removed from this loader, so opening another task for viewing
     cannot re-scope a running worker.
   Keep the narrow exempt set (lines 531-547) and the existing reason/err discipline. This is what
   makes SC-001/SC-002 hold on real egress rather than in a hand-injected test.

Missing attribution from process-wide internal egress (e.g. `enrich` probes built from
`m.ProxyAddr` at `server/manager.go:588`, plain proxy URL, no marker) will now be denied. T-08 must
resolve this explicitly — either attribute those probes or add a narrowly named exemption — and
record the decision; it must not silently reintroduce the global fallback.

## 4. Control-vs-attack test plan

Every row is a diff, not an assertion. Control and attack differ in exactly one variable.

| FR | Control | Attack | Expected diff / artifact |
|---|---|---|---|
| C | `VIRUSAI_NOTIFY_ALLOW_LOCAL` on (or ordinary in-scope receiver) + `HTTP(S)_PROXY` set → delivery reaches receiver via the existing path. | Same proxy env, target hostname resolving to `169.254.169.254`, escape hatch cleared. | Control delivers; attack refused before any target connection, and no 4xx/5xx body snippet in `last_error`. `verify/FR-C.md`. |
| B | Fresh cluster started by this process → normal quit. | Crash (no clean quit) → relaunch/adopt → normal quit. | Control listener gone (must not regress); attack listener gone on `c.port()` **or** named supervisor documented. `verify/FR-B.md` + decision file. |
| A | Task A egress to A-only host, header stamped by *production* proxy wiring. | Task B egress to the same A-only host while A is active; then a stale/missing hint. | Control ALLOW; attack 403 with A's scope still in force; stale/missing also 403. Forwarded target request carries no `X-VirusAI-Task`. `verify/FR-A.md`. |
| A (re-scope) | Worker A running, header carries A's ID. | Operator opens task B for viewing; worker A emits more egress. | Decision unchanged (still keyed on A), proving no `ActiveTask()` fallback. Same artifact. |
| D | Read FR-D register. | Scan every item for a gate/rating marker. | Each item carries `rejected as finding / retained as hardening note, not a gate`; zero rating values. `verify/FR-D.md`. |

Unit tests remain allowed (and are the primary proof for FR-C/FR-B), but FR-A's acceptance must be
earned from the production wiring tests plus the isolated live run — a test that hand-sets the
header is explicitly insufficient (SC-002).

## 5. Isolated-instance verification recipe (004A/007 pattern)

No build or test was run by the planner. Builders run all live checks on a **second** engine only;
the live `8790/8791/8792` instance and its DSN are never read or written.

```powershell
$env:GOMODCACHE='D:\Temp\gopath\pkg\mod'; $env:GOCACHE='D:\Temp\gocache'
$go = "C:\Program Files\Go\bin\go.exe"
& $go build -o D:\Temp\opencode\virusai-008\virusai.exe ./cmd/virusai
# clear any inherited DSN so the isolated binary cannot touch the live cluster
Remove-Item Env:VIRUSAI_PG_DSN -ErrorAction SilentlyContinue
$env:VIRUSAI_JWT_KEY_DIR='D:\Temp\opencode\virusai-008\keys'
Start-Process D:\Temp\opencode\virusai-008\virusai.exe -ArgumentList @(
  '-addr','127.0.0.1:8890','-proxy','127.0.0.1:8891','-pg-port','8892',
  '-data','D:\Temp\opencode\virusai-008\data','-pg-home','D:\Security\VirusHunt\VirusAI\pgsql'
)
# POST /api/auth/init {password, setup_token}; setup token printed to stderr at startup.
```

Mirror `D:\Temp\opencode\virusai-p4a\e2e.ps1` and the recorded 004A run in the engagement
`RUN-LOG.md`/`work/P4A-1-result.md`. Cleanup is **not** `Stop-Process` alone: run
`pg_ctl -D <temp>\data\pg stop -m immediate` after stopping the engine, then assert ports
`8890/8891/8892` are released and the temp dir is removed. Isolation proof to record: the second
binary used only `-data`/`-pg-port`, never a live DSN; a read-only probe of `127.0.0.1:8792`
shows it was never stopped or written to.

**Stop conditions (mandatory on every FR):** stop at the first environmental failure (no CDP, no
binary, proxy/TLS interception, missing port) and hand the operator one copy-pastable command —
do not switch tools hunting a bypass. Never point a test at an external host; all sinks are local
`httptest`/TCP listeners with `NO_PROXY` cleared for the loopback-gate gotcha recorded in the
engagement `HANDOVER.md` (a loopback "health 200 through proxy" can be a direct hit). For FR-B,
kill only the isolated postmaster; if an orphan survives, record the PID and clean it with
`pg_ctl -m immediate`. FR-A stops after the allow/deny matrix plus the re-scope check — no
scanning or brute force.

## 6. Task graph

| # | Task | Owner | Input | Output (path) | Done when | Blocked by |
|---|---|---|---|---|---|---|
| T-01 | FR-C code + unit proof | builder | `notify/http.go`, `notify/ssrf_test.go`, `notify/http_test.go` | those same files | `notifyTransport.Proxy == nil` (C1) or resolved-target guard (C2) in place; link-local target refused, no body in error; `go test ./notify` green | — |
| T-02 | FR-C verify | builder | T-01 + `p4a-verify.ps1` pattern | `specs/008-backend-hardening/verify/FR-C.md` | control/attack diff recorded with exact commands and isolated ports | T-01 |
| T-03 | FR-B decision + code | builder | `pgkit/pgkit.go`, `cmd/virusai/main.go`, `spec.md` FR-B | those files + `verify/FR-B-decision.md` | B1 or B2 chosen by name; `adopted → stopped` contract not overridden by comment; fresh-stop control intact | — |
| T-04 | FR-B verify | builder | T-03 + isolated recipe | `verify/FR-B.md` | crash → adopt → normal quit leaves no orphan on `c.port()` or named supervisor stops it; live 8792 untouched | T-03 |
| T-05 | FR-A marker | builder | `egress/pace.go`, `agent/proxyenv_test.go` | those files | one userinfo carries pace + task ID; env tests green; capture-off path unchanged | — |
| T-06 | FR-A agent wiring | builder | `agent/{worker,webfetch,planner,mainagent,chat}.go`, `server/{task_llm,server}.go`, T-05 | those files | production functions stamp the marker from `t.ID`/context scope; chat/no-task decision recorded; `go build` clean | T-05 |
| T-07 | FR-A proxy injection + strip proof | builder | `traffic/pace.go`, `traffic/scope_gate_test.go`, T-05 | those files (+ optional `traffic/task_attribution_test.go`) | header present at `scopeGate.Requestheaders` from marker, absent after gate; `Addons[0]` still `*sink`; `go test ./traffic` green | T-05 |
| T-08 | FR-A fail-closed loader | builder | `server/manager.go`, T-07 | `server/manager.go` + new `server/manager_scope_task_test.go` | missing/stale hint denied with no `ActiveTask()` fallback; valid hint judged on its own scope; internal-egress decision recorded | T-07 |
| T-09 | FR-A isolated live e2e | builder | T-06, T-08 + isolated recipe | `verify/FR-A.md` | two-task allow/deny matrix, no re-scope on view, header absent at target; live 8790/8791/8792 untouched | T-06, T-08 |
| T-10 | FR-D register | builder | `spec.md` FR-D + review dispositions | `verify/FR-D.md` | every item carries the non-goal marker, no rating value, `VAI-DB-03` not double-counted | — |

Execution order follows risk (T-01 → T-04 → T-09 → T-10), not table value order. T-10 may be
prepared in parallel but is not signed until T-09 passes.

## 7. Budget

| Resource | Limit |
|---|---|
| Builder agent invocations | 10 (one per task) + 1 independent review of the FR-A diff by a different provider before the FR-A gate |
| Chief gate passes | G1 plan, then one gate per FR (C/B/A) + FR-D doc check |
| Wall clock | ~1.5–2 working days; FR-C ≤ half a day, FR-B ≤ half a day, FR-A the remainder |
| Rate-limited / external requests | 0 — all sinks are localhost `httptest`/TCP listeners; no external target, no scanner |
| Live instance changes | 0 — no restart, no config write, no DB migration on 8790/8791/8792 |

## 8. Risk list

| Risk | Mitigation / stop |
|---|---|
| `intercept.TargetScope` is task-scoped, but the chat/session agents at `server/server.go:508,651` have no task ID. | T-06 makes an explicit choice (fail closed, or a named synthetic principal) and records it; do not let the global fallback back in. |
| Process-wide `enrich` probes (`server/manager.go:588`) use a plain proxy URL and will be denied by the fail-closed loader. | T-08 records attribution-or-exemption decision; exemption must be named and exact, never a wildcard. |
| Norma's `NewWebFetch` may not forward proxy-URL userinfo as `Proxy-Authorization`. | T-06 verifies against the real client; if it does not, stamp the marker via a wrapped `DialContext`/proxy URL path that the client honours, or fall back to Bash-only egress proof and report the gap. |
| Marker encoding collision with the pace marker breaks existing pacing tests. | Keep `IsPaceMarker` matching on user only; update `agent/proxyenv_test.go` expectations explicitly; run `go test ./agent -run ProxyEnv ./traffic -run TestSinkStripsAndMarks`. |
| Windows `Stop-Process` leaves an orphan postmaster; back-to-back test linking can hit a transient out-of-memory (recorded in P3-1). | Use `pg_ctl -m immediate` cleanup; run package test binaries separately, not in one back-to-back link. |
| FR-B outcome left ambiguous ("some other process owns it"). | B2 requires a literally named supervisor in `verify/FR-B-decision.md`; ambiguity is a failed gate. |
| FR-C `Proxy: nil` removes a system proxy that an operator might rely on for notify delivery. | C1 matches the existing "IM pushes go direct" design; if an operator need exists, take C2 and record the resolved-target guard, not a target allowlist. |
| Windows loopback bypass (`no_proxy`) makes a proxied test look like a gate decision. | Clear `NO_PROXY` in the e2e Bash env and use non-loopback hosts where the gate decision is authoritative, per the 003 live-test note. |

## 9. Assumptions — each is a verification step, not a belief

1. The sink addon runs at `Addons[0]` before the scope gate (`traffic/traffic.go:265-268`) → verified by T-07's addon-hook test; if ordering differs, do not add a third addon, extend the sink.
2. `intercept.TargetScope.TaskID` is populated for task agents (`server/manager.go:1008`) and reachable in `withWebFetch` (already imported at `agent/webfetch.go:9,26`) → verified by T-06 build + production-wiring test.
3. A URL userinfo marker is surfaced as `Proxy-Authorization` by Go-based clients and by Bash `HTTP_PROXY` → verified by T-05/T-06 tests; do not assume for norma.
4. `c.port()` reflects an adopted cluster's real listener (`pgkit/pgkit.go:251-265`) → verified by T-04's post-quit port assertion.
5. `doJSON` is the only path that writes response snippets into `last_error` (`notify/http.go:28-30,187-209`) → verified by T-02's no-body assertion; if another channel writes bodies, T-02 extends the check.
6. The three open IDs are the only open review items; `VAI-SRV-02`/JWT revocation is fixed at HEAD → re-confirmed in T-10 when the register is written.
7. `VAI-DB-03` and `VAI-R6-04` are distinct → enforced by T-10's double-count check.

## 10. FR-D pre-populated hardening-notes register (builder T-10 finalises)

Each line below already carries the required marker. No rating value is attached, and none is an
acceptance gate. T-10 copies these into `verify/FR-D.md` and confirms the source IDs from
`spec.md` FR-D.

- JWT logout (VAI-SRV-02 residual) — revocation **fixed at HEAD** via key rotation; no in-app
  logout endpoint — rejected as finding / retained as hardening note, not a gate.
- Egress cache-key transport fingerprint (R5-02) — rejected as finding / retained as hardening
  note, not a gate.
- SSE client read deadline (VAI-R6-02) — rejected as finding / retained as hardening note, not a gate.
- Keyword-DSN password redaction (VAI-R6-03) — rejected as finding / retained as hardening note,
  not a gate.
- Bind-failure cluster cleanup (VAI-R6-04) — rejected as finding / retained as hardening note,
  not a gate.
- Adopt-vs-stop family (VAI-R6-04; VAI-DB-01 source-task composition; VAI-DB-02 downgrade
  hard-fail; R4-01 AI/proxy scope-source drift; R4-02 intercept rule-cache cold-load fail-open;
  R5-01 CONNECT/non-HTTP-tunnel disclosure) — rejected as finding / retained as hardening note,
  not a gate. `VAI-DB-03` is closed in FR-B and is not counted here.

## 11. Definition of done for phase 008

All ten tasks are `done` or `dropped` with a reason; each FR has its verify note; FR-A's e2e proves
the header came from production wiring and was stripped; FR-B names its outcome; FR-D carries the
markers with zero rating values; the live `8790/8791/8792` instance is unchanged; and no
work item asserts a validated finding.

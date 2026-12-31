# Feature Specification: Backend hardening — close the still-open review items

**Feature Branch**: `008-backend-hardening`

**Created**: 2026-11-17

**Status**: Implemented (2026-12-31). 10 of 10 tasks ticked, each naming the fix it made (for example the notify transport no longer honouring a proxy env, and the cluster stop path no longer returning early on `c.adopted`).

**Input**: The backend review engagement `virusai-backend-review-2026-11-17` (13 candidates →
0 confirmed, 4 `needs_validation`, 9 rejected). This phase closes only the `needs_validation`
items that are **still open at HEAD `6af8c52`** and records the rejected candidates' hardening
notes as non-goals. It creates no new finding and invents no severity.

## Why this phase exists

The review disposed of 13 candidates without a single confirmed finding. Of the four that reached
`needs_validation`, one is already fixed at HEAD and three remain open as correctness/deployment
gaps:

- **VAI-SRV-02 (JWT revocation)** is **FIXED** at HEAD (`02366ee` / `rotateJWTKey()` in
  `server/auth.go`): a password change rotates the signing key, so old tokens fail immediately.
  It is not a work item here. The absence of an in-app logout endpoint is retained only as a
  hardening note (FR-D).
- **VAI-SRV-01 (proxy task attribution)** is **PARTIAL**: `traffic/scope_gate.go` now reads a
  task hint from `X-VirusAI-Task` / `X-Task-ID` and `server/manager.go` resolves it, but **no
  production caller sets those headers**. Real proxied egress still falls back to the single
  global `m.ActiveTask()`, so two concurrent tasks are still judged against one active task's
  scope, and merely viewing another task re-scopes a still-running worker (FR-A).
- **VAI-DB-03 (adopted PostgreSQL cluster lifecycle)** is **NOT FIXED**: `pgkit.Stop()` returns a
  no-op for adopted clusters, so a crash → adopt → normal quit leaves an orphan listener
  (FR-B).
- **VAI-R6-01 (notify SSRF guard)** is **NOT FIXED**: `notifyTransport` clones
  `http.DefaultTransport` without setting `Proxy: nil`; with `HTTP(S)_PROXY` set the dial-time
  guard validates the proxy address, not the delivery target, and a 4xx/5xx body can reach
  `last_error` (FR-C).

All four are self-impact / single-operator correctness and hardening items under the review's
principal rule; none is a confirmed security finding, so this spec uses no severity or CVSS.

## User Scenarios & Testing

### User Story 1 — Each task's proxied egress is judged against that task's scope (Priority: P1)

Two tasks with disjoint declared scopes run concurrently. Their agents' HTTP egress traverses the
one recording proxy. Each request is admitted or refused against the scope of the task that
**produced** it, and opening another task for viewing does not re-scope a still-running worker.

**Why this priority**: the scope gate's fail-closed promise is currently keyed on a single global
active task; the per-request plumbing exists but is never populated in production.

**Independent Test**: run two tasks with disjoint host scopes, drive real agent egress from both,
and assert a host in A-only scope is admitted for A and refused for B — with the task header set
by the production agent/egress wiring, not injected by the test.

**Acceptance Scenarios**:

1. **Given** task A (scope `a.example.com`) and task B (scope `b.example.com`) running
   concurrently, **When** A's agent emits HTTP egress to `a.example.com` and B's to
   `b.example.com`, **Then** both are admitted and each is checked with its own task ID.
2. **Given** the same two tasks, **When** B's agent emits egress to `a.example.com`, **Then** the
   proxy refuses it (403) even though A is the active task.
3. **Given** a still-running task A worker, **When** the operator opens task B for viewing,
   **Then** A's in-flight and subsequent egress remain keyed on A's scope.
4. **Given** real agent egress, **When** a request reaches `scopeGate.Requestheaders`, **Then** it
   carries the producing task's ID in `X-VirusAI-Task` (or `X-Task-ID`) set by the production
   agent/proxy wiring; a test that hand-injects the header does **not** satisfy this story.

### User Story 2 — An adopted PostgreSQL cluster is not orphaned on exit (Priority: P1)

The engine crashes, is relaunched and adopts its still-running cluster, then quits normally. No
database listener is left behind — or the project explicitly names an external supervisor that
owns stopping adopted clusters.

**Why this priority**: the current `adopted` guard makes `Stop()` a policy no-op, contradicting
the spec's "stop it on exit" contract and leaving a detached listener with no lifecycle owner.

**Independent Test**: crash → adopt → normal quit and assert no postmaster remains bound to the
configured PG port; if it remains by design, assert the named external supervisor stops it.

**Acceptance Scenarios**:

1. **Given** a fresh cluster started by this process, **When** the engine exits normally, **Then**
   the cluster is stopped (control path — must not regress).
2. **Given** a cluster adopted after a crash (`adopted == true`), **When** the engine quits
   normally, **Then** no orphan listener remains on the configured PG port; **or** the spec names
   the external supervisor/owner responsible for stopping it, with the ownership documented.
3. **Given** either lifecycle path, **When** shutdown completes, **Then** the adopted→stopped
   state transition in the system-of-record spec is honored (no lower-level comment overrides it).

### User Story 3 — Notify delivery validates its target, not its proxy (Priority: P1)

With an HTTP(S) proxy configured in the engine environment, a notification channel aimed at a
hostname resolving to a link-local/metadata address is refused, and no response body from that
target reaches the delivery error surface.

**Why this priority**: the dial-time SSRF guard is silently bypassed whenever a proxy is selected,
which is exactly the deployment where internal targets are reachable.

**Independent Test**: set `HTTP_PROXY`/`HTTPS_PROXY`, configure a notify target whose hostname
resolves to `169.254.169.254`, attempt delivery, and assert refusal with no body in `last_error`.

**Acceptance Scenarios**:

1. **Given** `HTTP_PROXY`/`HTTPS_PROXY` set in the engine process, **When** a notify target is a
   hostname resolving to `169.254.169.254`, **Then** delivery is refused before any target
   connection and no 4xx/5xx body or snippet is written to `last_error`.
2. **Given** the same proxy environment, **When** an ordinary in-scope notification target is
   used, **Then** it still delivers normally through the existing path.
3. **Given** `notifyTransport`, **When** it is constructed, **Then** either `Proxy` is explicitly
   `nil` (direct dial, guard sees the target) or the guard validates the **resolved target**
   after proxy selection — never the proxy address.

### User Story 4 — Rejected candidates are recorded as hardening notes, not gates (Priority: P2)

The nine rejected candidates and the residual JWT-logout note are captured as explicit non-goals
so a later phase does not re-open them or mistake them for confirmed findings.

**Why this priority**: the review's evidence discipline requires that rejected items stay rejected;
they may inform hardening, but they must not become acceptance gates or severity claims.

**Independent Test**: read FR-D and confirm every item carries the "rejected as finding / retained
as hardening note, not a gate" marker and that no item is promoted to a requirement with a gate.

**Acceptance Scenarios**:

1. **Given** the nine rejected candidate IDs, **When** FR-D is reviewed, **Then** each appears with
   the explicit marker and no severity.
2. **Given** the residual "no in-app logout endpoint" observation, **When** FR-D is reviewed,
   **Then** it is a hardening note only, with JWT revocation already recorded as fixed at HEAD.

### Edge Cases

- FR-A: a task hint that names a task which no longer exists must fail closed, not fall back to the
  active task.
- FR-A: the hint headers must be stripped from the forwarded request so they are not leaked to the
  target.
- FR-B: an adopted cluster that is genuinely owned by a separate supervisor must be documented by
  name, not left ambiguous.
- FR-C: a hostname that passes config-save validation (`net.ParseIP` returns nil) must still be
  resolved and checked at dial time.
- FR-C: localhost-only proxy exemptions must not be treated as a general target allowlist.

## Requirements

### Functional Requirements

- **FR-A (per-request/proxy task attribution)**: The engine MUST set the producing task's ID as a
  request header (`X-VirusAI-Task` / `X-Task-ID`) from the **real agent/proxy egress path** so the
  scope gate keys on the producing task, not the single global active task. Acceptance: with two
  concurrent tasks holding disjoint scopes, each task's proxied egress is judged against its **own**
  scope; the test must set the header from real agent egress, not hand-inject it, and viewing
  another task must not re-scope a running worker. Missing/stale task IDs fail closed.
- **FR-B (adopted PG cluster lifecycle)**: The engine MUST honor stop-on-exit for adopted clusters,
  OR explicitly document a named external supervisor as the owner of adopted-cluster shutdown.
  Acceptance: crash → adopt → normal quit leaves no orphan listener on the configured PG port, or
  the spec names the external owner. The `adopted → stopped` contract is not overridden by an
  implementation comment.
- **FR-C (notify target SSRF guard)**: The notify delivery transport MUST validate the **delivery
  target**, not the proxy — by setting `Proxy: nil` on `notifyTransport`, or by guarding the
  resolved target after proxy selection. Acceptance: with `HTTP(S)_PROXY` set, a hostname resolving
  to `169.254.169.254` is refused and no response body reaches `last_error`.
- **FR-D (rejected candidates → non-goals/hardening notes)**: The following MUST be recorded as
  notes only. Each is **rejected as finding / retained as hardening note, not a gate**:
  - JWT logout (VAI-SRV-02 residual) — revocation is **fixed** at HEAD via key rotation; no in-app
    logout endpoint remains a hardening note, not a gate.
  - Egress cache-key transport fingerprint (R5-02) — rejected as finding / retained as hardening
    note, not a gate.
  - SSE client read deadline (VAI-R6-02) — rejected as finding / retained as hardening note,
    not a gate.
  - Keyword-DSN password redaction (VAI-R6-03) — rejected as finding / retained as hardening
    note, not a gate.
  - Bind-failure cluster cleanup (VAI-R6-04) — rejected as finding / retained as hardening note,
    not a gate.
  - Adopt-vs-stop family (VAI-R6-04; VAI-DB-01 source-task composition; VAI-DB-02 downgrade
    hard-fail; R4-01 AI/proxy scope-source drift; R4-02 intercept rule-cache cold-load fail-open;
    R5-01 CONNECT/non-HTTP-tunnel disclosure) — rejected as finding / retained as hardening note,
    not a gate. VAI-DB-03 is tracked in FR-B and MUST NOT be double-counted with VAI-R6-04.

### Key Entities

- **Task attribution header**: task ID carried on proxied egress, set by the production agent
  wiring, stripped before forwarding, resolved via `ResolveTask` with fail-closed fallback.
- **Cluster lifecycle owner**: this process (stop-on-exit) or a named external supervisor for
  adopted clusters.
- **Notify target**: the resolved delivery IP that the SSRF guard must validate, distinct from the
  proxy address.
- **Hardening note**: a rejected-candidate observation with an explicit non-goal marker; no
  severity, no gate.

## Success Criteria

- **SC-001**: Two concurrent tasks with disjoint scopes produce correct per-task ALLOW/DENY
  decisions on real agent egress; a host in A-only scope is refused for B.
- **SC-002**: The per-task header is set in production code (not only in a test) and is absent from
  the forwarded request at the target.
- **SC-003**: Crash → adopt → normal quit leaves no orphan PG listener, or a named external
  supervisor is documented as the owner of adopted clusters.
- **SC-004**: With `HTTP(S)_PROXY` set, a target hostname resolving to `169.254.169.254` is refused
  and `last_error` contains no target response body.
- **SC-005**: Every item in FR-D carries the "rejected as finding / retained as hardening note,
  not a gate" marker; zero items carry a severity or become an acceptance gate.
- **SC-006**: No work item in this phase claims a confirmed finding; all trace to the three still
  open `needs_validation` IDs or to retained hardening notes.

## Assumptions

- HEAD is `6af8c52`; the four review verdicts were validated against the pinned `a68d271` tree,
  with head-recon.md supplying the current-state corrections used here.
- All open items are self-impact / single-operator correctness and hardening work; no distinct
  principal or security boundary was established by the review, so no severity or CVSS is assigned.
- `VAI-SRV-02` is out of scope as a fix (already fixed at HEAD); only its logout note is retained.
- `web/**`, `desktop/**`, `*.go`, `.specify/**` and earlier phases' plan/tasks files are owned by
  other agents or are out of scope for this specification; phase 008 is a spec, not an
  implementation.
- No renumbering: phases 001–007 keep their directories and numbers; 008 is additive.

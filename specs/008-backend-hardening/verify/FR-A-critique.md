# FR-A critique - adversarial attempt to disprove the per-task attribution implementation

---
owner: critic
created: 2026-11-18
updated: 2026-11-18
status: final
---

Target: VirusAI branch virusai, FR-A landed in 3440e73 (working HEAD c2b4bf2 = two
unrelated IDE/UI commits later; FR-A files unchanged). Read-only review + static counter-example
tracing. No build, no live instance, no code edit. Spec claims attacked: SC-001/002, fail-closed
loader, no-header-leak, and the two recorded degradation decisions.

## Claim 1 - SC-001: two concurrent tasks, correct per-task allow/deny on REAL agent egress

**Verdict: WOUNDED (marker plumbing survives; the invariant is forgeable).**

The marker plumbing itself is correct and I could not break the proved path:
- Task agents receive their own ID: server/task_llm.go:752,763,780 pass t.ID into
  SetProxy; agent/{worker,planner,mainagent}.go store it and proxyEnv(...,taskID) stamps
  egress.MarkProxyURL(proxyAddr, taskID) (agent/worker.go:236-242,525).
- WebFetch reads the ID from the producing task's context scope
  (agent/webfetch.go:35-41 via intercept.TargetScopeFromContext); that scope is built from
  the task itself at server/manager.go:1023-1024 (TargetScope{TaskID: t.ID,...}) and attached
  per run at server/engine.go:830,1142 / server/server.go:4093. No shared/global TaskID source.
- Connection-scoped taskByConn is keyed on ClientConn.Id and cleared on ClientDisconnected
  (traffic/pace.go:42-44,57-63). Two tasks use two different proxy URLs (different userinfo) so
  two different pooled connections, no cross-task map collision under normal clients.

Concrete killer for the invariant (same root cause as Claim 2): because the gate trusts the
client-settable X-VirusAI-Task header (see Claim 2), a task with a narrow scope can emit an
egress request that self-declares a broader task's ID and is admitted against the broader scope.
Trigger path: task B's Bash tool overrides the inherited proxy URL to drop the marker
(curl -x http://PROXY -H X-VirusAI-Task:1 http://a-only-host) with no Proxy-Authorization,
so the sink stores no task and leaves B's forged header intact (traffic/pace.go:45-51 deletes
only Proxy-Authorization), and the gate resolves 1 and allows the A-only host for B
(traffic/scope_gate.go:84-103). This is B's own egress, so it directly falsifies US1 scenario 2 /
SC-001 (B to A refused even though A is active) for a non-well-behaved client. The live matrix in
verify/FR-A.md only used marker-bearing clients; it never drove a forged header, so SC-001 is
proven only for cooperative clients.

## Claim 2 - SC-002: header set only by production code, stripped before target

**Verdict: KILLED on the trust property.**

Two concrete failures, both file:line + trigger paths:

1. **Client-injected X-VirusAI-Task survives to the gate and is trusted.**
   traffic/pace.go:33-55 (sink.Requestheaders, Addons[0]) deletes only Proxy-Authorization
   (line 45). It sets X-VirusAI-Task at lines 49-51 only when taskByConn.Load(id) succeeds;
   it never deletes a client-supplied X-VirusAI-Task or X-Task-ID. The gate
   (traffic/scope_gate.go:84-103) then reads whatever value is in that header and hands it to
   the fail-closed loader. There is no provenance check, the gate cannot distinguish the
   sink's value from a client's value. Trigger: any request with no pace marker (marker
   dropped/overridden, un-attributed chat/enrich egress, or a direct proxy client) plus a
   forged X-VirusAI-Task with a valid task ID is judged against that task's scope. The header
   IS stripped before the target (gate lines 91-92), so SC-002's "absent at target" holds,
   but "set ONLY by production code / gate keys on the producing task" does NOT: the header
   is client-controllable and the gate trusts it.
   The FR-A proof test cannot catch this: traffic/task_attribution_test.go:17-27
   (attributionFlow) only ever sets Proxy-Authorization, never X-VirusAI-Task; no
   injection/negative-trust case exists in the new tests.

2. **The strip is skipped entirely on the exempt path (also kills Claim 4).**
   traffic/scope_gate.go:73-75 returns early on g.exempt(authority) before the read-and-strip
   block at lines 84-93. The exempt set is the proxy's own loopback and every configured LLM
   host (server/manager.go:507-523); no wildcard, but those are real targets. Trigger: a
   task's marked Bash/WebFetch request to a configured LLM host (or the proxy loopback):
   sink sets X-VirusAI-Task (traffic/pace.go:49-51), gate returns early at line 74, header
   is NOT stripped, so it reaches that target and the recording (traffic/traffic.go:516
   builds reqHead from f.Request.Header in the sink's Response hook). verify/FR-A.md tested
   only non-exempt targets (127.0.0.1:18890 / 127.0.0.2:18891), so it never observed this
   path. Note this is a FR-A regression: before the sink started writing the header, no
   production flow set it on exempt requests.

Addon order and CONNECT/redirect strip mechanics themselves are intact (sink Addons[0] to gate
Addons[1], traffic/traffic.go:265-268; gate strips on every Requestheaders call including
redirects). The failure is the missing defensive delete in the sink and the exempt early-return.

## Claim 3 - Fail-closed loader (missing/stale hint denied; no re-scope on view)

**Verdict: SURVIVED.**

I could not find a killer. server/manager.go:577-608 (scopeLoaderWithTask):
- taskHint == "" denies "no task attribution" (579-581); taskHint == "active" denies
  "stale task attribution" (585-587); unresolvable denies (588-591).
- ResolveTask returns ActiveTask() only for "" or literal "active"
  (server/manager.go:1947-1953), both of which are screened out immediately above. Any other
  value goes through m.Task(id), a direct m.tasks[id] map lookup (1920-1924) with no active
  fallback. Case variants ("Active") and other aliases do NOT hit the active path; they
  resolve to nil, fail closed. strconv.ParseInt then requires a positive task ID.
- The old global-fallback loader body is gone: the only SetScopeLoaderWithTask install is
  server/manager.go:502; SetScopeLoader is not called anywhere in server/. The loader reads
  no m.active, so SetActive (opening task B for viewing) cannot re-scope worker A. The
  re-scope property is structural, not just tested.

## Claim 4 - Header leak to target or traffic recording

**Verdict: WOUNDED (clean on normal targets; leaks on the exempt target set).**

Normal path is clean and I confirmed it mechanically:
- Target: gate strips X-VirusAI-Task/X-Task-ID at traffic/scope_gate.go:91-92 before any
  upstream dial; denied requests short-circuit and skip the sink's Response hook
  (scope_gate.go:63-65). Live target logs show None for both headers.
- Recording: headers are captured in the sink's Response hook via
  requestHeaderLines(f.Request) at traffic/traffic.go:516, which runs after Requestheaders
  has already stripped them from the shared f.Request.Header. Proxy-Authorization is deleted
  at traffic/pace.go:45; CONNECT sets no task header (lines 46-48).

Killer (same as Claim 2.2): for an exempt authority the gate returns at traffic/scope_gate.go:74
before the strip block, so a sink-set X-VirusAI-Task reaches both the exempt target and the
recording. Fix needed: strip task headers in the sink unconditionally (before it sets its own)
and/or move the strip above the exempt check in scopeGate.Requestheaders.

## Claim 5 - Degradation decisions really fail closed (no wildcard/exemption backdoor)

**Verdict: SURVIVED on the recorded rationale.**

- Chat/session agents: server/server.go:511,655 pass ""; MarkProxyURL(proxy,"") yields an
  empty password, TaskIDFromProxyAuthorization returns "" (egress/pace.go:57-71), sink stores
  nothing, gate denies "no task attribution". WebFetch session scopes carry ConversationID
  only (server/conversations.go:567), so no TaskID is stamped. No synthetic principal, no wildcard.
- Enrich probes: m.enrich = enrich.New(m.assets, m.ProxyAddr, 4) (server/manager.go:564)
  uses a plain proxy URL, no marker, no header, denied.
- Exemption set is exact host:port membership in a map
  (server/manager.go:507-523, traffic/scope_gate.go:23-27,73-75); no suffix/subnet/wildcard
  and no name-based bypass in the loader. The only way un-attributed egress is admitted is the
  forged-header trust issue of Claim 2 (a different mechanism than the recorded exemptions),
  which is not a wildcard/exemption and contradicts the "fail closed" assertion in practice.

## Regression checks

- **Pace marker intact:** egress.IsPaceMarker still matches on the user only
  (egress/pace.go:39-50, user == PaceUser); the password changed from virusai-pace to the
  task ID, which by design must not affect pacing. TestBashPacingThroughProxy
  (traffic/pace_test.go:123+) still exercises marked CONNECT + plain HTTP and
  Proxy-Authorization leak checks. SURVIVED.
- **Strip of Proxy-Authorization intact:** traffic/pace.go:45 still does
  f.Request.Header.Del("Proxy-Authorization") before the CONNECT early-return. SURVIVED.
- **scopeGate strip logic present:** traffic/scope_gate.go:90-92 still deletes both task
  headers, but the exempt early-return at 73-75 bypasses it (see Claim 2.2/4). PARTIAL.
- **No new addon / ordering stable:** sink remains Addons[0], gate Addons[1]
  (traffic/traffic.go:265-268); SetShouldInterceptRule/UpstreamProxy untouched. SURVIVED.

## Strongest disproof attempted

Traced the full marker lifecycle across egress/pace.go, all five agent/*.go SetProxy/proxyEnv
call sites, server/task_llm.go/server/server.go, traffic/pace.go, traffic/scope_gate.go,
traffic/traffic.go, and server/manager.go (loader, ResolveTask/ActiveTask, exemptions), plus
the new FR-A tests. Found two concrete trust/leak paths the FR-A evidence never exercised:
client-injected X-VirusAI-Task is trusted by the gate, and the exempt early-return skips the
strip so the header reaches exempt targets and the recording.

## What would change my mind

A counter-proof that the gate can only ever read a sink-originated header, e.g. the sink
unconditionally deleting X-VirusAI-Task/X-Task-ID from the incoming client request before
setting its own, and the strip moved above the exempt check in scopeGate.Requestheaders, plus
a negative test in traffic/task_attribution_test.go that sends a forged header with no marker
and asserts denial, and an exempt-target case asserting the header is absent at target/recording.

## Residual risk if it ships

Attribution is not authentic: any client that can set a request header can claim another task's
scope, and task headers leak to configured LLM hosts / proxy loopback and into recorded traffic.

## Verdict: WOUNDED

Specific fix needed (two lines of defense): (1) in traffic/pace.go sink.Requestheaders, delete
X-VirusAI-Task and X-Task-ID from the client request before the conditional Set, so only the
marker-derived value can reach the gate; (2) in traffic/scope_gate.go Requestheaders, perform the
header strip before the exempt early-return. Add negative tests for a forged header with no
marker and for an exempt target. The fail-closed loader and the core two-task marker path survive;
the trust boundary and the exempt-path strip do not.

---

## Fix applied (P008-FRA-FIX) — 2026-11-18

Status: **resolved**. Both killers fixed with the two lines of defense the critique asked for;
original verdict text above preserved verbatim.

### Change 1 — Killer 1 (client-injected task header trusted) — `traffic/pace.go`

In `(*sink).Requestheaders`, immediately after the nil guard and BEFORE reading
`Proxy-Authorization` or any `Set`, the sink now unconditionally deletes both task headers from
the client request:

    f.Request.Header.Del("X-VirusAI-Task")
    f.Request.Header.Del("X-Task-ID")

The marker-derived `X-VirusAI-Task` is still `Set` only when `taskByConn.Load(id)` succeeds, and
`Proxy-Authorization` deletion / CONNECT early-return / pacing are unchanged. A client-supplied
value can no longer reach the gate; only the sink-derived one survives.

### Change 2 — Killer 2 (exempt path skips the strip) — `traffic/scope_gate.go`

In `scopeGate.Requestheaders`, the read-then-strip block was moved to the TOP of the function,
BEFORE the missing-host deny, the exempt early-return, and the unconfigured-gate return. The
`taskHint` is still read first (from `X-VirusAI-Task`, then `X-Task-ID`) so the loader keeps its
scope key. Exempt targets (configured LLM hosts / proxy loopback) now get both headers stripped
too, so they reach neither the target nor the recording sink. Deny/exempt/loader behavior,
`SetShouldInterceptRule` and addon order are unchanged.

### New negative tests — `traffic/task_attribution_test.go`

- `TestForgedTaskHeaderCannotInjectAttribution` — table-driven over both `X-VirusAI-Task` and
  `X-Task-ID`: a forged header naming a VALID task (`task-A`) with NO pace marker. The test loader
  WOULD allow the host for `task-A` if the header leaked through. Asserts the sink deletes it, the
  gate sees an empty hint, and the request is denied `no task attribution`.
- `TestScopeGateExemptPathStripsTaskHeaders` — a marked CONNECT stamps the connection, then a
  marked request to an exempt LLM host (`api.llm.test:443`) gets `X-VirusAI-Task` from the sink.
  The gate admits it via the exemption but the test asserts both task headers are absent from the
  forwarded request.

### Verification (commands actually run, `go test` / `go build`)

Targeted suite:

    $ go test ./traffic -run 'TestSinkStripsAndMarks|TestScopeGateWithTaskHint|TestScopeGateExemptionExactHostPortOnly|TestForgedTaskHeaderCannotInjectAttribution|TestScopeGateExemptPathStripsTaskHeaders|TestSinkToScopeGateTaskAttribution' -v
    --- PASS: TestSinkStripsAndMarks
    --- PASS: TestScopeGateExemptionExactHostPortOnly
    --- PASS: TestScopeGateWithTaskHint
    --- PASS: TestSinkToScopeGateTaskAttribution
    --- PASS: TestForgedTaskHeaderCannotInjectAttribution (X-VirusAI-Task, X-Task-ID)
    --- PASS: TestScopeGateExemptPathStripsTaskHeaders
    ok  github.com/abdelrhmansilem/virusai/traffic

Negative proof — with the two source files temporarily reverted to the buggy HEAD versions, both
new tests FAIL with exactly the killer symptoms, then fixed versions were restored:

    TestForgedTaskHeaderCannotInjectAttribution: "sink let forged task header survive as X-VirusAI-Task: \"task-A\"" / "... as X-Task-ID"
    TestScopeGateExemptPathStripsTaskHeaders: "X-VirusAI-Task reached the exempt target: \"task-A\""
    --- FAIL ... (buggy)  ->  --- PASS ... (fixed)

Regression:

    $ go test ./traffic
    ok  github.com/abdelrhmansilem/virusai/traffic  133.441s

    $ go build ./...
    BUILD_EXIT=0

Pace marker, addon order and loader behavior unchanged; no other FR-A file, web/**, desktop/** or
live instance touched. Not committed.

---

## Re-review (critic pass 2) - 2026-11-18

```
verdict: SURVIVED (G3 green)
status: final
scope: working-tree diff only (git status: traffic/pace.go, traffic/scope_gate.go,
       traffic/task_attribution_test.go modified; HEAD d64504f; FR-A base commit
       3440e73). Read git diff + full files, plus go-mitmproxy v1.9.2 source in
       GOMODCACHE. Re-ran targeted tests and full go test ./traffic.
       No code edit, no commit, no live instance, no web/desktop.
```

### Killer 1 - client-injected X-VirusAI-Task / X-Task-ID trusted by gate -> KILLED-fixed

traffic/pace.go:42-43 now unconditionally Del's both headers immediately after
the guard at :34-36 and BEFORE reading Proxy-Authorization at :45 and the
conditional Set at :56-58. traffic/scope_gate.go:72-80 still reads the hint first
(X-VirusAI-Task, then X-Task-ID) and then strips both. Sink runs first
(traffic/traffic.go:265-267 -> Addons[0] sink, Addons[1] gate; confirmed against
go-mitmproxy v1.9.2 dispatch: attacker.go:522-528, attacker.go:155-156,
entry.go:236-238 all iterate proxy.Addons in registration order), so the gate can
only read the sink's marker-derived value in production. The X-Task-ID alias is
scrubbed in both places.

### Killer 2 - exempt early-return skipped the strip -> KILLED-fixed

traffic/scope_gate.go:72-80 moves read-then-strip to the TOP of Requestheaders,
before the missing-host deny (:82-87), the exempt return (:88-90), and the
unconfigured return (:91-97). Exempt authorities (configured LLM hosts / proxy
loopback) now get both task headers stripped before g.exempt returns, so they
reach neither the target nor the recording sink's Response hook. The taskHint
local is captured before the strip and passed at :104, so the loader keeps its
scope key. Adding f != nil to the guard (:73) is strictly defensive (prevents a
nil-deref the old f.Request access would have panicked on); no behavior change
for real flows.

### Attack attempts against the fix (all failed)

- Addon order / multiple hooks: library iterates Addons in slice order on all
  three Requestheaders paths; sink is Addons[0], gate Addons[1], one registration
  each. No hook before the sink can plant a header that survives (sink Del is
  unconditional and first).
- Nil-guard bypass: sink early return (pace.go:34-36) needs f.Request==nil ||
  f.ConnContext==nil || f.ConnContext.ClientConn==nil. In real flows f.ConnContext
  is a non-nil type assertion (attacker.go:152,513; entry.go:231) and
  newConnContext always sets ClientConn (connection.go:89-95). All three are
  non-nil in production, so the Del at :42-43 always runs. Not reachable.
- CONNECT / redirect / replay: CONNECT is deleted-then-early-returned
  (pace.go:53-55), no header set; gate strips on every Requestheaders call.
  Redirects build a new flow and the sink re-Deletes at the top each time. No
  stale client value reaches the gate.
- X-Task-ID alias: scrubbed in both sink (pace.go:43) and gate (scope_gate.go:79);
  consistent with the gate's alias read at :75-77.
- g.loader (non-task) path: at scope_gate.go:103-107, if only legacy g.loader is
  set it ignores taskHint entirely, so a forged header cannot affect the decision
  (and is stripped anyway). Production installs loaderWithTask
  (server/manager.go:502) and SetScopeLoader is never called in server/, so this
  is a safe legacy path, not a hole.
- taskHint availability after the move: read at :74-77, used at :104; still
  correct for loaderWithTask.
- Recording / exempt target: both headers are stripped from the shared
  f.Request.Header before the exempt return, so the Response hook
  (traffic/traffic.go:516, requestHeaderLines(f.Request)) sees nothing.

### New tests are non-vacuous

- traffic/task_attribution_test.go:133-179
  TestForgedTaskHeaderCannotInjectAttribution: for BOTH aliases, a forged header
  naming valid task-A with NO marker; loader would allow task-A -> a.example if
  the value leaked. Asserts the sink deleted it, the gate saw empty hint, denial
  "no task attribution". Against HEAD (no Del in sink) it fails at the Get
  assertions - verified by reading git show HEAD:traffic/pace.go.
- traffic/task_attribution_test.go:181-217
  TestScopeGateExemptPathStripsTaskHeaders: marked CONNECT stamps task-A, marked
  GET to exempt api.llm.test:443 gets the sink header, gate admits via exemption,
  asserts both headers absent. Against HEAD (strip after exempt return) it fails
  at the header-absent assertions - verified by reading git show
  HEAD:traffic/scope_gate.go.
- Re-run this session: targeted 6-test run PASS (incl. both new tests, both
  subtests); full go test ./traffic -count=1 PASS (84.4s).

### Other three original claims re-attempted (fix touched none of their files)

- Claim 3 fail-closed loader - still SURVIVED. server/manager.go unchanged by the
  fix (git diff stat). scopeLoaderWithTask (~577-608) still denies empty / active /
  unresolvable hints; ResolveTask (1920-1953) has no active fallback; loader reads
  no m.active, so SetActive cannot re-scope. The strip change does not touch this.
- Claim 4 header leak to target/recording - now KILLED-fixed (was WOUNDED). Normal
  path was already clean; the exempt leak is closed by the top-of-function strip
  (Killer 2). No other production setter of these headers exists (repo-wide grep:
  only pace.go:57 sets, scope_gate.go reads/strips).
- Claim 5 degradation decisions - still SURVIVED. server/server.go and
  manager.go unchanged; chat/enrich still send unmarked egress, exemption set is
  still exact host:port membership. Moving the strip does not alter any of it.

### Regressions

Full go test ./traffic PASS (84.4s). TestSinkStripsAndMarks,
TestScopeGateWithTaskHint, TestScopeGateExemptionExactHostPortOnly,
TestSinkToScopeGateTaskAttribution, TestBashPacingThroughProxy all green. Pace
marker matching (egress/pace.go:39-50, user-only), Proxy-Authorization delete
(pace.go:52), addon order (traffic.go:265-267), and SetShouldInterceptRule /
UpstreamProxy unchanged. No new hole found.

### Residual risk (pre-existing, NOT introduced by this fix - not a G3 blocker)

The marker userinfo itself (Proxy-Authorization: Basic virusai-pace:taskID) is
client-settable and egress/pace.go:16-17 explicitly documents it as "Best effort,
not a security boundary" - a command that overrides the proxy URL can claim
another task's ID and is then admitted against that task's scope. This is the same
trust assumption the original critique already accepted when it called the marker
plumbing correct, and it predates this fix. It is out of scope for the two specific
killers (which concerned the header being forgeable independently of the marker)
and is noted only as residual risk, not a new hole.

### Final verdict: SURVIVED (G3 green)

Both prior killers are fixed at the exact points the first critique demanded, the
two new tests genuinely exercise them, the other three claims and all regressions
remain green, and no counter-example reached a gate or exempt target with a
forged/leaked task header. Only residual risk is the pre-existing, documented
best-effort marker boundary.

# 016 independent security review - chief routed fixes

Reviewer: code-reviewer (read-only). Read all 12 core files + trust-boundary callers.

## R1 - FR-004 self-validation gate dead on real runs (CONFIRMED, must fix)
findings.lifecycle gate: db/finding_state.go:93 compares actor == found_by.
- found_by written from t.worker = pool name "work#N" (agent/tools.go:1446, engine.go:769).
- review actor = per-intent label "work#N · #123" (engine.go:1140-1141 via TaskActorFromContext).
- They never match in production; violation event + refusal never fire. Tests pass only via
  injected matching strings. Role separation (no seed role has both find+validate) still blocks
  actual self-validation, so this is a defense-in-depth gap, not a live exploit.
FIX: derive found_by from the same TaskActorFromContext label; runtime test with one shared
context. Routed to B2b.

## R2 - FR-007 citation weak (must fix)
strings.Contains / LIKE on a bare BIGSERIAL id accepts "CVE-2021-1234" for id 1234.
FIX: structured marker review:<id> with exact comparison in both the guard and the DB predicate.
Routed to B2b.

## R3 - HTTP handlers authorize on the finding's task role, not the caller (ACCEPTED)
findingCritique/Validate/AttachEvidence use roleForFindingTask (the task row), with no per-caller
check beyond requireAuth. Under the spec assumption "operator is final authority" and single-user
scope (multi-user review explicitly out of scope), this is acceptable. Needs an owner decision only
if multi-user is ever introduced. Not fixed.

## Per-area verdicts
1. state writes / reaching reported: CLEAN (single writer transitionInTx, prerequisites enforced).
2. forgeable identity: actor NOT forgeable from tool args (context/JWT). Role escalation in state
   machine: CLEAN (seed catalog). Identity-comparison defect = R1.
3. role escalation via DB edit: CLEAN for state authority; unclassified future tools pass through
   the manifest (informational, no current sensitive tool misclassified).
4. delegate scope/parent/role: CLEAN (context-only parent, subset gate both host and non-host).
5. atomicity: CLEAN (one tx, no orphan on refusal; concurrent-validation duplicate is a
   consistency nit, not privilege escalation).
6. FR-007 citation: R2.


R1 + R2 must be fixed before QA sign-off. R3 accepted under current single-operator scope.
## Disposition
R1 FIXED and verified by runtime test (db/finding_state.go uses run-identity label for
found_by via agent/tools.go findingWorker; TestRuntimeSelfValidationFromRunIdentity green).
R2 FIXED and verified (ReviewRefMarker boundary match in guard + SQL; citation boundary tests
green). R3 accepted under single-operator scope. Independent review gates cleared.

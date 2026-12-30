# G-critic — 018 agent-squad runtime: scope-subset and single-wait claims

Date: 2026-12-30 (superseded)
Status: **the claims in the first version of this document were wrong.** It is
kept as the record of what a self-review missed, and rewritten to say what the
independent pass found and what has since been fixed.

## What happened

The first version of this file recorded a PASS on both claims, from an
adversarial pass run by the same lane that wrote the tests. That pass was not
independent, and the verdict did not survive an independent one: an external
critic (separate role, separate run, its own cluster, `VIRUSAI_PG_DSN` set on
every reported run) overturned **both** claims. Its packet is the source for
everything below; the verdicts here are its findings, not mine.

Two specific statements in the first version were false:

- "A wildcard is never silently admitted" — the case it tested used kind `host`.
  As kind `subdomain`, `*.example.com` **was** admitted.
- The CIDR limitation was understated: it was not "a host inside a big network is
  refused", it was "any narrower network is refused, contained or not, and only
  the base address is admitted".

## What the critic found

**Scope claim (FR-004) — overturned.**

| Attack | Before |
|---|---|
| Widen through an intermediate node whose scope is `{}` | admitted |
| Widen through `[]` | admitted |
| Parent a node to another task's root and inherit its scope | admitted |
| `*.example.com` as a `subdomain` row | admitted |
| Legitimate narrower CIDR (`10.1.2.0/24`, `10.0.0.0/16`, `10.1.2.3/32` under `10.0.0.0/8`) | refused |
| Production root node's scope | never set, so every first hop was vacuous |

**Wait claim (FR-008) — overturned as written.** "One wave of concurrent waits
yields one blocker" held; "block at most once per turn" did not:

| Attack | Before |
|---|---|
| Two waits inside one `BeginTurn`/release | two blocking waits |
| Two concurrent waves in one turn | two blocking waits |
| Wait in a later turn after a timed-out wait | false `duplicate_wait` forever |
| Two coordinator instances over one node | two blocking waits |

**Downstream severity — the declared scope was an annotation.** The squad spawn
copied the parent task's rows into the child task and never read the child's
declared scope, so `task_scope` — the gate the recording proxy actually enforces —
gave the child its parent's whole scope. Nothing downstream consulted
`agent_nodes.scope`.

## What has been fixed

| Finding | Fix | Evidence |
|---|---|---|
| Declared scope never reached the child task | spawn validates with `validateDelegateScope` and writes the child's own rows | `TestSquadChildScopeReachesItsTask`, `TestAttackSquadChildScopeNotAppliedToTask` |
| Laundering through `{}` / `[]` | inherit is stored as the RESOLVED parent rows | `TestAttackScopeLaunderViaEmptyObjectIntermediate`, `…ViaEmptyArrayIntermediate`, `…IntermediateRowNotResolved` |
| Root scope never set | effective scope falls back to the run's `task_scope` rows | `TestAttackScopeLaunderViaEmptyObjectIntermediate` (root scope comes from the run) |
| Cross-task parent | refused with `cross_task_parent` | `TestAttackScopeCrossTaskParent` |
| Wildcard admitted | refused: a wildcard is not a host | `TestAttackScopeWildcardAsSubdomain` |
| CIDR containment | real `net.ParseCIDR` containment for hosts and narrower networks | `TestAttackScopeLegitNarrowCidr`, `TestScopeSubsetRefusesWideningAttempts` |
| Wait guard was per delivery, not per turn | guard released at turn end; a row-level claim (`wait_kind`) holds it across coordinators | `TestAttackTwoBlockingWaitsInOneTurn`, `TestAttackWaitGuardNotTurnScoped`, `TestAttackTwoWavesOneTurn`, `TestAttackTwoCoordinatorsSameNode` |
| An agent could widen its own task scope | ceiling over the operator's rows, company rows authorise their own declared scope, creation seeds the typed target | PR #92 (`TestAgentScopeCannotWidenPastOperatorScope`, `TestAgentScopeCeilingCompanyScenarios`, `TestSeedRecordsTypedTargetAsOperatorScope`) |

The critic's own attack files are in the repository as regression tests
(`agent/graph_scope_attack_test.go`, `server/graph_scope_attack_test.go`). Two
adjustments were needed to adopt them, both stated in the PR rather than made
silently: the server-side file called `copyParentScope` directly (the helper the
spawn used to call) instead of the spawn path, so it could never pass once the
spawn stopped calling it — it now drives the real spawn and keeps the same three
measurements; and one assertion compared a JSONB column byte-for-byte, which no
storage format preserves, so it compares rows semantically.

## Still open

- **Target gate inheritance**: a squad child inherits the parent's `TargetGate`
  flag, and with it off there is no host gate for that child at all. That is a
  product decision (turn it on for every child), not a bug fix, and it is recorded
  as a known limitation in `spec.md`.
- **T-031 stays open.** The independent pass has now happened and its verdict is
  recorded here, but this document is written by the lane that made the fixes.
  Signing it off is the critic's call, not mine.

## Verdict summary

| Claim | First (self) pass | Independent pass | Now |
|---|---|---|---|
| Scope is a subset of the parent's | PASS (wrong) | OVERTURNED | fixed, attacks pass |
| One blocking wait per turn | PASS (wrong as written) | OVERTURNED | fixed, attacks pass |
| Independence of the pass | REJECT | satisfied | — |

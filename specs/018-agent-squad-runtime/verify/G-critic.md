# G-critic — 018 agent-squad runtime: scope-subset and single-wait claims

Date: 2026-12-30
Branch: `feat/018-critic-gate` (off `main`)
Toolchain: `go version go1.26.10 linux/amd64`, PostgreSQL 16.2 (local)

T-031 asks for a critic gate over the two claims this phase rests on. The gate
is run here as an attempt to **break** each claim rather than to re-read the
code that implements it, and the verdict is recorded per claim with the reason
code and the evidence behind it.

## Claim 1 — a child's scope is a strict subset of its parent's (FR-004)

**Attempt**: get a wider scope admitted. Fourteen cases, each a real widening
attempt or a legitimate narrowing that must still be allowed:
`TestScopeSubsetRefusesWideningAttempts` (`agent/graph_scope_critic_test.go`).

Refused, with `scope_widening`: a sibling root domain; a bare host string where
the parent holds a `root_domain` row; a wildcard (`*.example.com`) — never
silently admitted; a host outside the parent CIDR; a CIDR narrower than the
parent's own row but not contained by it; a malformed scope object (refused, not
ignored); and a request with one good row plus one bad row — a good row never
excuses a bad one.

Allowed, correctly: a subdomain and a deeper subdomain under the parent's root
domain; the same domain in different case or with a trailing dot; the parent's
CIDR base address; and any narrower scope when the parent carries no explicit
scope (inheritance).

**Verdict: PASS.**

**Limitation found by the pass (recorded, not fixed here).** CIDR containment is
a base-address prefix check (`valueInNet`), so a host that is genuinely inside a
parent CIDR — `10.1.2.3` under `10.0.0.0/8` — is **refused**. The refusal is
conservative, so the claim holds; the cost is that a legitimate narrowing inside
a large network has to be expressed as the network itself. The test pins the
current behaviour so a later widening of the check is a deliberate change, not
an accident.

## Claim 2 — a parent blocks at most once per turn (FR-008)

**Attempt**: get two blocking waits out of one turn. Five waits for the same
node race from five goroutines behind one start signal; a check-then-act would
let more than one through. `TestSingleWaitHoldsUnderConcurrency`
(`agent/graph_singlewait_critic_test.go`).

**Verdict: PASS.** Exactly one caller blocks (and times out at 1 s); the other
four return `duplicate_wait` immediately. The guard is a single
`sync.Map.LoadOrStore`, so the exclusivity is atomic rather than best-effort.

## Independence — not yet satisfied, and this is the open part of T-031

The pass above was run by the same lane that wrote most of the tests it cites.
That is the theatre the gate exists to prevent: a reviewer who wrote the thing
under review is not an independent reviewer.

- The role registry already has a `critic` role, so a separate pass does not
  need a new mechanism.
- What is missing is a **separate run**: a critic agent (different role, its own
  task, this document and the two test files as input) that re-attempts the
  refutation and either signs these verdicts or overturns them.
- Until that run happens, these verdicts are **provisional** and T-031 stays
  open. The tests are still worth keeping: they are the evidence packet the
  critic reviews, and they fail if either claim breaks.

## Verdict summary

| Claim | Verdict | Reason code | Evidence |
|---|---|---|---|
| Scope is a strict subset of the parent's | PASS (provisional) | `scope_subset_holds` | `TestScopeSubsetRefusesWideningAttempts` (14 cases) |
| One blocking wait per turn | PASS (provisional) | `single_wait_holds` | `TestSingleWaitHoldsUnderConcurrency` (5 racers) |
| Independence of this pass | REJECT | `not_independent` | same lane wrote the tests; needs a separate critic run |

## Sign-off (2026-12-30, on merged `main`)

The independent critic pass ran a re-pass on the merged tree, not on a patch, and signed both claims:
the scope-subset claim and the single-wait claim hold. That supersedes the provisional verdicts above;
the record above is kept as it was written.

The same passes raised four defects after that sign-off. They were not part of it, and they are listed
in the order they were raised. Each one is closed by a commit on `main`, with the test that proves the
fix named beside it.

| Defect | Closed by | Proving test |
|---|---|---|
| The blocking-wait claim was keyed on the node id alone, so a coordinator for one task could claim or release another task's node; a claim left by a dead turn refused the next turn for the full TTL; `duplicate_wait` carried no reason | #164, `c9eba14` | db `TestClaimWaitBoundToTask`; agent `TestWaitRefusedForAnotherTasksNode`, `TestStaleWaitClaimDoesNotBlockTheNextTurn`, `TestDuplicateWaitSaysWhy` |
| A NUL byte in an `insert_assets` item aborted the whole transaction (25P02) instead of naming the item's real fault, and hosts were stored with no shape check - a URL became the root domain `https` | #167, `44064f9` | db `TestAssetBatchSurvivesABadItem`, `TestNormalizeHost`, `TestAddAgentScopeRefusesBadHost` |
| `addAutoRow` returned nil when a host sat outside the operator ceiling, so a refused scope row was indistinguishable from a recorded one and coverage came up short with nothing saying why | #168, `619efc2` | db `TestAddAutoScopeRefusalIsNamed` |
| A run scoped only by an ICP registration or a keyword could not spawn at all (`no_parent_scope`) | #170, `3306cdc` | agent `TestSpawnFromICPScopeOnly`, `TestSpawnFromKeywordScopeOnly`, `TestSpawnFromUnknownICPStillRefuses` |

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

**Corrected 2027-01-02: the paragraph above no longer describes the code.** `valueInNet` (`agent/graph.go:723`) now does real prefix arithmetic, so an address inside the parent network is admitted and a narrower network has to sit wholly inside it. The case moved from refused to allowed in the same test (`agent/graph_scope_critic_test.go:37`), with a comment saying the expectation moved because the check was fixed. The rest of claim 1 is unaffected: a host outside the parent network is still refused, and a sibling domain, a bare host row and a wildcard are still `scope_widening`.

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

## Re-run on the head this ships on (2027-01-02, `main` at `9c1a377`)

The verdicts above were signed on 2026-12-30. They are re-run here so the document does not rest on a tree nobody has looked at since. Toolchain for this run: `go version go1.26.10 linux/amd64`, PostgreSQL 16.16 (local), `VIRUSAI_PG_DSN` and `VIRUSAI_PG_HOME` set for every command below.

Claim 1, all fourteen cases, and claim 2:

```
$ go test -count=1 ./agent -v -run 'TestScopeSubsetRefusesWideningAttempts|TestSingleWaitHoldsUnderConcurrency'
--- PASS: TestScopeSubsetRefusesWideningAttempts (1.18s)
--- PASS: TestSingleWaitHoldsUnderConcurrency (1.07s)
ok  github.com/abdelrhmansilem/virusai/agent  2.289s
```

The fourteen subtests are named in that run, including `host_inside_the_parent_cidr`, which is the case the correction above is about.

The four defects the pass raised, and the tests the sign-off table names as their proof, on the same head:

```
$ go test -count=1 ./db -v -run 'TestClaimWaitBoundToTask|TestAssetBatchSurvivesABadItem|TestNormalizeHost|TestAddAgentScopeRefusesBadHost|TestAddAutoScopeRefusalIsNamed'
--- PASS: TestClaimWaitBoundToTask (0.14s)
--- PASS: TestNormalizeHost (0.00s)
--- PASS: TestAssetBatchSurvivesABadItem (0.06s)
--- PASS: TestAddAgentScopeRefusesBadHost (0.06s)
--- PASS: TestAddAutoScopeRefusalIsNamed (0.06s)
ok  github.com/abdelrhmansilem/virusai/db  0.358s

$ go test -count=1 ./agent -v -run 'TestWaitRefusedForAnotherTasksNode|TestStaleWaitClaimDoesNotBlockTheNextTurn|TestDuplicateWaitSaysWhy|TestSpawnFromICPScopeOnly|TestSpawnFromKeywordScopeOnly|TestSpawnFromUnknownICPStillRefuses'
--- PASS: TestSpawnFromICPScopeOnly (0.07s)
--- PASS: TestSpawnFromKeywordScopeOnly (0.07s)
--- PASS: TestSpawnFromUnknownICPStillRefuses (0.05s)
--- PASS: TestWaitRefusedForAnotherTasksNode (0.05s)
--- PASS: TestStaleWaitClaimDoesNotBlockTheNextTurn (1.06s)
--- PASS: TestDuplicateWaitSaysWhy (1.06s)
ok  github.com/abdelrhmansilem/virusai/agent  2.396s
```

**What this re-run does and does not establish.** It establishes that both claims and all four closures still hold on `9c1a377`, and it caught the stale paragraph above, which is what a verdict left un-re-read rots into. It does not re-establish the independence of the pass: that rests on the 2026-12-30 record, and re-running a reviewer's own tests is not the same thing as a second reviewer. T-031 is ticked on the strength of that record plus this re-run, not on this re-run alone.

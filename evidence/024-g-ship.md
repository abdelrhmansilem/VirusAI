# 024 T074 - G-ship

Gate question: can this spec ship without a claim it cannot back?

The source of the verdicts below is the critic's independent review on `main` at
`6440244`, plus the qa sign-off. They are recorded here as given, not re-argued: a
sign-off this lane writes for itself is not a sign-off.

## The six claims

| # | Claim | Verdict |
|---|---|---|
| 1 | There is no automated path to `approved` | signed |
| 2 | Reporting requires the latest **positive** review | signed |
| 3 | A negative tier does not move the lifecycle | signed |
| 4 | per-host 1, global 2, and the browser path on the same counter | signed **as a default, not as an invariant** |
| 5 | Batch 25 targets / 240s window / 15s per target, and two refusal reasons | signed |
| 6 | The order of the scope layers | signed **on a written trade-off** |

### Claim 4 is a default, not an invariant

`per_host_parallel: 1` and `global_parallel: 2` are FR-009's defaults, and they stay
defaults only while nothing writes the `budgets.execution` settings row: `NewManager`
applies a stored row at startup (`server/manager.go`, `applyBudgets`), and the
settings screen and the CLI can write it. The claim that *is* an invariant is the one
that matters for the gate: the browser path is counted by the same limiter as every
tool path (`server/browser_limiter_test.go`, `intercept/parallel.go`). Anyone reading
claim 4 as "these numbers cannot change" is reading it wrong, and this line exists to
stop that.

### Claim 6 rests on a written trade-off

The trade-off is `evidence/024-scope-before-resolve.md`: a DNS lookup for a name
outside the scope is part of the approval flow, not a leak, because the request a
human reads carries the addresses and pins are approvals of addresses (D22) - so
refusing before resolving would make an off-scope host unapprovable and therefore
unreachable forever.

The precise order, as signed:

```
scope (refusal) -> exact-endpoint profile -> mutating opt-in / staging
                -> block rules -> resolve -> pins / host scope -> approval
```

The two earlier statements of it in this spec are narrower than this one: T072's
matrix covers the layers up to staging, and the scope-before-resolve evidence covers
the refusal-versus-lookup line. This is the whole order in one place.

## A claim broke in the path

This is part of the record, not a footnote. It was found on merged code, after the
task that owned it had already been signed off.

| What broke | Where it was fixed |
|---|---|
| A finding with **no tier at all** reached `reported`: the latest-review checks were wrapped in "if there is a tier", so the empty tier skipped them | #215 |

Fixed in this lane on the same review:

| What broke | Where it was fixed |
|---|---|
| The engagement's **scope was asked after resolution**: `ScopeAllowsHost` lived inside the pins step, so an unauthorized name still cost a DNS query | #216 |
| The **guard guidance laundered the reason**: every `TARGET_OUT_OF_SCOPE` was told "this task declares no scope", including refusals from a task that declares a scope | #216 |

`TestReportedRequiresAPositiveTier`, `TestScopeLessTaskRefusesBeforeResolution` and
`TestOutOfScopeGuidanceDoesNotClaimTheTaskHasNoScope` pin these.

## Open questions

**31 December 2026.** The independent review named two further defects - *laundering*
and *auto row* - and the critic gate that produced the review is no longer available,
so their description cannot be recovered. Their place in the tree is not identified.

Searched, with no result: the single `INSERT INTO finding_reviews` in
`db/finding_reviews.go` (only inside the explicit review write path); pin creation
(`ResolveTargetRequest`) and automatic outcomes (`LogTargetDecision`, which writes
`decided_by='system'` and `decision_source='target'`); the single
`INSERT INTO ledger_submissions` in `db/ledger.go`.

That is a statement about where this lane looked, not about whether the defects
exist. They are recorded here rather than in the claims table above, because a
sign-off record carries what was verified and a pointer to what was not.

## What this gate does not claim

- **Not a security review.** The six claims are about the spec's own behaviour. No
  external audit of the target gate, the resolver path or the approval flow happened
  here.
- **No live engagement was run.** T071 proves an isolated instance answers health;
  nothing in this spec was exercised against a real target.
- **Claim 4's numbers are configuration.** See above.

# 024 - when a target is refused, and when a name is resolved

The critic found the gate resolving a name before any scope answer. This records
what was fixed, and - more usefully - where the line falls and why it is not where
it first looks like it should be.

## What was wrong

`ScopeAllowsHost` was only consulted inside `dbTargetStore.ActivePins`, which is the
pins step, and resolution runs before it. So a call to a host the engagement could
never reach still cost a DNS query for its name.

## The rule, and the trade-off

What a lookup could still achieve decides the order.

- **A task that declares no scope** can never honour an approval for the target, so
  the refusal comes first and the name is never resolved. Two things still authorize
  it, both keyed on the host and free to ask: an exemption, and an approved pin for
  that host:port.
- **A task that declares a scope** keeps resolving an unadmitted host, and then
  raises an approval request.

That second half is a deliberate trade-off, not an oversight:

> **A DNS lookup for a name outside the scope is part of the approval flow, not a
> leak.**

The reason is mechanical. The request a human reads carries the addresses the name
resolved to, and pins are approvals of addresses (D22 in the intercept design: a name
that resolves to a pinned address is a different target, not covered by the pin). If
an off-scope host were refused before resolving, no approval could ever be raised for
it, so a host that is not in the scope yet could never become reachable - the
approval flow would only work for targets that did not need it.
`intercept TestPinnedDialIPLiteralPin` states exactly this expectation, and it is the
test that failed the first version of this change.

Two things keep the trade-off narrow:

- the name that reaches the resolver is **the one the agent wrote in its own call**,
  not a name the platform discovered or guessed, so the query carries no information
  the agent did not already put in its own request;
- a scope-less task - where the lookup could achieve nothing - never resolves.

## A second defect fixed here

`guard`'s out-of-scope guidance appended "This task declares no scope, so nothing is
in scope" to **every** `TARGET_OUT_OF_SCOPE`, including refusals from a task that
declares a scope. The two cases are different facts with the same code, and the
guidance was asserting one of them regardless. That is what made a CI failure read as
"task 15 has no scope" when task 15 had one.

The guidance now names both possibilities and leaves the gate's own reason, which
does distinguish them, to say which one it was. `guard
TestOutOfScopeGuidanceDoesNotClaimTheTaskHasNoScope` pins it.

## Evidence

| Check | Result |
|---|---|
| scope-less task, name absent from the resolver | `TARGET_OUT_OF_SCOPE`, **0 DNS lookups**, refusal recorded |
| scope-less task, exempted host | reaches the host: the exemption is the authorization, and it costs no lookup |
| off-scope name on a **scoped** task | resolved, then an approval request - the behaviour `TestPinnedDialIPLiteralPin` pins |
| guard guidance for an out-of-scope refusal on a scoped task | names both cases, does not claim the task has no scope |

Before/after: reverting only the gate change makes the scope-less case come back
`TARGET_RESOLVE_FAILED` - i.e. the name was resolved - which is the defect.

## Verification

`VIRUSAI_PG_DSN` was set for every Go run (no skips): `go test ./guard/` green,
`go test ./intercept/` green (13.4s, includes the pg-backed gate tests),
`go test ./server/` green (76.9s). `go build ./...` and `gofmt -l .` clean. Both
tests that failed the first version pass unmodified.

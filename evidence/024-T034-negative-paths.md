# 024 T034 - the five negative outcomes

A negative result is a result, and the five are five different facts. Collapsing
them is how a finding gets closed while it is still alive: a target that refused
(`blocked`) is not a payload that did not reproduce (`not_reproduced`), and a
check that crashed (`error`) is not a target that said no.

| Tier | What it says | What the review must carry |
|---|---|---|
| `not_reproduced` | a retest did not reproduce it | the retest artifact, plus the reason |
| `unsupported` | no check applies to this class | the reason |
| `inconclusive` | no objective result was possible | the reason |
| `blocked` | the target refused, or the run stopped | the reason |
| `error` | the check itself failed | the reason |

## Honest by construction

- A negative tier with no reason in `notes` is refused, and the refusal names the
  tier: `inconclusive needs a reason in notes saying what was observed; a negative
  tier with no reason is an assertion, not a result`.
- `not_reproduced` claims a retest happened, so it needs `replay_artifact`: the
  retest that failed to reproduce it.
- A negative result needs no PoC. Requiring one would push a validator to invent
  a proof it does not have, which is the opposite of what this task is for.
- Each tier keeps its own label (`db.TierLabel`), and a test asserts the five
  labels are distinct strings, so a screen or an export cannot present one as
  another.

## The lifecycle question

The lifecycle and the ladder answer different questions, and a negative result
does not answer the lifecycle one. `validated` would claim a proof nobody
produced; `rejected` would claim a judgement nobody made. So a negative review
writes its row and its tier and leaves the lifecycle where it is: the finding
stays at `critiqued`, a human can still send it to `manual_review`, and nothing
is closed on the strength of a check that produced no proof.

That needed two small changes in the shared review writer:

- an empty `Target` means "record the outcome, do not move the lifecycle", and
  the row's stage is still `validation`;
- the self-validation rule (FR-004) still runs on that path, so a finder cannot
  write a negative review of its own finding just because no transition happens.

## Reachability

The five negatives are now reachable from `TierNone` as well as from
`specialist_validated`. A validator who tested an unasserted candidate has a real
result to record, and refusing it would push them to invent a
`specialist_validated` claim the finder never made. A positive tier still has to
start at `specialist_validated`.

## Tests

`VIRUSAI_PG_DSN` and `VIRUSAI_PG_HOME` set, nothing skipped.

- `go test ./server -run 'TestNegative|TestNotReproduced'` - each tier reachable
  and stored as itself, each refused without a reason, `not_reproduced` refused
  without the retest, `blocked` accepted without a PoC, the five labels distinct.
- `go test ./db` - ok 36.8 s. `go test ./server` - ok 65.1 s.
- `go build ./...` clean.

## What this does not do

T035 (the state-machine test that no automated path reaches `approved`) and T036
(the reporting role) are next. This PR does not touch the report gate, so a
finding whose tier is negative can still be reported if its lifecycle says
`validated` from an earlier positive review; that is T035/T036's subject.

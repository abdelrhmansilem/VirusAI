# 024 T035 - no automated path to approved, and a report rests on its tier

Two halves, and the second one is the gap T034 named.

## SC-004: the state machine has no automated path to approved

`decideTier` is the whole decision, and it is small enough to exhaust. The test
walks every tier against `approved` and `rejected`, for every role (recon, the
family roles, validator, critic, reporter, qa, and no role) and both actor shapes
(the finder, another actor, and a caller calling itself an operator). Every one
of those is refused.

The operator path is the only way in, and only from `manual_review`, with the
decision flag that `DecideTier` sets and `SetTier` cannot:

| From | To approved | Why |
|---|---|---|
| any automated tier | refused | the human decision is not a transition |
| `manual_review` + `DecideTier` + a principal | allowed | this is the protected human |
| `manual_review` + `SetTier` | refused | the agent writer refuses both decisions outright |

## The report gate

A report used to rest on "a validation review exists with a PoC, a replay and two
gates", which is true of a positive review that a later negative one superseded.
Now the report rests on the tier the latest review carries:

| State | Reported |
|---|---|
| latest review set the tier, and it is `poc_verified` or `replay_stable` | allowed |
| a later outcome turned the tier negative | refused: `reported requires a positive tier; the finding is "not_reproduced"` |
| the tier was set outside a review, even to a positive one | refused: `reported requires the latest validation review to be the one that set the tier: the finding is "poc_verified" and the latest review recorded "replay_stable"` |

A finding that never made a tier claim keeps the old rule unchanged, so nothing
from before the ladder changes behaviour: the new check only applies once a tier
exists, and a negative tier always means one exists.

## Tests

`VIRUSAI_PG_DSN` and `VIRUSAI_PG_HOME` set, nothing skipped.

- `go test ./db -run 'TestReport|TestNoAutomatedPathToApproved'` - the three
  report cases and the exhaustive decision walk.
- `go test ./db` ok 36.1 s, `go test ./server` ok 60.8 s.
- `go build ./...` clean, `gofmt -l .` clean.

## Note on the negative-review case

The superseded case is expressed here by turning the tier negative through the
tier writer, because that is the state a negative review leaves behind, and T034
(the review path for negatives) is still open. When it lands, the same rule
covers a negative review with no change to this code; the state it checks is
identical.

## What this does not do

T036 (the reporting role runs only after approved) is next.

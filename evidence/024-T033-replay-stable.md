# 024 T033 - replay_stable

`replay_stable` is the weaker of the two proof tiers, and the whole point of it
is that it does not overclaim. Two things make that true: the label says what it
is, and the path cannot be reached without the two halves of a replay.

## a - the label (#180)

SC-005: the tier is never presented as impact proof anywhere. A label written at
each call site is a label that drifts, so the words are decided once in
`db.TierLabel` and everything reads them from there.

| Where | What it shows |
|---|---|
| markdown report | `- **Proof**: repeated signature, not semantic proof of impact (replay_stable)` |
| CSV | a `Proof` column with the same words and the slug |
| finding DTO | `validation_tier` and `tier_label`, so a screen gets the words with the value |

A finding with no tier claim prints no proof line and no proof cell. An unknown
tier reads as itself rather than vanishing, so a future tier shows up as a name
someone can act on.

## b - the path (this PR)

A replay is two things: the same request reproduced the signature, and a control
baseline shows what the same request does without the payload. One without the
other is not a replay. A reproduction with no control cannot tell a real
difference from a target that answers everything the same way; a control with no
reproduction shows nothing happened.

So `validate_finding` refuses `replay_stable` unless all three are present, and
each refusal names the piece that is missing:

| Missing | Refusal |
|---|---|
| the replay | `replay_stable needs replay_artifact, the exact replay that reproduced the signature` |
| the control | `replay_stable needs control_artifact, the control baseline that shows what the same request does without the payload` |
| the control gate | `replay_stable needs a gate named "control" recording what the control baseline showed` |

The control artifact is recorded in the review row as a `control` evidence ref,
so the row itself says which two artifacts the claim rested on.

The write path checks the same thing again, for any caller that reaches the
writer without the tool: `replayAllowsStable` refuses when the evidence carries
no replay ref or no control ref, and names which. A malformed evidence array
counts as absent, because guessing at a caller's payload is worse than refusing.

## Tests

`VIRUSAI_PG_DSN` and `VIRUSAI_PG_HOME` set, nothing skipped.

- `go test ./db -run 'TestReplay|TestReviewReplay'` - the six evidence cases, the
  writer refusing without a control, and the writer accepting with both halves.
- `go test ./server -run TestReplayStable` - each missing piece refused by name,
  and the happy path landing the tier with both evidence kinds in the row.
- Whole packages: `./db` ok 34.2 s, `./server` ok 62.0 s, `./report` ok.
- `go build ./...` clean.

## What this does not do

No negative-tier paths (T034), no `manual_review` gate test (T035). The label in
the web UI is the third part of T033 and is not in this PR; `tasks.md` T033 stays
unticked until it is.

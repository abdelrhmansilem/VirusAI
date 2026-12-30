# 024 T030 - the validation ladder

Split across four pull requests, each under the review gate's line budget. Together:

| Part | Files | What it adds |
|---|---|---|
| a | migration 0021, `db/finding_tier.go`, `db/finding_tier_rules_test.go` | the tiers, the matrices, the pure decision |
| b | `db/finding_tier_writer.go`, `db/finding_tier_test.go` | the one writer, and the DB tests |
| c | `server/finding_tier_api.go`, its test, the route | the operator decision endpoint |
| d | `server/tier_approval_guard_test.go`, this file | the guards that keep it true |

## The ladder

`findings.validation_tier` is separate from `lifecycle_state`: one says where a finding is in the process, the other says how strong its proof is, and folding them together would make the report gate mean two things at once.

```
''  -> specialist_validated -> poc_verified | replay_stable | not_reproduced
    | unsupported | inconclusive | blocked | error -> manual_review -> approved | rejected
```

The middle tiers may be re-attempted in any order except one: a positive tier never weakens, so `replay_stable` cannot replace `poc_verified`. A negative tier passes over any middle tier, because a failing retest is new information and not a downgrade. `approved` and `rejected` are terminal.

## Who may set what

- `specialist_validated`: the finder, and only for a class its family owns.
- the middle tiers and `manual_review`: a role carrying `validate`, and never the actor that recorded the finding.
- `approved` / `rejected`: `db.DecideTier`, called only by `POST /api/findings/{id}/tier`, with a reason and a principal derived from the operator session. `db.SetTier`, the agent-facing writer, refuses both values unconditionally.

## The two guards, because a comment is not a guarantee

`TestNoAgentToolWritesTheLadder` enumerates every tool the agent catalogs hand out (62 today) and fails on any name that looks like it writes the ladder. `TestOnlyTheOperatorEndpointDecidesATier` walks the source tree (338 Go files) and fails if any file other than the definition and the endpoint calls `DecideTier`. A tool or a caller added later fails the build rather than shipping a second path to approved.

## What the principal is for

A decision row stores `principal` as `subject=…; session=…; from=…`, derived from the JWT and the request, never from the body. The question a month later is who actually pressed, not which actor string the request claimed, and an empty principal is refused rather than stored as a blank.

## Test state

`VIRUSAI_PG_HOME` and `VIRUSAI_PG_DSN` were both set against a local PostgreSQL 16.16 for every run below.

- `go test ./db -run TestTierRules` : 24 rule cases, no database, all pass. They cover the matrix, terminal tiers, the decision-only path, self-validation, ownership, capability, the positive ordering, a failing retest passing over `poc_verified`, and unknown tiers.
- `go test ./db -run TestTier` : the writer against a real database. The ladder end to end, a decision row naming the principal, the finder refused with four recorded violations, `SetTier` refusing both decision values, a decision needing a principal, a decided finding not moving, `replay_stable` refused over `poc_verified`, and `poc_verified` to `not_reproduced` allowed.
- `go test ./server -run TestTierDecision` : the endpoint approving with the principal recorded, refusing an anonymous request with 401, refusing a missing reason or an unknown decision with 400, refusing a finding not in `manual_review` with 409, and the route mounted.
- `go test ./server -run 'TestNoAgentToolWritesTheLadder|TestOnlyTheOperatorEndpointDecidesATier'` : both guards pass, 62 tools and 338 files.
- Whole packages with both variables set: `./db` ok 28.8 s, `./server` ok 73.2 s, `./agent/...` ok (agent 11.7 s, agent/families 0.003 s). `go build ./...` exits 0.

## Migration number

`0021`, because `0020` is `0020_agent_wait_claim.sql` from #111. **This must merge after #111**: the migration runner fails closed when a pending migration is older than the newest applied one, so a database that applies 0021 first would refuse 0020 later.

## What this does not do

No review rows (T031), no canary path (T032), no `replay_stable` labelling (T033), and nothing yet moves a tier in the product's own flow: the middle tiers are written by `db.SetTier`, which T031 wires into the review tools.

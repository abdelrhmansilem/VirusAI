# 024 T031 - review rows

The ladder needed a row it could be read from. A review already wrote a verdict;
this makes the row carry the tier the review was about, and makes the tier change
happen in the same transaction as the row.

## What changed

| File | What it adds |
|---|---|
| `db/migrations/0023_review_tier.sql` | `finding_reviews.tier`, additive and defaulted to `''` |
| `db/finding_reviews.go` | `tier` on the struct and the read model; `ReviewWrite.Tier`; the writer applies it |
| `db/finding_tier_writer.go` | `writeTier` split into `writeTierInTx` + the committing wrapper, so a review can include the tier change in its own transaction |
| `server/review_tools.go` | `validate_finding` takes an optional `tier`; `doValidate` refuses an unknown tier before any write |
| `server/finding_review_api.go` | the HTTP path passes the same field |
| `server/review_rows_test.go` | six tests over the row, the tier and the refusals |

## The rules the tests pin

1. A critique writes its row with the verdict, at least one kill condition and its
   evidence paths. A critique makes no tier claim, so its `tier` is `''` and the
   finding's tier does not move.
2. A validation that names a tier writes the row and moves the tier in one
   transaction. The row, the tier event and `findings.validation_tier` all agree.
3. A validation with no tier still writes its row; the lifecycle moves, the tier
   stays where it was. This is the pre-ladder behaviour, unchanged.
4. `approved` is refused on the review path like everywhere else: it is a human
   decision, no agent path reaches it, and the refusal leaves a violation row and
   no review row.
5. `specialist_validated` is refused from a validator: it is the finder's own
   assertion for a class its family owns.
6. A validator cannot skip `specialist_validated` and land straight on a proof
   tier; the ladder refuses the jump and writes nothing.
7. An unknown tier (`poc_verifed`) is refused before any write, so a typo never
   becomes a row.

## Why the tier column and not a JSON field

`gates` and `evidence` are free-form JSON and already carry the review's own
payload. The tier is a closed set the state machine decides on, and a value the
ladder will query (`WHERE tier='poc_verified'`). Putting it in JSON would make
every such query a string search over untyped rows.

## Shared code

This touches `db/finding_reviews.go`, `server/review_tools.go` and
`server/finding_review_api.go`, which are 016's review path, not 024's. The
changes are additive: a new nullable-in-practice column with a default, a new
optional argument, and a refactor of `writeTier` into a tx-scoped core plus the
same committing wrapper. No existing requirement changed, and no existing test
needed editing: `./db` (34.2 s), `./server` (67.9 s) and `./agent/...` all pass
with `VIRUSAI_PG_DSN` and `VIRUSAI_PG_HOME` set.

## Migration number

`0023`. `0020` is `0020_agent_wait_claim.sql` (#111), `0021` is
`0021_scope_source_delegated.sql` (#122) and `0022` is
`0022_finding_validation_tier.sql` (#118). This branch is based on the T030
stack, so it must merge after #118, which must merge after #122.

## What this does not do

No canary path (T032), no `replay_stable` labelling (T033), no negative-tier
paths (T034). The tool accepts a tier; the evidence each tier demands is the
next three tasks' work.

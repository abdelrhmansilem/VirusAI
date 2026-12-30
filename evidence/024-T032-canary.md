# 024 T032 - the poc_verified path

`poc_verified` is the strongest thing an automated tier can claim, and the whole
claim rests on one artifact: a canary the **owner** placed in their own
application. The decision (spec.md 5.2, O-02) is that VirusAI never generates a
canary and plants it in a system we do not own. That is a write outside our
authority, and it is the move that turns a scanner into an intruder.

## The parts

| Part | PR | What it adds |
|---|---|---|
| a | #139 | `canaries` table, `db/canary.go`: enrol, list, read, revoke |
| a | #140 | the operator routes: `POST /api/canaries`, `GET /api/canaries`, `POST /api/canaries/{id}/revoke` |
| b | this PR | the gate: `poc_verified` needs an enrolled canary and a gateway fetch, and a finding records why when it has neither |

## What the store refuses

- A host is a bare host. A URL is refused rather than parsed into one.
- A token shorter than 8 characters is refused. A guessable canary proves
  nothing: reaching it would not be evidence that the target is exploitable.
- An enrolment with no operator behind it is refused, and the row stores the
  authenticated principal, not a name the caller supplied.
- The same live canary cannot be enrolled twice. After a revoke it can, because
  re-creating the artifact makes it a new one.
- Revoking is a timestamp, not a delete: a canary that verified a finding stays
  readable after the owner takes it down, with who took it down and when.

## What the gate refuses

The review writer asks `canaryAllowsPoc` before the tier write, inside the same
transaction, and answers with a reason:

| Situation | What happens |
|---|---|
| a live canary, engine-wide or for this engagement | the tier moves to `poc_verified`, the field is cleared |
| no canary id | the review stands, no tier claim, the finding records "poc_verified needs the id of an owner-enrolled canary" |
| an id that was never enrolled | same, and the reason names the id |
| a revoked canary | same, and the reason carries the revocation time |
| a canary enrolled for another engagement | same, and the reason says so |

The last four are the point of the task. The alternative - quietly dropping the
claim and letting the finding sit at `specialist_validated` - would make the
finding look weaker than the evidence it had, and the operator would never learn
that the only thing missing was an enrolment. So `findings.poc_blocked_reason`
carries the reason, the review row is still written with `tier = ''`, and the
tool response says `poc_blocked_reason` instead of a tier.

The tool contract is separate from the store rule, because they answer different
questions. `validate_finding` refuses a `poc_verified` claim that does not name a
`canary_id` and a `gateway_evidence` path: the claim has to be made before the
store can judge it. The store then decides whether that canary may stand behind
that finding. `gateway_evidence` is recorded in the row as a `gateway_fetch`
evidence ref, so the fetch is part of the artifact rather than a sentence in a
verdict.

## Shared code

`db/finding_reviews.go` and `server/review_tools.go` are 016's review path. The
changes: `ReviewWrite` gained `CanaryID` and an out-field `PocBlocked`, and the
writer takes a pointer so the blocked reason can come back to the caller. That
pointer change is why four call sites in `db/finding_reviews_test.go` and
`db/finding_tool_test.go` now pass `&ReviewWrite{...}` - a one-character edit
each, no assertion changed.

`server/review_rows_test.go` (T031) now asserts `replay_stable` rather than
`poc_verified`, because `poc_verified` acquired a canary requirement in this PR.
The mechanism it tests is unchanged.

## Tests

`VIRUSAI_PG_DSN` and `VIRUSAI_PG_HOME` set for all of these; nothing skipped.

- `go test ./db -run TestCanary` - 5 pass (part a)
- `go test ./db -run 'TestPoc|TestReview'` - the gate and the existing review tests
- `go test ./db` whole package - ok 35.3 s
- `go test ./server -run TestValidatePoc` - 4 pass
- `go test ./server` whole package - ok 69.6 s
- `go test ./server -run 'TestCanary|TestNoAgentTool|TestOnlyThe'` - the operator
  routes and both tier guards
- `go build ./...` clean

## Migration numbers

`0024` (canaries) and `0025` (poc_blocked_reason). Main's newest is `0020`;
`0021` is #122's, `0022` is #118's, `0023` is #132's (T031).

## T032c - the gateway fetch becomes a record, not a claim

The first cut recorded the fetch as an evidence path the validator supplied. That
is a claim about a fetch, not a fetch: a path a caller typed proves that someone
can type. T032c closes it by cross-checking the guard's own audit log, which is
the only place a gated tool call is recorded.

The witness has to be all of these:

- a `guard_audit` row on the **finding's own task**, so a fetch made for another
  engagement cannot verify this finding;
- `action = 'allow'`, because a blocked call reached nothing;
- recorded **after the canary was enrolled**, because a fetch before the artifact
  existed cannot be a fetch of it;
- whose `command` **names the canary host**. This is the part that carries the
  weight: an allowed entry on its own only says that some gated tool ran.

Any of those failing refuses the tier claim with a reason that names the task and
the host, and the review itself still stands:

    no allowed guard_audit entry for task 12 after canary 4 was enrolled whose command reaches poc.example.test

A finding with no task has no guard record to witness anything, and is refused
for that reason rather than passing quietly.

## What this does not do

No `replay_stable` labelling (T033), no negative-tier paths (T034), no
`manual_review` gate test (T035).

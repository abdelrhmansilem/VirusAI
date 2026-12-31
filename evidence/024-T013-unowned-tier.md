# 024 T013 - an unowned class cannot reach specialist_validated

FR-003: a class with no owning family is unowned and cannot reach
`specialist_validated` until a family owns it.

## The gap this closed

T012 stopped a family role *recording* another family's class. The other end was
open: the `specialist_validated` claim. `db.decideTier` takes class ownership as a
parameter - deliberately, so `db` does not import the family manifest - and no
production caller computed it, so a claim only had to pass `true`.

No schema change was needed: an unowned class is already expressible
(`manifest.FamilyFor` returns `false` for it). What was missing was deriving the
answer and refusing on it.

## What derives it

- `agent.ClassOwnershipFor(role, class)` answers from the manifest, and **fails
  closed**: with no readable manifest nothing is shown to be owned.
- `agent.RequireTierClassOwnership(ctx, store, taskID, agentID, class)` is the
  call-time gate. It refuses a claim for a class the caller's family does not own -
  which includes every unowned class - and records the attempt as a hunt violation.
  The refusal names the owning family when there is one, and says the class has no
  owning family when there is not.

## Evidence

`server/unowned_tier_test.go` walks the path an agent would - manifest, gate, tier
machine - rather than asking the machine with a hand-written `false`:

| Check | Result |
|---|---|
| unowned class, every family role, `specialist_validated` | refused, refusal names the tier |
| the finding's tier after every refusal | unchanged (never moved) |
| recorded violations | one per attempt, for every family role |
| control: the role's own class | reaches `specialist_validated` |

`agent/family_ownership_test.go` covers the gate directly: unowned refused for every
role, another family's class refused with the owner named and the attempt recorded,
an owned class allowed and not recorded, and a manifest that cannot be read
refusing rather than allowing.

## Verification

`VIRUSAI_PG_DSN` was set for the db-backed test (no skip). `go build ./...`,
`gofmt -l .`, `go test ./agent/...` and the two new server tests all green.

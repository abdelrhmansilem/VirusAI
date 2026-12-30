# 024 T021 - the ledger submit path

**Change**, split across two pull requests because the first cut was 660 lines of logic in one
place and the review gate was right to refuse it:

- the store: `db/ledger.go` with `db/ledger_test.go`
- the endpoint: `server/ledger_api.go` with `server/ledger_api_test.go` and the route line

This file is the evidence for both, and the task row below covers both.

## The dedup key

`DedupKey(class, target, rootCause)` hashes the three, after normalising the class and root cause
to lower case with collapsed whitespace and the target with `normaliseKeyPart`, the same
normalisation the 019 tool finding key already uses, so `HTTPS://App.Example/login/` and
`app.example/login` are one target here too. The key carries a `cand:` prefix so it is never
mistaken for a `tool:` finding key in a log line.

The normalisation is deliberately narrow: it does not stem or reorder words. Two root causes that
differ in a word are two candidates, because a false merge drops a finding silently while a false
split is visible in the ledger and can be merged by a human.

## Why the logic sits next to the constraint

`SubmitCandidate` runs one transaction: `INSERT ... ON CONFLICT (dedup_key) DO NOTHING RETURNING
id`, then either uses that id (`new`) or reads the row that exists (`duplicate`), then writes the
submission row. Two actors arriving together therefore cannot create two candidates, and the test
below drives eight of them concurrently rather than trusting the reasoning.

## The endpoint

`POST /api/ledger/submissions` takes class, target, root_cause, evidence, actor, role and note.
It **derives** `owner_role` from the family manifest rather than accepting it from the caller: a
caller that could name its own owner could file a class under a family that does not own it, and
the ledger is what the report counts. An unowned class is accepted with an empty owner role, which
is the FR-003 case, and a manifest that cannot load is a 500 rather than a silent downgrade.
A body that cannot identify a candidate, or has no actor, is a 400 and writes no row.

## Acceptance: the 3-actor test

`VIRUSAI_PG_HOME` and `VIRUSAI_PG_DSN` were both set, against a local PostgreSQL 16.16.

```
$ go test ./db -run TestLedger -count=1 -v
--- PASS: TestLedgerThreeActorsOneCandidate (0.40s)
--- PASS: TestLedgerDoesNotMergeDifferentRootCauses (0.30s)
--- PASS: TestLedgerNormalisesText (0.40s)
--- PASS: TestLedgerConcurrentSubmissions (0.42s)
--- PASS: TestLedgerRefusesAnIncompleteSubmission (0.40s)

$ go test ./server -run TestLedger -count=1 -v
--- PASS: TestLedgerEndpointThreeActors (0.31s)
--- PASS: TestLedgerEndpointIgnoresAClaimedOwner (0.06s)
--- PASS: TestLedgerEndpointUnownedClassHasNoOwner (0.05s)
--- PASS: TestLedgerEndpointRejectsIncomplete (0.05s)
--- PASS: TestLedgerEndpointRejectsBadJSON (0.05s)
--- PASS: TestLedgerRouteIsMounted (0.05s)
```

The three-actor test asserts one candidate row, three submission rows in arrival order, outcomes
`new`, `duplicate`, `duplicate`, and that all three landed on the same candidate id, both at the
store and through the endpoint.

Whole packages with both variables set: `./db` ok in 26.5 s, `./server` ok in 65.0 s.

## What this does not do

No query by root cause (T022) and no view (T023). The ledger can be written and read by candidate
id; grouping is the next task's.

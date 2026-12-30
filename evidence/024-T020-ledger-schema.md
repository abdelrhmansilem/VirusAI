# 024 T020 - the candidate ledger schema

**Change**: `db/migrations/0019_candidates_ledger.sql` (new) and
`db/candidates_ledger_test.go` (new). Next free version after `0018` on `main` at the time of
writing; nothing else in this lane has a migration yet.

## Why two tables

Recon, a family specialist and the code auditor can all surface the same root cause. Without one
shared record the squad double-counts it and the report inflates. So a candidate is one row in
`candidates`, and every actor who submits it adds a row in `ledger_submissions` pointing at that
one candidate.

`dedup_key` is the stable identity: the same root cause on the same target in the same class
produces the same key. `UNIQUE` on that column is what makes "one candidate, three submissions"
true in the database rather than in a handler's memory.

`owner_role` carries the family role that owns the class, and is empty when no family owns it,
which is the FR-003 case. `state` starts at `candidate`: the ladder itself is S3's work, so this
migration provides the column and not the transitions.

## Acceptance: applies on a clean database and on an existing one

Every statement is `IF NOT EXISTS`, so re-running the file is a no-op and an existing database
keeps its rows.

```
$ VIRUSAI_PG_HOME=... VIRUSAI_PG_DSN=... go test ./db -run 'TestCandidates|TestLedgerSubmission' -count=1 -v
--- PASS: TestCandidatesLedgerMigrationShape (0.43s)
--- PASS: TestCandidatesDedupKeyIsUnique (0.31s)
--- PASS: TestLedgerSubmissionsFollowTheirCandidate (0.40s)
--- PASS: TestLedgerSubmissionNeedsACandidate (0.40s)
--- PASS: TestCandidatesLedgerMigrationIsIdempotent (0.40s)
--- PASS: TestCandidatesLedgerMigrationIsAdditive (0.00s)
ok  	github.com/abdelrhmansilem/virusai/db	1.946s
```

Each test runs against its own cluster started by `openBackfillTestDB`, so "clean" is a database
that has just had every migration applied in order, and the migration is recorded in
`schema_migrations` as version 19.

- **Shape**: the columns of both tables exist with the expected types, so a migration that stops
  applying fails here rather than at the first submission.
- **Dedup**: a second insert with the same `dedup_key` is refused, a different key is accepted.
- **Linkage**: three submissions on one candidate stay three rows, and deleting the candidate
  takes them with it (`ON DELETE CASCADE`).
- **No orphans**: a submission with a `candidate_id` that does not exist is refused.
- **Idempotent**: the file is applied a second time over a populated table, the row survives and
  the unique constraint still holds.

Whole package on this branch, `VIRUSAI_PG_HOME` and `VIRUSAI_PG_DSN` both set against a local
PostgreSQL 16.16: 305 pass, 0 fail, 0 skip, 24.6 s.

## What this does not do

No submit logic, no dedup key computation, no query. Those are T021 and T022; this PR gives them
the tables and the constraint they need, and nothing that would have to be undone.

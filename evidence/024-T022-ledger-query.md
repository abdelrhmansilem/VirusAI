# 024 T022 - the grouped ledger query

**Change**: `db/ledger_query.go` (new) with `ListLedgerByRootCause`; `server/ledger_query_api.go`
(new) serving `GET /api/ledger/candidates`; tests in `db/ledger_query_test.go` and
`server/ledger_query_api_test.go`.

## The response shape

```
{
  "groups": [
    {
      "root_cause": "the q parameter is concatenated",
      "candidates": [
        {
          "id": 1,
          "dedup_key": "cand:9f2c...",
          "class": "sqli",
          "target": "https://app.example/search",
          "owner_role": "family-injection",
          "state": "candidate",
          "evidence": ["evidence/req-1.txt"],
          "created_at": "2026-12-30T14:00:00Z",
          "updated_at": "2026-12-30T14:05:00Z",
          "submissions": [
            {"actor": "recon-a", "role": "recon", "dedup_outcome": "new", "at": "..."},
            {"actor": "family-injection-b", "role": "family-injection", "dedup_outcome": "duplicate", "at": "..."}
          ]
        }
      ]
    }
  ],
  "total_candidates": 3,
  "total_submissions": 4
}
```

Groups are ordered by root cause and candidates inside a group by creation, so two reads of an
unchanged ledger return the same document. An empty ledger is `"groups": []`, never `null`, so a
first-day view renders without special-casing. `evidence` is likewise always a list.

Two candidates can share a root cause when the same cause shows up on two targets. The query
groups them rather than merging them: merging is a judgement about whether two targets are the
same finding, and that belongs to a human reading the group.

A candidate with a blank root cause is grouped under the empty key rather than dropped, so the
totals always agree with the table.

## Acceptance: response shape documented

The shape above is also written as a comment at the top of `server/ledger_query_api.go`, next to
the handler, and `TestLedgerCandidatesShape` decodes the response into exactly that shape, so a
field rename fails the test rather than silently breaking the view that will read it in T023.

```
$ go test ./db -run 'TestLedgerGroups|TestLedgerEmpty|TestLedgerKeeps' -count=1 -v
--- PASS: TestLedgerGroupsByRootCause (0.43s)
--- PASS: TestLedgerEmpty (0.41s)
--- PASS: TestLedgerKeepsACandidateWithNoRootCause (0.31s)

$ go test ./server -run TestLedgerCandidates -count=1 -v
--- PASS: TestLedgerCandidatesShape (0.05s)
--- PASS: TestLedgerCandidatesEmpty (0.05s)
--- PASS: TestLedgerCandidatesRouteIsMounted (0.05s)
```

`VIRUSAI_PG_HOME` and `VIRUSAI_PG_DSN` were both set for every run above, against a local
PostgreSQL 16.16. Whole packages with both set: `./db` ok in 26.4 s, `./server` ok in 75.1 s.

The tests seed with plain inserts rather than through the submit path, so this task reads the
tables migration 0019 created and does not depend on T021's code landing first.

## What this does not do

No paging. The ledger is small by nature (one row per root cause per target) and a page can be
added when a real ledger makes it necessary; adding paging now would be a shape the view has to
carry for no reason. No view either: T023 renders this response.

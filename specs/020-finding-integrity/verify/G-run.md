# 020 verify — G-run

Date: 2026-12-30. Branch `docs/020-verify-gates` off main @ f1062d1.

Environment for every command below (named because a missing variable changes
what runs): `VIRUSAI_PG_HOME=/workspace/pgsql16`,
`VIRUSAI_PG_DSN=postgres://virusai@127.0.0.1:55433/virusaidocs?sslmode=disable`.

```
$ go test ./db -count=1
ok      github.com/abdelrhmansilem/virusai/db   30.957s

$ go test ./agent -count=1
ok      github.com/abdelrhmansilem/virusai/agent        14.775s

$ go test ./evidence -run 'TestEnforceRefusesBeforeWrite|TestShadowRecordsOnly|TestNotAssessedPolicy|TestValidQuoteWrites|TestGateErrorRefusesTheWrite|TestNoGateWritesUnassessed' -count=1
ok      github.com/abdelrhmansilem/virusai/evidence     2.027s
```

A `./db` run without `VIRUSAI_PG_HOME` does not skip: it fails with
"pgkit: PostgreSQL binaries not found", which is how the pgkit discovery fix was
found. A `./server` pass in a couple of seconds means its database tests skipped;
the real run takes about a minute.

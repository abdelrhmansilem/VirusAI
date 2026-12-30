# G-run — 018 agent-squad runtime: migration and graph store

Date: 2026-12-30
Branch: `feat/018-phase1-graph-store` (off `main` @ `7466d3c`)
Toolchain: `go version go1.26.10 linux/amd64`, PostgreSQL 16.2 (local, trust auth)

## What this gate covers

T-001 to T-004, phase 1 of the plan: the `0011_agent_graph.sql` migration
applies on a clean database and on an already-migrated one, and the store in
`db/agent_graph.go` round-trips nodes, parent edges, mailboxes and the
crash-safety snapshot (`TestGraphStoreRoundTrip`, T-003).

## Commands and results

| Gate | Command | Result |
|---|---|---|
| Clean DB | `go test ./db/ -run TestGraphStoreRoundTrip` on a freshly created database | PASS (0.27s) |
| Existing DB | the same test again on the already-migrated database | PASS (0.05s) |
| Objects | `select to_regclass(...)` and `pg_indexes` | 3 tables, 3 018 indexes present |

Raw output: `raw-run.out`.

## Note on the migration number

T-001 names `db/migrations/0010_agent_graph.sql`. `0010` is taken by
`0010_agent_squad.sql` (phase 016), so the graph migration landed as
`0011_agent_graph.sql`. The numbering is append-only and the file is otherwise
exactly the shape T-001 asks for: `agent_nodes`, `agent_messages`,
`agent_graph_snapshots`, the `(task_id, created_at)` and `(parent_id)` indexes
on nodes and the `(recipient, read_at, id)` pending index on messages.

## Where the database came from

The CI/sandbox image ships the PostgreSQL client only, so this run used the
server binaries from `io.zonky.test:embedded-postgres-binaries-linux-amd64`
16.2.0 (the same distribution the desktop packaging fetches), `initdb` on a
temp directory, listening on 127.0.0.1:55432, and `VIRUSAI_PG_DSN` pointing at
it. Nothing in the repository was changed to make the tests run.

## Verdict

PASS for T-001, T-002, T-003 and T-004. The migration is idempotent on both a
clean and a populated database, and every store method T-002 names has a
round-trip assertion behind it.

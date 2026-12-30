---
owner: 018 lane (T-030)
created: 2026-12-30
status: blocked
---

# G-ship

Gate question: can this phase ship to the operator without a claim it cannot
back?

## What ships

- `db/migrations/0011_agent_graph.sql` — additive only: three new tables
  (`agent_nodes`, `agent_messages`, `agent_graph_snapshots`) and their indexes.
  It applies on a clean and on an already-migrated database (`G-run.md`).
- The six squad tools, reachable only through the 016 role manifest's `squad`
  family, which is capability-gated to roles carrying `manage`.
- The read-only graph page at `/function/agent-graph` and the authenticated
  `GET /api/tasks/{id}/agent-graph` endpoint (`G-build.md`, `G-auth.md`).

## Rollback

- Unbind the `squad` family from the roles: the tools disappear from every
  manifest and the runtime stops being reachable. No schema change is required.
- The migration is additive and leaves existing tables untouched, so a rollback
  of the code alone is safe; dropping the three tables would lose only graph and
  mailbox history.

## What is NOT proven, and must not be claimed

- **Two real workers running planner rounds** (T-026, open). The coordinator is
  tested with real database rows and real goroutines, but not with two live
  worker loops behind a stub provider.
- **SC-005** (the graph view showing the same counts as the database during a
  live run): the endpoint and the page are tested, the live-run comparison is not.
- **T-031** (the critic gate): the independent pass overturned both claims, the
  repair is in review, and the sign-off is the critic's to give. Until it does,
  the phase's two headline claims are "fixed and under review", not "signed".

## Known limitations that ship

- The host gate is a per-task flag: a squad child inherits its parent's
  `TargetGate` setting, and with it off that child has no host gate at all. A
  product decision, recorded in `spec.md`.

## Verdict

**BLOCKED.** The code, the migration and the tools are shippable and reversible,
but T-026, SC-005 and the T-031 sign-off are open, and none of them may be
implied as done by shipping the rest.

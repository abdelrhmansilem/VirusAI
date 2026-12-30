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

- **SC-005** (the graph view showing the same counts as the database during a
  live run): the endpoint and the page are tested, the live-run comparison is not.
  T-026 proves the runtime's effects on real rows, not that the page's numbers
  equal the database's during that same run.
- **T-031** (the critic gate): signed off by the critic on merged `main` - a
  re-pass on the merged tree, not on a patch. Four defects the same passes
  raised afterwards are fixed in their own PRs (#164, #167, #168, #170) and are
  recorded in order in a separate note; they are not part of that sign-off.

## Known limitations that ship

- The host gate is a per-task flag: a squad child inherits its parent's
  `TargetGate` setting, and with it off that child has no host gate at all. A
  product decision, recorded in `spec.md`.

## Verdict

**BLOCKED.** The code, the migration and the tools are shippable and reversible,
but SC-005 is still open and may not be implied as done by shipping the rest.
T-026 and the T-031 sign-off are no longer blockers (see below).

## Update 2026-12-30: T-026 closed

T-026 is done and on `main` (PR #156). `server/squad_integration_test.go::TestSquadTwoWorkersFiveVerbs`
runs two real `agent.Worker` loops and drives all five verbs - spawn, message, wait, completion, stop -
through the real gates (threat model, operator-derived scope), asserting the effects on real rows: the
child's messages land in the parent's inbox and the node status follows the run. No sleeps, no
assertions on internal state that the runtime does not write.

Its note (`specs/018-agent-squad-runtime/verify/T-026.md`) states the limit instead of hiding it: the
test drives the workers directly, so the engine's own admission of a stub provider is not exercised.
Issue #157 records that gap as a harness limitation with the readiness gate named.

That leaves SC-005's live-run comparison and the T-031 sign-off as the only two blockers on this gate.


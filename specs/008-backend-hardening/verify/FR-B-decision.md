---
owner: builder
created: 2026-11-17
updated: 2026-11-17
status: complete
---

# FR-B decision — adopted PostgreSQL cluster lifecycle (VAI-DB-03)

## Outcome (named): **B1 — stop the adopted cluster on exit**

`(*Cluster).Stop` now stops **every** cluster this engine is connected to, including one
adopted from a crashed earlier process. The engine is the lifecycle owner of the cluster it
uses; a crash → adopt → normal quit must not leave a detached postmaster bound to the port.

## Why B1, and why B2 is not acceptable here

B2 is permitted only if adopted clusters are **genuinely owned by a separate supervisor** that
can be **named literally** (plan §3 FR-B, plan §8 risk "FR-B outcome left ambiguous", spec
Edge Cases FR-B). No such supervisor exists in this codebase:

- The pre-fix `Stop()` comment named "some other process (an earlier engine, or the operator's
  own psql)". An earlier engine that crashed is **dead**, not a running supervisor; `psql` is
  an interactive client that does **not** stop clusters. Naming either as the shutdown owner
  would be exactly the unnamed/"some other process" case the plan declares a failed gate.
- PostgreSQL is launched with `pg_ctl … start` (detached) by this engine itself
  (`pgkit.go` `start()`, lines 216-223). There is no service manager, systemd unit, scheduler,
  or wrapper process in the repo that owns adopted clusters.

Therefore B2 would require inventing a supervisor, which the plan forbids. B1 is also the
spec- and plan-preferred real fix ("B1 — preferred", plan line 89).

## Code changes (smallest diff that satisfies the contract)

File: `pgkit/pgkit.go` (current HEAD `8cc53c4`).

1. `(*Cluster).Stop` (now lines 136-153): removed the `|| c.adopted` early return. The nil
   receiver guard is kept. The existing command runs for adopted and fresh clusters alike:
   `pg_ctl -D <DataDir> -m fast -w stop`.
2. `(*Cluster).Stop` doc comment rewritten to state the `adopted → stopped` contract directly:
   this engine is the lifecycle owner, the adopted flag only affects port reporting, and a
   crash → adopt → normal quit must not leave an orphan postmaster (cites FR-B / US2).
3. `Start` doc comment (lines 68-71) corrected: it previously said "Stop is a no-op when the
   cluster was adopted", which would have been a lower-level comment overriding the spec
   contract. No comment now overrides `adopted → stopped`.
4. `cmd/virusai/main.go`: **unchanged**. The deferred `cluster.Stop()` (lines 102-106) already
   runs unconditionally on normal quit, and `Adopted()` is still used for the log line
   (lines 108-112), as the plan requires. No stop/log wiring change was needed.

Explicitly **not** changed: `Start()`'s adopt-vs-init decision (lines 98-107) and the
`ensureDatabase` error-path guard (lines 117-122). The code fix is confined to `Stop()`.

## Note on the port assertion (`c.port()`, not `c.cfg.Port`)

`port()` (lines 251-265) reads the listen port from `postmaster.pid`; an adopted cluster may
listen on a different port than `cfg.Port`. Accordingly, verification captures `c.Port()`
**while the cluster is running**, then asserts that listener is gone after `Stop()`. (After a
successful `Stop`, `postmaster.pid` is removed and `port()` falls back to `cfg.Port`, so the
real port must be captured before quitting.) Attack 2 in `FR-B.md` proves this: adopted
cluster on 18895 with `cfg.Port=18894`, `c.Port()==18895`, and 18895 is released after quit.

## Fresh-stop control (must not regress)

Recorded in `FR-B.md`: a fresh cluster started on 18892 (harness CONTROL) and on 8892 (live
run1) was stopped by `Stop()` with `Adopted()==false`, listener gone in both cases.
`go build ./...` and `go test ./pgkit` are green.

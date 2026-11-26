# Implementation Plan: Agent Squad Runtime

**Feature Branch**: `018-agent-squad-runtime` | **Spec**: `spec.md` | **Created**: 2026-11-22
**Status**: ready for implementation; blocked until 014, 016 and 017 are closed.

## Technical Context

- Language: Go 1.x, existing engine module `github.com/abdelrhmansilem/virusai`.
- Persistence: existing PostgreSQL cluster, new numbered migration `db/migrations/0010_agent_graph.sql`.
- Tool layer: `actool.CoreTool` via `ToolSet.writeTool` in `agent/tools.go`; catalog seeds in `agent/toolcatalog.go`.
- UI: existing Vite + React SPA under `web/src`, served by the engine.
- Tests: Go tests beside the package; use `skipWithoutDSN(t)` for DB-backed tests and the existing harness in `server`.
- No new runtime dependency, no Docker, no Python.

## Port manifest (Strix @ a1ccf77)

| Strix source | VirusAI target | Mode | Note |
|---|---|---|---|
| `core/agents.py:25-38` | `agent/graph.go` status constants | PORT | Copy the 7 statuses and the active/terminal sets as Go consts |
| `core/agents.py:41-53` | `agent/graph.go` AgentRuntime | NATIVE | Replace Session/asyncio.Task with run/task ids and a context channel |
| `core/agents.py:56-684` | `agent/coordinator.go` | NATIVE | Same methods; Go channels + `sync.Mutex` instead of `asyncio.Lock` |
| `tools/agents_graph/tools.py:118-166` | `viewAgentGraph()` | NATIVE | Same output shape, plus HTTP mirror |
| `tools/agents_graph/tools.py:170-270` | `sendMessageToAgent()` | NATIVE | Same 4 params and result codes |
| `tools/agents_graph/tools.py:294-490` | `waitForAgents()` | NATIVE | Same default 300 s and single-wait rule |
| `tools/agents_graph/tools.py:495-606` | `createAgent()` | NATIVE | Add role + scope params; depth and duplicate checks |
| `tools/agents_graph/tools.py:610-751` | `agentFinish()` | NATIVE | Same completion payload; filed ids read from 016 tables |
| `tools/agents_graph/tools.py:755-` | `stopAgent()` | NATIVE | Graceful cancel + descendant cascade |
| `core/execution.py:391,1156` | `spawnChild` / `startChildRunner` | NATIVE | Reuse the existing worker loop instead of a new SDK |
| `core/runner.py:254-259` | budget policy in `agent/budget.go` | NATIVE | Keep existing cost ledger; add pause/resume policy |

## Constitution check

- Principle I: no installer or startup change. Green.
- Principle II: FR-004 enforces subset scope on every spawn; FR-005 keeps the one-gate invariant. Green.
- Principle III: completion reports and graph rows are evidence records, not assertions. Green.
- Principle IV: no upstream code copied; Apache notice only needed for the PORTed status table, record it in NOTICE.
- Principles V and VI: graph view inside the shell; snapshots contain no keys. Green.

## Project structure

```
db/migrations/0010_agent_graph.sql      new tables and indexes
db/agent_graph.go                       store interface and implementations
agent/graph.go                          node/status/scope types and constants
agent/coordinator.go                    graph state, mailboxes, wait/wake, stop, budget park
agent/graph_tools.go                    the six CoreTools
agent/graph_snapshot.go                 JSON snapshot write/restore
agent/graph_test.go                     lifecycle, depth, subset, resume tests
agent/graph_tools_test.go               tool contract tests
server/graph_api.go                     authenticated graph endpoint
server/graph_api_test.go                endpoint and auth tests
web/src/pages/AgentGraph.tsx            tree view (place beside existing agent pages)
NOTICE                                  Apache-2.0 attribution line for the ported table
```

## Implementation order

1. Migration and store. add `agent_nodes`, `agent_messages`, `agent_graph_snapshots`; indexes on `(task_id,parent_id)` and `(recipient,read_at)`. Verify `go build` and a migration-up test on a clean DB.
2. Graph core. status transitions, subset check, depth check, duplicate-task check, snapshot write/restore. Unit tests with an in-memory store first, then DB-backed tests.
3. Tools. Register the six tools in `toolcatalog.go`; role manifests decide which roles see them (manager gets all, workers get `agentFinish` and `viewAgentGraph` only). Test that a worker cannot call `createAgent` unless its role has `manage`.
4. Coordinator wiring. Connect tool handlers to the existing worker loop; implement wake/interrupt via a per-agent channel; implement single-wait and idle timeout. Test with two real workers, not mocks.
5. Lifecycle and budget. stop/cascade, budget pause/resume, terminal notices. Test the budget policy both ways.
6. HTTP and UI. one endpoint returning the snapshot; a read-only tree page with status counts. No controls that change state in v1 except stop, which is operator-only and audited.
7. Gates and evidence. write `verify/G-*.md` files using the same pattern as phase 014.

## Test plan

- Unit: status set, subset math, depth, duplicate, skill cap, message priority ordering, single-wait.
- DB: insert/spawn/restore snapshot; mailbox persistence; cascade stop updates all descendants.
- Security: role cannot spawn with a wider scope; worker cannot call manager-only tool; graph endpoint requires auth and project scope.
- Integration: 3-level tree with real workers and a stub provider; deterministic completion reports.
- Regression: `go test ./...` and `tsc --noEmit` must stay green.

## Risk mitigations

- Deadlock on wait: bounded timeout and a hard ceiling; exactly one wait per turn; wake is a channel send, never a poll.
- Runaway spawn: depth 3, duplicate-task check, per-agent turn cap and run budget before 019 enables reactive spawning.
- Context explosion from `inherit_context`: pass a bounded summary of parent history, not the raw transcript.
- Status collision with 016: agent node status is about the agent lifecycle; finding status stays in 016's event table. Never reuse one column for both.

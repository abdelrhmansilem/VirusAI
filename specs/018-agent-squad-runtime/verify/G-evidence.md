---
owner: 018 lane (T-030)
created: 2026-12-30
status: green
---

# G-evidence

Gate question: does every squad action leave the row the phase promises — a
completion report the parent can consume, an audit row per tool call, a terminal
notice when a child ends without one, and a mailbox that drains once?

## Commands

From the repository root, with `VIRUSAI_PG_HOME=/tmp/pgsql` and
`VIRUSAI_PG_DSN=postgres://postgres@127.0.0.1:55432/virusai?sslmode=disable`
(PostgreSQL 16.2 in this sandbox — the DB tests skip without the DSN, so these
ran for real):

```
go test ./server/ -run 'TestAgentFinishPostsCompletionToParent|TestToolCallsAreAudited|TestTerminalNoticeWhenTaskEndsWithoutCompletion' -count=1 -v
go test ./agent/ -run 'TestConsumePendingDrainsInPriorityOrder|TestSnapshotRestore' -count=1 -v
```

## Observed output (verbatim)

```
=== RUN   TestAgentFinishPostsCompletionToParent
--- PASS: TestAgentFinishPostsCompletionToParent (0.13s)
=== RUN   TestTerminalNoticeWhenTaskEndsWithoutCompletion
--- PASS: TestTerminalNoticeWhenTaskEndsWithoutCompletion (0.13s)
=== RUN   TestToolCallsAreAudited
--- PASS: TestToolCallsAreAudited (0.12s)
PASS
ok  	github.com/abdelrhmansilem/virusai/server	0.438s
=== RUN   TestConsumePendingDrainsInPriorityOrder
--- PASS: TestConsumePendingDrainsInPriorityOrder (0.05s)
=== RUN   TestSnapshotRestore
--- PASS: TestSnapshotRestore (0.05s)
PASS
ok  	github.com/abdelrhmansilem/virusai/agent	0.123s
```

Raw copy: `raw-evidence.out`.

## What each row proves

| Row | Where it is written | Pinned by |
|---|---|---|
| Completion report (`type=completion`, structured payload with result summary, findings count, open items, filed report ids) | `agent_messages`, delivered to the parent by `agent_finish` | `TestAgentFinishPostsCompletionToParent` |
| Terminal notice when a child task ends without a completion report | `agent_messages` to the parent, plus the node moved to `failed` | `TestTerminalNoticeWhenTaskEndsWithoutCompletion` |
| One audit row per squad tool call, refusals included (`outcome=refused` + reason code) | `activity` via `toolaudit.Wrap` | `TestToolCallsAreAudited`, `TestRefusedSpawnIsAuditedWithReasonCode`, `TestThreatModelRefusalIsAuditedWithReasonCode` |
| Mailbox drains once, in priority order | `agent_messages.read_at` | `TestConsumePendingDrainsInPriorityOrder` |
| Graph snapshot restores parked agents with their mailboxes | `agent_graph_snapshots` | `TestSnapshotRestore` |

## Verdict

**GREEN** for the evidence rows the phase promises. Not covered here: the two
worker loops end to end (T-026, open) and the operator's graph view against a
live run (SC-005) — both are named in `G-ship.md` as unproven.

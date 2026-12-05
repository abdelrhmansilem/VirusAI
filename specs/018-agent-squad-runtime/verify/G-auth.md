# G-auth — 018 agent-squad runtime

Date: 2026-12-05
Branch: `release/0.2.0-beta` (HEAD `fda527b` + the 018 working tree)
Environment: isolated PostgreSQL 15 cluster on `127.0.0.1:8795`
(`VIRUSAI_PG_DSN=postgres://virusai@127.0.0.1:8795/virusai?sslmode=disable`). The
installed production cluster on 8792 was not touched.

## Claim under test

Phase 018 adds one HTTP surface and six model tools. Neither widens authority:

1. The six squad tools are granted only to roles carrying the `manage`
   capability. A finder / reviewer / reporter role must not receive
   `create_agent`, `send_message_to_agent`, `wait_for_agents`,
   `view_agent_graph`, `agent_finish` or `stop_agent` — and editing its
   `tool_families` row must not promote it.
2. Both new HTTP routes sit behind the global JWT middleware; an anonymous
   request is refused before the handler runs.
3. The operator stop route cannot be used to stop a node of a different task,
   and the caller is fixed to `operator` server-side (the browser cannot claim
   to be an agent node).
4. Every accepted operator stop is written to the activity log with
   `actor="operator"`; if that audit write fails the request fails.

## Evidence

Command:

```
$env:VIRUSAI_PG_DSN='postgres://virusai@127.0.0.1:8795/virusai?sslmode=disable'
go test ./server -run 'TestWorkerCannotSpawn|TestCriticToolListHasNoExploitationTools|TestRootCannotAgentFinish|TestToolCallsAreAudited|TestAgentGraphAPI|TestAgentGraphStopAPI|TestSquadSpawnChildTask|TestSquadThreeRolesManifestMatch|TestAgentGraphRequiresAuth' -count=1 -v
```

Result (real, trimmed to the verdict lines; full output in `raw-gates.out`):

```
--- PASS: TestAgentGraphAPI (0.81s)
--- PASS: TestAgentGraphStopAPI (0.66s)
--- PASS: TestAgentGraphRequiresAuth (0.62s)
--- PASS: TestRootCannotAgentFinish (0.63s)
--- PASS: TestToolCallsAreAudited (0.64s)
--- PASS: TestSquadSpawnChildTask (0.66s)
--- PASS: TestSquadThreeRolesManifestMatch (0.70s)
--- PASS: TestCriticToolListHasNoExploitationTools (0.72s)
--- PASS: TestWorkerCannotSpawn (0.96s)
PASS
ok      github.com/abdelrhmansilem/virusai/server   8.785s
```

What each assertion covers:

| Assertion | Test | Mechanism |
|---|---|---|
| manager receives all six squad tools | `TestWorkerCannotSpawn` | `manifestForRole` grants `squad` to roles with `manage` |
| finder roles never receive them | `TestWorkerCannotSpawn` | capability gate strips `squad` regardless of `tool_families` |
| editing the role row does not promote a finder | `TestWorkerCannotSpawn` | `UPDATE roles ... array_append(...,'squad')` then assert refusal |
| the run tool list drops them for a finder | `TestWorkerCannotSpawn` | `filterToolsForRun` on a `recon` run |
| root cannot call `agent_finish` | `TestRootCannotAgentFinish` | server-side root refusal |
| every squad tool call is audited | `TestToolCallsAreAudited` | tool audit sink |
| anonymous access to both routes | `TestAgentGraphRequiresAuth` | 401 for GET, POST and the `/api/v1` alias |
| cross-task stop refused | `TestAgentGraphStopAPI` | 404 when the node's `task_id` differs from the path |
| stop is audited as operator | `TestAgentGraphStopAPI` | activity row `worker='operator' tool='operator_stop_agent'` |

## Residual risk (explicit)

- The product has no per-project ACL today: one operator JWT owns every task.
  The scoping boundary for this phase is therefore the task id, not a project
  grant. This is stated in G-scope as well rather than implied.
- `t.Store == nil` returns 503 on the stop route before any mutation; the audit
  row is a precondition, not a best effort.

## Verdict

PASS for the 018 surfaces. No path was found by which a non-manager agent or an
unauthenticated client can spawn, message or stop a node.
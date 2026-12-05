# G-scope — 018 agent-squad runtime

Date: 2026-12-05
Branch: `release/0.2.0-beta` (HEAD `fda527b` + the 018 working tree)
Environment: isolated PostgreSQL cluster on `127.0.0.1:8795`.

## Claim under test

The graph cannot be used to reach outside the task it belongs to, and spawning
cannot exceed the coordinator's declared limits:

1. `spawn` refuses a child whose scope is not a subset of the parent's.
2. depth is capped at 3 and skills at 5 per agent.
3. a duplicate task (same goal) is refused.
4. `wait_for_agents` is single-wait-per-turn with an honest `timed_out`.
5. stop cascades leaves-first and refuses self-stop.
6. snapshot/restore re-applies parked agents only.
7. `GET /api/tasks/{id}/agent-graph` returns only that task's nodes; an unknown
   task is a 404.
8. `POST /api/tasks/{id}/agent-graph/stop` refuses a node that belongs to a
   different task.

## Evidence

Graph core (agent package):

```
$env:VIRUSAI_PG_DSN='postgres://virusai@127.0.0.1:8795/virusai?sslmode=disable'
go test ./agent -run 'TestSpawnHappyPath|TestSpawnSubsetScope|TestSpawnDepthLimit|TestDuplicateTask|TestSkillCap|TestSingleWait|TestWaitDelivered|TestSendRefusals|TestCascadeStop|TestSnapshotRestore|TestGraphView' -count=1 -v
```

Real output (full copy in `raw-graph-core.out`):

```
--- PASS: TestSpawnHappyPath (3.65s)
--- PASS: TestSpawnSubsetScope (0.53s)
--- PASS: TestSpawnDepthLimit (0.41s)
--- PASS: TestDuplicateTask (0.41s)
--- PASS: TestSkillCap (0.39s)
--- PASS: TestSingleWait (1.49s)
--- PASS: TestWaitDelivered (0.52s)
--- PASS: TestSendRefusals (0.42s)
--- PASS: TestCascadeStop (0.42s)
--- PASS: TestSnapshotRestore (0.42s)
--- PASS: TestGraphView (0.55s)
ok      github.com/abdelrhmansilem/virusai/agent    12.501s
```

HTTP scope (server package), from the G-auth run:

```
--- PASS: TestAgentGraphAPI (0.96s)        # unknown task -> 404, tree only lists this task
--- PASS: TestAgentGraphStopAPI (0.86s)    # cross-task node -> 404, cascade stops child+grandchild, root untouched
--- PASS: TestSquadSpawnChildTask (0.83s)  # a spawn creates a real child task with the requested role
```

`TestAgentGraphStopAPI` asserts, in order: a node of task B addressed through
task A's path is 404; an unknown node id is 404; an empty id is 400; a cascade
stop of the middle node marks exactly the middle node and its descendant
`stopped` and leaves the root `running`.

## Project scope — honest statement

015 introduced projects, but the product has no per-project authorization: the
single operator JWT sees every project. The API therefore enforces the task
boundary (and the node-belongs-to-task boundary), which is the real security
boundary in this build. There is no project grant to check, and no check was
faked to satisfy the wording of T-027.

## Verdict

PASS for task-level scoping and spawn limits. Project-level grants are not part
of this build; recorded here so a future multi-operator feature does not assume
they exist.
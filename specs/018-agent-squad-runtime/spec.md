# Feature Specification: Agent Squad Runtime - graph, messaging and lifecycle

**Feature Branch**: `018-agent-squad-runtime`
**Created**: 2026-11-22
**Status**: Spec complete - implementation not started, no code written
**Input**: Port Strix v1.7.1 agent orchestration into the VirusAI Go engine as a native runtime on top of phase 016.

## Why this phase exists

Phase 016 specifies roles, delegation, finding states and separated review. It does not specify how a live tree of agents actually runs. Today a run is a single planner/worker loop; `spawn_task` creates a task but carries no parent edge, no mailbox, no completion contract, no per-agent lifecycle and no graph view. The manager cannot ask "who is still working, who is waiting, what came back" without parsing free text.

Strix solves exactly this with a coordinator and five tools: `create_agent`, `send_message_to_agent`, `wait_for_agents`, `view_agent_graph`, `agent_finish`, plus `stop_agent`. Its actual contracts are in `strix/tools/agents_graph/tools.py:118-777` and its state machine in `strix/core/agents.py:25-684`. This phase ports the design natively so it shares VirusAI's scope gate, tool audit and PostgreSQL sessions.

## Scope

In scope:

- An agent graph persisted per task: id, parent, name, role, status, task, skills, scope subset, budget counters.
- `create_agent(name, task, role, skills, inherit_context, scope)` returning a structured child descriptor with an 8-character id.
- `send_message_to_agent(target_agent_id, message, message_type, priority)` with a persistent mailbox and interrupt semantics.
- `wait_for_agents(reason, timeout_seconds)` that blocks once and returns on any message; default 300 s.
- `view_agent_graph()` returning an indented tree plus status counts, and the same graph over HTTP for the UI.
- `agent_finish(result_summary, findings, open_items, success, report_to_parent, final_recommendations)` returning a structured completion report with filed report ids.
- `stop_agent(target_agent_id, cascade, reason)` with graceful stop and descendant cascade.
- Lifecycle states `running`, `waiting`, `completed`, `stopped`, `crashed`, `failed`, `budget_paused`, with active/terminal sets.
- Per-agent turn cap, run-level turn and cost budget, budget stop/pause/resume, and idle-wait timeout with bounded auto-resume.
- A read-only Agents Graph view in the embedded web UI.

Out of scope:

- New tool families (014 owns them); new roles (016 owns them); finding state transitions (016 owns them).
- Docker, Python, the OpenAI Agents SDK, or a second LLM runtime.
- Strix's TUI and viewer SPA. The view here uses the existing React shell.
- A scheduler or unattended overnight runs.

## User Scenarios and Testing

### User Story 1 - The manager builds a nested squad (Priority: P1)

The operator gives a scope. The root agent decomposes it, checks the graph for duplicate coverage, and spawns focused children that run in parallel. Each child gets exactly one job, a role, 1-3 skills and a scope that is a subset of the parent's.

Why: without a parent edge and a structured child descriptor, delegation is a free-text task and the manager cannot reason about coverage.

Independent test: start a local task, call `create_agent` three times with distinct skills, assert three child rows with the correct parent and a tool manifest matching each role.

Acceptance scenarios:

1. Given a root agent in `running` state, when `create_agent` is called with a valid role and 2 skills, then a child row is created with an 8-char id, the caller as parent, status `running`, and the returned object contains id, name, skills and parent id.
2. Given an existing child with the same task string, when `create_agent` is called again, then the call is refused with the duplicate agent id.
3. Given a child scope wider than the parent's, when the spawn is attempted, then it is refused and a scope violation event is recorded.
4. Given more than 5 skills requested, when `create_agent` is called, then it is refused with the maximum and the requested count.
5. Given a depth limit of 3, when a level-3 agent calls `create_agent`, then it is refused with the reason `max_depth`.

### User Story 2 - Messages and waits replace polling (Priority: P1)

A parent that needs a child's result sends a query, then issues exactly one `wait_for_agents`. A message from any agent resumes it. A message to a busy agent interrupts its current turn so the next model call sees it.

Why: polling loops waste turns and leave agents asleep while their work is done.

Independent test: spawn a child, send a query, call `wait_for_agents` with a 5 s timeout, have the child message back, and assert the parent resumes before the timeout with the message content in its context.

Acceptance scenarios:

1. Given a message sent to a `running` agent, when it is delivered, then the agent's mailbox contains it and the running turn is flagged for interruption.
2. Given a parent calling `wait_for_agents` twice in one turn, when the second call executes, then it returns immediately without waiting and records a `duplicate_wait` warning.
3. Given a target in `completed` state in a headless run, when `send_message_to_agent` is called, then it returns `not_delivered` with the target status and does not create a mailbox entry.
4. Given no message within the timeout, when the wait expires, then the parent resumes with an explicit `timed_out` result and the agent status becomes `waiting` with wait kind `agents`.

### User Story 3 - Completion is structured, not prose (Priority: P1)

A child finishes with `agent_finish`. The parent receives a completion report containing the original task, success flag, result summary, findings, open items, recommendations and the ids of reports actually filed. The finding text in `findings` is narrative only and never registers a finding.

Why: 016 FR-012 requires the manager to consume a structured result; prose hand-offs are exactly what allows a finding to vanish between agents.

Independent test: have a child file one report then call `agent_finish`; assert the parent inbox message has type `completion`, `filed_report_ids` has one entry, and `findings_count` matches the narrative list.

Acceptance scenarios:

1. Given a subagent, when it calls `agent_finish`, then its status becomes `completed` and a completion message is delivered to its parent.
2. Given the root agent, when it calls `agent_finish`, then the call is refused and the valid tool name `finish_scan` is returned.
3. Given a child that never sent a completion report, when it reaches a terminal state, then a terminal notice is sent to the parent so no one waits forever.
4. Given open items the child could not resolve, when it finishes, then they are carried in `open_items` and surfaced in the coverage gaps view.

### User Story 4 - Lifecycle, stop and budget are observable (Priority: P2)

The operator can see the live tree, its states and counts. An off-track child can be stopped with descendants. When the run budget is exhausted, agents park instead of crashing and can be resumed or cancelled.

Why: reactive spawning without hard caps burns the entire provider quota in minutes on this machine.

Independent test: run with a 3-agent tree, stop the middle node, assert it and its descendants become `stopped`; set a low budget, assert `budget_paused` and that resume restarts only parked agents.

Acceptance scenarios:

1. Given a tree, when `view_agent_graph` is called, then the output is an indented tree with status per node and a summary with total and per-status counts.
2. Given a node with descendants, when `stop_agent(cascade=true)` is called, then descendants are stopped leaves-first.
3. Given budget exhaustion with policy `pause`, when an agent is about to make an LLM call, then its status becomes `budget_paused` and no call is made.
4. Given policy `stop`, when the budget is exhausted, then no new calls are made and the run ends with a budget reason recorded.

### Scope and wait semantics (as implemented after the T-031 critic pass)

The scope claim is only worth what the code enforces, so these are the rules the
implementation now follows:

- A node's effective scope is its own declared rows, or — when it declares none —
  the run's `task_scope` host rows. "No scope on the node" means "inherit the
  run's", never "admits anything".
- A child that inherits is stored with the RESOLVED rows, so an intermediate node
  with `{}` or `[]` can no longer become an unconstrained parent one hop down.
- A spawn whose parent belongs to another task is refused (`cross_task_parent`): a
  coordinator owns exactly one task's graph, and the scope that must be enforced
  is the spawning task's own.
- Wildcards are refused: `*.example.com` is every subdomain, which is a widening
  in disguise.
- CIDR containment is real containment: a host or a narrower network inside the
  parent's network is admitted, one outside it is refused. This replaces the
  earlier base-address-only check, which admitted exactly one address per network.
- `wait_for_agents` blocks at most once per TURN, not once per delivery: the guard
  is released when the turn ends, and a claim on the node row (`wait_kind`) makes
  it hold across coordinator instances.

### Known limitations

- The host gate is a per-task flag: a squad child inherits its parent's
  `TargetGate` setting, and with it off there is no host gate for that child at
  all. Turning it on for every child is a product decision, not a bug fix, so it
  is recorded here rather than changed.

### Edge Cases

- A message to self is refused; the agent is told to use a private note or a lifecycle tool.
- A child crashes mid-turn: status `crashed`, parent gets a terminal notice, run is not marked complete while active agents remain.
- An agent waits on a peer that finished: the timeout returns with a `target_terminal` hint and suggests spawning a new agent.
- Resume from disk: the graph snapshot restores parent edges, statuses and pending mailboxes; in-flight turns are not resumed, only parked ones.
- A role is deleted mid-run: the child keeps its copied role snapshot, same as 016.
- Two validators disagree: unchanged from 016, stricter verdict wins until QA resolves.

## Requirements

### Functional Requirements

- FR-001: An `agent_nodes` table MUST persist id, task_id, parent_id, name, role_key, status, task, skills JSON, scope JSON, turn_count, cost, created_at, finished_at, and a copied role snapshot.
- FR-002: Statuses MUST be exactly `running`, `waiting`, `completed`, `stopped`, `crashed`, `failed`, `budget_paused`. Active set is `running`, `waiting`, `budget_paused`; terminal set is `completed`, `stopped`, `crashed`, `failed`.
- FR-003: `create_agent` MUST require name, task and a known role; MUST default `inherit_context=true`; MUST cap skills at 5 and prefer 1-3; MUST reject duplicate task strings and depth above 3.
- FR-004: A child's scope MUST be a strict subset of the parent scope. The check is server-side, before the child row is written, and a refusal MUST be recorded as evidence in the tool audit trail — the same row every tool call already writes — carrying `outcome=refused` and a machine-readable reason code (`scope_widening`), not a separate event table: one home per fact, and the refusal stays queryable ("how many escalation attempts were refused this run") rather than being prose in a detail field.
- FR-005: Every tool call in this phase MUST go through the existing `ToolSet` wrapper so actor, target and outcome are audited. No direct call bypasses it.
- FR-006: `send_message_to_agent` MUST accept message types `query`, `instruction`, `information`, `completion`, and priorities `low`, `normal`, `high`, `urgent`. Messages are persisted in `agent_messages` with id, sender, recipient, type, priority, body, created_at, read_at.
- FR-007: Delivering a message to a running agent MUST mark its turn interruptible; delivering to a parked agent MUST wake it; delivering to a terminal agent in headless mode MUST fail with `not_delivered`.
- FR-008: `wait_for_agents(reason, timeout_seconds)` MUST default to 300 seconds, MUST enforce a hard ceiling, MUST block at most once per turn, and MUST return on the first delivered message or on timeout with a distinct reason code.
- FR-009: `view_agent_graph` MUST return an indented tree with the caller marked, plus counts by status, and MUST be mirrored by an authenticated HTTP endpoint for the UI.
- FR-010: `agent_finish` MUST be refused for the root agent. It MUST write a completion message with result_summary, findings, open_items, recommendations, success and the ids of findings filed by that agent.
- FR-011: A terminal agent that did not post a completion report MUST cause a terminal notice to be sent to its parent.
- FR-012: `stop_agent` MUST support graceful stops (current turn finishes and saves) and MUST cascade descendants leaves-first when `cascade=true`. Stopping self is refused.
- FR-013: Every agent MUST have a per-turn cap and a run-level budget. On exhaustion the behaviour follows a configured policy `stop` or `pause`. `pause` parks all active agents as `budget_paused` and requires an explicit resume with an optional new limit.
- FR-014: An agent waiting with no message for longer than the idle timeout MUST be re-checked at most 3 times, then surfaced as a stall to its parent. It MUST NOT spin.
- FR-015: A graph snapshot MUST be written after every status change and every message, and MUST restore parent edges, statuses, wait kinds and pending mailboxes on resume. In-flight LLM calls are not restored.
- FR-016: The manager MUST NOT need to parse free text to know what came back; every completion is the structured object from FR-010.
- FR-017: Child context inheritance MUST copy the parent's input history as background, never its tool permissions. Tool permissions come from the role snapshot.
- FR-018: The run is complete only when no agent is in an active status. A terminal child with unresolved `open_items` MUST appear as a coverage gap, not as a clean area.

### Key Entities

- Agent node: id, parent, role snapshot, status, task, skills, scope, counters.
- Message: id, sender, recipient, type, priority, body, timestamps, read state.
- Completion report: success, summary, findings, open items, recommendations, filed report ids.
- Graph snapshot: versioned JSON of nodes, edges, statuses, wait kinds, mailboxes.
- Budget state: run limit, spend, policy, parked agents, resume epoch.

## Success Criteria

- SC-001: A scripted run creates a 3-level tree; every child's role manifest matches its role and its scope is a subset of its parent's.
- SC-002: A message to a waiting agent resumes it within 1 second; a second wait in the same turn returns immediately.
- SC-003: 100 percent of completed children have a structured completion message; zero parents parse free text.
- SC-004: A stop with cascade leaves no active descendants; a budget pause leaves no LLM calls after the pause point.
- SC-005: The graph view shows the same node count and statuses as the database in a live run.
- SC-006: Resume from snapshot restores node count, edges and pending messages exactly; no in-flight turn is double-executed.

## Assumptions

- 016 role registry and 014 tool families exist and are addressable by key.
- PostgreSQL sessions from 004 are the persistence layer; no new database technology.
- The UI shell from 009/011 is available for the graph view.

## Dependencies and gates

- Depends on: 014 (tool families), 015 (project/task ids), 016 (roles and finding states), 017 (scope gate blockers closed).
- Depended on by: 019, 020, 021.
- Gates: G-build, G-run, G-auth (child cannot escalate tools or scope), G-scope (subset matrix), G-evidence (completion rows and audit rows), G-ship.

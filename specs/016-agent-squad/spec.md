# Feature Specification: Agent Squad - manager, specialists, and separated review

**Feature Branch**: `016-agent-squad`

**Created**: 2026-11-19

**Status**: Approved 2026-11-19 as a planning baseline - implementation not started, no code written

**Input**: the main agent must be a manager with sub-agents, each with its own job, all able to use every platform capability for a full security test from planning through reporting.

## Why this phase exists

A hierarchy already exists: `mainagent` delegates to `planner`, which spawns `worker` intents, and `reporter` and `retester` exist as prompt-only agents (`agent/promptcatalog.go`). What does not exist is a role:

- Roles are prompt text plus an ad-hoc tool seed in `agent/toolcatalog.go`. Nothing in the data says "this agent may find but may not validate".

- A finding has no lifecycle state a second agent can be held to. `update_finding_report` can overwrite a report from any agent.

- There is no review record: no row saying who checked a candidate, what they tried, and what would have killed it.

- Delegation is `spawn_task(title, prompt)`. It carries no role, no scope and no deliverable, so the manager cannot compose a squad.

The result is a product that can run a test but cannot defend its own answer. This phase makes the squad structural: a role registry, a delegation contract, and a finding state machine that forbids self-validation.

## Scope

**In scope**

- A role registry: name, prompt template, allowed tool families, capabilities (`find`, `validate`, `report`, `manage`).

- Seeded roles: manager, recon, webapp, api, mobile, cloud, reporter, critic, validator, qa.

- `delegate(role, goal, scope, done_when)` returning a task id, with the role tool set applied to the child.

- A finding state machine with explicit transitions and an actor check.

- Review rows: critic and validator verdicts with evidence paths and a kill-condition field.

- A coverage matrix per task so the manager can see what has and has not been tested.

**Out of scope**

- The tool families themselves (phase 014 supplies them).

- Project data model (phase 015).

- Skill curation (phase 005 addendum), though roles declare which skills they prefer.

- Multi-user review, external reviewer assignment, billing.

- Autonomous scheduling across projects.

## User Scenarios and Testing

### User Story 1 - The manager composes a squad (Priority: P1)

The operator states a target and scope. The manager creates a plan, delegates recon, then delegates class-specific testing to the roles the plan names, and reads their results.

**Why this priority**: without delegation the manager is a single agent with a long prompt.

**Independent Test**: give a local target; assert the created tasks carry the expected roles and that each child tool manifest matches its role.

**Acceptance Scenarios**

1. **Given** a scope, **When** the manager calls `delegate(recon, ...)`, **Then** a child task exists with role `recon` and a tool manifest containing `fs_*`, `proxy_*`, `browser_*` but not `validate_finding`.

2. **Given** a delegated task, **When** it finishes, **Then** the manager receives a structured result: candidate ids, evidence paths, coverage, open questions.

3. **Given** a role that does not exist, **When** `delegate` is called, **Then** the call is refused with the list of known roles.

### User Story 2 - A finder cannot validate its own finding (Priority: P1)

**Independent Test**: a worker creates a candidate; the same worker attempts `validate_finding`; the call is refused; a different agent with role `validator` succeeds and writes a review row.

**Acceptance Scenarios**

1. **Given** a candidate owned by agent A, **When** A calls any transition beyond `candidate`, **Then** the transition is refused and recorded as an attempted violation.

2. **Given** a `critic` role, **When** it reviews, **Then** it can only write `critique` rows, never `validated`.

3. **Given** a `validator` role, **When** it replays, **Then** it writes a verdict with a replay artifact and the two gates it ran.

### User Story 3 - Evidence survives a hand-off (Priority: P1)

**Independent Test**: finder attaches a request and response; critic reads them without re-running the test; validator re-runs only the replay step; the report cites the same exchange ids.

**Acceptance Scenarios**

1. **Given** a candidate, **When** the finder finishes, **Then** it must have at least one evidence artifact or it cannot leave `draft`.

2. **Given** a hand-off, **When** the critic opens the candidate, **Then** it sees the exact tool calls, exchange ids and paths, without the finder in the loop.

3. **Given** a reportable finding, **When** the reporter writes it, **Then** the text references the validated review row, not the candidate.

### User Story 4 - Coverage is visible (Priority: P2)

The manager can answer "what did we test" per asset and per class, not just "what did we find".

**Independent Test**: a task records class-by-asset rows with `tested`, `not_applicable`, `blocked`; the manager view sums them.

**Acceptance Scenarios**

1. **Given** a completed task, **When** the manager reads coverage, **Then** every in-scope asset has a row per class with a state and a reason.

2. **Given** a class marked `blocked`, **Then** the reason names the blocker and the report states the gap.

### Edge Cases

- A deterministic scanner produces a hit: it enters as `candidate` with actor `tool`, and still needs a validator.

- Two validators disagree: the stricter verdict wins until a `qa` role resolves it, and both rows are kept.

- A validator finds the finding already fixed by the owner: verdict `rejected` with reason `remediated`, evidence attached.

- A role is deleted while a task is running: the task keeps its copied role snapshot.

- A candidate with no task id (imported): cannot be validated until it is attached to a task.

## Requirements

### Functional Requirements

- **FR-001**: A `roles` table MUST exist: `name`, `prompt_key`, `capabilities` (a set of `find`, `validate`, `report`, `manage`), `tool_families`, `active`. Seeded, editable, no prompt hard-coded in Go for a new role.

- **FR-002**: `delegate(role, goal, scope, done_when)` MUST create a child task carrying the role, copy the role tool manifest, and return the task id.

- **FR-003**: A finding MUST have an explicit state: `draft`, `candidate`, `critiqued`, `validated`, `rejected`, `reported`. Transitions are event-sourced rows, not a mutable column only.

- **FR-004**: The state machine MUST enforce separation: an agent that appears as `found_by` on a finding cannot perform `critiqued`, `validated` or `rejected` on it. A tool-level check, with a test.

- **FR-005**: `critique_finding` MUST be callable only by a role with `validate` capability, and MUST require at least one `what_would_kill_it` item plus a verdict of `survives` or `broken`.

- **FR-006**: `validate_finding` MUST be callable only by a role with `validate` capability, MUST require a replay artifact, and MUST write two named gates with their result: `replay` (the finding reproduces from a clean session) and `impact` (a named principal, a named resource and a consequence). A third gate, `control_diff`, is recorded when a control request exists.

- **FR-007**: A finding MUST NOT reach `reported` without a `validated` review row; the reporter path MUST refuse it otherwise.

- **FR-008**: Every finding MUST carry `found_by`, `validated_by`, `project_id` (through its task) and its evidence artifact list.

- **FR-009**: Coverage MUST be recorded per task as `(asset, class, state, reason)` with states `tested`, `not_applicable`, `blocked`, `untested`.

- **FR-010**: A deterministic tool finding MUST enter as `candidate` with actor `tool` and follow the same review path; no bypass flag.

- **FR-011**: Attempted violations of FR-004 MUST be recorded as `violation` events and surfaced to the operator.

- **FR-012**: The manager MUST receive a structured delegation result and MUST NOT need to parse free text to know what came back.

### Key Entities

- **Role**: a named capability set with a prompt and an allowed tool family list.

- **Delegation**: parent task, child task, role, goal, scope, done-when.

- **Finding event**: finding id, from state, to state, actor, role, reason, evidence refs, timestamp.

- **Review**: finding id, stage (critique or validation), verdict, gates, evidence refs, reviewer agent.

- **Coverage row**: task id, asset, class, state, reason.

## Success Criteria

- **SC-001**: A scripted run creates a squad of at least three roles and every child manifest matches its role.

- **SC-002**: A self-validation attempt is refused and produces a violation event; the second-agent validation succeeds.

- **SC-003**: 100 percent of findings in `reported` state have a validated review row and at least one evidence artifact.

- **SC-004**: Coverage sums equal the number of in-scope assets times the number of planned classes, with no unattributed bucket.

- **SC-005**: A critic can evaluate a candidate without re-running the exploitation step, proven by the tool-call log of that task.

## Assumptions

- Tool families from 014 exist and are bindable by name.

- The operator is the final authority; the squad proposes, it does not submit anywhere.

- Prompts remain in `agent_prompts`; a role references a prompt key instead of embedding text.

## Dependencies and gates

- **Depends on**: 014 (tool families), 015 (`project_id` and per-project findings).

- **Depended on by**: 005 addendum (skills declare which roles prefer them).

- **Gates**: G-build, G-run, G-auth (role cannot escalate its own tools), G-scope (delegated scope is a subset), G-evidence (review rows and artifacts), G-ship.

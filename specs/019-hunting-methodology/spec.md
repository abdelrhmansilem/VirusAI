# Feature Specification: Hunting Methodology - shared model, scan modes and validation chains

**Feature Branch**: `019-hunting-methodology`
**Created**: 2026-11-22
**Status**: In progress (2026-12-31). The tick list understates it: 3 of 27 tasks are ticked, but the code behind most of Phase 1-4 is on main - scan modes (`agent/scan_modes.go`), chain enforcement (`agent/hunting_gate.go`), the threat model store and tools (`db/threat_model.go`, `server/threat_model_tools.go`) with its read API (`server/threat_model_api.go`) and Threat model tab, notes and todos (`server/notes_tools.go`), and the prompt port (`agent/root_directive.go`). What is genuinely open: `Coverage.tsx` (T025 second half), the T026 gate, and the tick list itself, which was never updated as the work landed.
**Input**: Port Strix v1.7.1's hunting method (threat model, scan modes, role discipline, coverage reconciliation) into VirusAI prompts and tools.

## Why this phase exists

018 gives the squad a runtime and 016 gives it roles and finding states. Neither says what a good hunt looks like. Today five agents can derive five different attacker models, start testing before the surface is mapped, report a scanner hit without a PoC, and leave `needs_follow_up` coverage rows unresolved at finish.

Strix encodes the missing method in three places: `skills/coordination/root_agent.md`, the `<multi_agent_system>` and `<vulnerability_focus>` sections of `agents/prompts/system_prompt.jinja:244-434`, and the threat-model / coverage / notes tools. This phase ports that method as prompts plus a small set of Go tools. It deliberately does not copy Strix's "2000+ steps, never give up" rule: VirusAI has a budget and a deadline, and the constitution requires bounded work.

## Scope

In scope:

- A threat-model artifact per target per run: `get_threat_model`, `save_threat_model`, `amend_threat_model`, with attributed append-only amendments.
- A mandatory ordering: white-box derives the model from source before traffic; black-box runs recon first, then writes a partially inferred model, then starts hunters.
- Four scan modes: `quick`, `standard`, `deep`, `diff`, each with an explicit time box, target class priority and skip list.
- A root orchestration contract: the root delegates all target-touching work; it may read scope, config, reports and graphs but may not run scanners or send payloads.
- A per-finding chain: discovery agent, validation agent, reporting agent. Only the reporting role may file. Every validation must carry a working PoC and a replay.
- Specialist rules: one job per agent, 1-3 related skills, max 5, no generic agents, no duplicate tasks, check the graph before spawning.
- Coverage reconciliation before finish: list `needs_follow_up` rows, update in place, and carry unresolved gaps into the report.
- Small supporting tools: notes, todo, think, web search.

Out of scope:

- Writing new vulnerability playbooks (005B imports them).
- Changing the finding state machine (016 owns it) or the report schema (020 owns it).
- A new prompt framework; prompts stay in `agent_prompts` and the existing renderer.
- Strix's sandbox tool list, Caido proxy tools, or its interactive `wait_for_user` loop.

## User Scenarios and Testing

### User Story 1 - One shared threat model per run (Priority: P1)

Before hunters start, the run has one model per target. A white-box run derives it from source; a black-box run writes an inferred model from recon and lets agents amend it with attribution. Before finish, the root reads the model and folds amendments into the body.

Why: without a shared model, findings from different agents cannot be reconciled and "trusted boundary" means different things to each one.

Independent test: start a run with two targets, assert two models exist; have one agent amend a boundary, assert the amendment carries the agent id and is appended, and that the final report contains the folded body.

Acceptance scenarios:

1. Given a white-box target with a repository, when the root starts, then a threat model is required before any hunter agent is spawned.
2. Given a black-box target, when recon finishes, then a model is written even if incomplete, with inferred statements marked as inferred.
3. Given an agent that discovers a new reachable boundary, when it calls `amend_threat_model`, then an attributed addendum is appended and the original body is unchanged.
4. Given pending amendments at finish, when the root reads the model, then the finish call is refused until they are folded or explicitly marked accepted with a reason.
5. Given a repository path in a model, when it is stored, then it is resolved through the one workspace root and kept relative.

### User Story 2 - Scan modes are selectable and bounded (Priority: P1)

The operator chooses quick, standard, deep or diff. The mode controls which phases run, the time box and the skip list. Diff mode restricts white-box work to changed files.

Why: Strix's default is deep and effectively unbounded; on this hardware that exhausts the budget before any finding is validated.

Independent test: run the same local target in quick and deep modes with a stub provider; assert quick performs no exhaustive enumeration and finishes inside its time box.

Acceptance scenarios:

1. Given mode `quick`, when the run starts, then only rapid orientation and high-impact classes are scheduled and exhaustive subdomain and directory enumeration are absent from the tool-call log.
2. Given mode `diff` in a CI checkout, when the run starts, then white-box work is limited to changed files and full history is available to compute the diff.
3. Given mode `deep`, when the run starts, then the full phase list is scheduled and the run-level budget still caps it.
4. Given a mode that is not one of the four, when the run starts, then it is refused with the list of valid modes.

### User Story 3 - Every finding has a three-step chain (Priority: P1)

A discovery agent finds a candidate. It cannot file it. It spawns a validation agent that must produce a PoC and a replay. Only after validation does a reporting agent file the finding. Scanner output enters as a candidate and follows the same chain.

Why: this is the practical meaning of 016's "finder never validates" and Strix's "validation is mandatory".

Independent test: create a candidate; assert `report_finding` is refused from the finder, allowed from the reporter only after a validation row with a replay artifact exists.

Acceptance scenarios:

1. Given a candidate from a worker, when the same worker calls `report_finding`, then the call is refused and a violation event is written.
2. Given a candidate, when a validator produces a PoC and a clean-session replay, then a validation row exists with both gates recorded.
3. Given a candidate without a validation row, when the reporter calls `report_finding`, then it is refused.
4. Given a deterministic scanner hit, when it is ingested, then it is stored as `candidate` with actor `tool` and follows the same chain.

### User Story 4 - Coverage gaps are reconciled at finish (Priority: P2)

Before finish, the root lists all `needs_follow_up` rows. Each is either assigned to a new agent or resolved in place with `update_coverage`. Unresolved gaps are stated in the final report rather than implied clean.

Why: an absent finding is not evidence of a clean target; this is the direct bridge from Strix's coverage tool to VirusAI's existing ledger.

Independent test: plant one `needs_follow_up` row, call finish, assert the call is refused until the row is updated or explicitly accepted with a reason; then assert the accepted gap appears in the report.

Acceptance scenarios:

1. Given a `needs_follow_up` row, when `list_coverage` is called, then it appears with surface, risk area, owner and reason.
2. Given a duplicate entry for the same surface and risk class, when `update_coverage` is called, then the existing row is updated and no second row is created.
3. Given unresolved gaps at finish, when the root finishes, then the final report names each gap.
4. Given a class marked `ruled_out`, when the report is rendered, then it is counted as examined and not as a gap.

### User Story 5 - Notes, todo and research stay inside the run (Priority: P2)

Agents keep attributed notes, a shared todo list and a private think channel. Web search is available through the existing egress rules and never bypasses the target gate.

Why: Strix's coordination depends on these small artifacts; without them agents repeat discovery and lose handoff context.

Acceptance scenarios:

1. Given two agents, when one creates a note, then the other can list and read it with authorship visible.
2. Given a note update by a non-author, then an attributed edit is appended and the original is not overwritten silently.
3. Given a web search request, then it goes through the existing egress controller and is audited like any other tool call.

### Edge Cases

- Threat-model target string aliases a host and a repository: identity is normalised to one key; ambiguous names are refused.
- An agent amends a model after its own report was filed: the amendment is kept; the report is not silently rewritten.
- A scan mode time box expires mid-chain: the chain is recorded as incomplete, not as validated.
- A validator finds the issue already fixed: verdict `rejected` with reason `remediated` and evidence.
- Coverage rows from an external tool importer: they use the same surface/risk key and cannot create a parallel ledger.
- Web search returns a URL inside the scope: it is still not a target request until a gated tool sends it.

## Requirements

### Functional Requirements

- FR-001: A `threat_models` table MUST store run id, normalised target key, body Markdown, created_at, updated_at. Amendments MUST be append-only rows with agent id, addendum and created_at.
- FR-002: `get_threat_model(target)` MUST return body and amendments, or a `not_found` result that names the target key. It MUST NOT create a model implicitly.
- FR-003: `save_threat_model(target, content)` MUST validate required sections and MUST replace body only; it MUST clear amendments only when the caller explicitly folds them.
- FR-004: `amend_threat_model(target, addendum)` MUST append with the caller's agent id and MUST NOT overwrite the body.
- FR-005: A run MUST NOT spawn hunter agents before a model exists for each target. The check is tool-level and recorded in the activity log.
- FR-006: Four scan modes MUST be data-driven: `quick`, `standard`, `deep`, `diff`. Each declares phases, time box, allowed classes and skip list. Adding a mode is a data change, not a Go change.
- FR-007: Diff mode MUST derive changed files from the existing workspace root and full git history; when history is unavailable it MUST refuse rather than scan everything.
- FR-008: The root system prompt MUST state that all target-touching work is delegated, including quick probes, and MUST be rendered only for roles with `manage` capability.
- FR-009: Hunter prompts MUST include the shared model body and amendments, the selected mode and the agent's assigned single job.
- FR-010: A discovery agent MUST NOT be able to call `report_finding` or any validation transition. The check is role-capability based and is shared with 016.
- FR-011: A validation agent MUST record a PoC artifact and a clean-session replay artifact before its verdict can be `confirmed`.
- FR-012: Only a role with `report` capability MAY file a finding, and only after FR-011 is satisfied.
- FR-013: Agent specialisation MUST be enforced at spawn: 1-3 skills preferred, 5 maximum, no duplicate task string, and a graph check first. This reuses 018 FR-003.
- FR-014: `list_coverage`, `update_coverage` and `record_coverage` MUST write to the existing `coverage_ledger` store. No second ledger table.
- FR-015: For a duplicate surface and risk class, `update_coverage` MUST update the existing entry. Creating a second row for the same key is a defect.
- FR-016: `finish_scan` MUST refuse while any `needs_follow_up` row exists unless each has an explicit acceptance reason recorded by the operator or root.
- FR-017: Notes MUST be attributed, append-only on edit, and scoped to the run. Todo items MUST have owner, state and target surface.
- FR-018: `think` MUST be private to the calling agent and MUST NOT enter the shared notes or the report.
- FR-019: Web search MUST use the existing egress controller, MUST be audited and MUST NOT be treated as a target request.
- FR-020: Strix's persistence language ("2000+ steps", "never give up") MUST NOT be copied verbatim. The prompt MUST say to persist within the run's budget and deadline and to pivot when a path is exhausted.

### Key Entities

- Threat model: run, target key, body, amendments.
- Scan mode: name, phases, time box, classes, skip list.
- Validation chain: candidate id, discovery agent, validation agent, reporting agent, PoC artifact, replay artifact.
- Coverage entry: surface, risk class, outcome, owner, reason.
- Note / todo: run-scoped attributed artifacts.

## Success Criteria

- SC-001: 100 percent of completed runs have one threat model per in-scope target, with amendments folded or explicitly accepted.
- SC-002: A run in quick mode stays within its time box and contains no exhaustive enumeration tool calls.
- SC-003: 100 percent of filed findings have a distinct discovery, validation and reporting agent, and a replay artifact.
- SC-004: Zero duplicate coverage rows for the same surface and risk class in a scripted run.
- SC-005: `finish_scan` is refused when a `needs_follow_up` row is open, and the refusal names the row.
- SC-006: A worker's attempt to file a finding is refused and recorded as a violation event.

## Assumptions

- 016 roles expose `manage`, `find`, `validate`, `report` capabilities.
- 018 provides `createAgent`, graph check and completion reports.
- The existing prompt renderer supports Jinja-like conditionals or an equivalent Go template path; if not, the plan must add a small renderer, not a new framework.

## Dependencies and gates

- Depends on: 016 (roles, states), 018 (graph), 014 (gated tools), 005A (skills by role).
- Depended on by: 020 (report chain), 022 (diff mode).
- Gates: G-build, G-run, G-auth (role capability enforcement), G-scope (threat-model paths and web search), G-evidence (chain rows and coverage rows), G-ship.

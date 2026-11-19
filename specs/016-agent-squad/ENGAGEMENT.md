# 016 Agent Squad - engagement record

Owner: chief (this session). Execution: builder subagents. Started: 2026-11-19.

## Scope lock

Deliver phase 016 exactly as specified in spec.md, planned in plan.md, and split into
T-01..T-07 in tasks.md: role registry, delegation contract, finding state machine with
separation of duties, critic/validator review rows, and the coverage matrix. Nothing outside
this phase.

## Decision: start now (not wait for 014)

Evidence checked against the repo before branching:

- 015 prerequisite already merged: db/migrations/0008_project_task_link.sql adds
  tasks.project_id at base commit 9cca74e. A finding gets its project through its task,
  so no new findings.project_id column is needed.
- 014 adds NO migration (its worktree virusai-014-sec-fixes stops at 0006). Migration
  number 0009 is free - no collision with the parallel agent.
- 016 security core needs only family names as data plus the existing spawn_task path in
  server/orchestration.go. 014 supplies concrete tools later; 016 defines the contract.
  This is a dependency on an interface, not on unmerged code.
- speckit CLI exists (specify.exe), but the specs are already in Spec Kit form, so no
  scaffolding is needed.

Owner authorized full implementation on 2026-11-19. The frozen no-code baseline is lifted
for 016 only.

## Isolation (multi-agent constraint)

- Dedicated worktree: D:\Temp\opencode\virusai-016, branch virusai-016, base 9cca74e.
- Main tree had 10 uncommitted files and three other active worktrees (002 cert-pin,
  005 notes, 014 sec-fixes). None of them are touched.
- Base commit MOVED mid-setup from 1a31098 to 9cca74e (parallel agent committed the 002
  fix). This worktree is pinned to 9cca74e; deltas in other trees are not assumed stable.
- No merge into virusai until the owner says so.

## Invariants (PLAN-2026-11-19 section 4)

1. One root - no second workspace path resolver.
2. One gate - every target-bound action passes the existing gate; no new host check.
3. One auditor - every tool call writes its activity row.
4. Finder is not validator - one transition function, tool and HTTP paths, no bypass flag.

## Task graph

| Task | Scope | State |
|---|---|---|
| B1 | T-01 + T-03 + DB half of T-05: migration 0009, roles, finding state, coverage tables, seeds | DONE (green, reviewed) |
| B1b | harden CanTransition with FR-003/005/006/007 prerequisites + broader evidence count | DONE (reviewed, green) |
| B2a | T-02: role manifest + delegate tool + scope/depth caps + structured result | DONE (reviewed, G-scope fix green) |
| B2b | T-04 + server half of T-05: review tools, report guard, HTTP path, coverage view | DONE (reviewed, green) |
| T-06 | verification notes, one per gate, captured command output | DONE (6 notes in verify/) |
| T-07 | QA against every FR and SC, end-to-end local run | SHIP (QA re-gate 2026-11-19 20:03, see QA.md) |

## Gates

G-build / G-run / G-auth (self-validation refused, manifest absence proof) / G-scope (child
cannot widen) / G-evidence (no reported finding without validation row + artifact) /
G-ship (one clean end-to-end run). A red gate blocks the line.

## Out of bounds

- No changes in the main tree or the other three worktrees.
- No prompt text for a new role hard-coded in Go; roles reference a prompt key.
- No SQL write to a finding state outside db/finding_state.go.
- No bypass flag, no admin override tool, no automatic pass for an untested coverage row.
- No claim in verify notes without captured command output.


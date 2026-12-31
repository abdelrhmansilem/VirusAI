# Feature Specification: Project Context - one project, one root, one truth

**Feature Branch**: `015-project-context`

**Created**: 2026-11-19

**Status**: In progress (2026-12-31). 8 of 8 tasks ticked, but the indexer is neither wired into the server nor implemented: `internal/context/` holds a package doc, type declarations and a test helper, with no loader, index or query function, no `Test` functions (one benchmark file only), and nothing in the repository imports it - CI reports the package as "no tests to run". The CHANGELOG records it as complementary to the DB-layer work and not yet wired. The tick list says done; the code does not exist, and this line says so rather than repeating the tick list.

**Input**: the dashboard must follow the active project; the AI must see the project files; the Workspace page must move into the IDE.

## Why this phase exists

The product has two competing containers. `projects` owns sessions and memory facts; `tasks` owns exploration, findings, traffic and the agent runs. Nothing links them:

- `tasks`, `findings`, `conversations`, `activity` and `assets` carry **no `project_id`**. Migration `0007` is the last one; every `project_id` in the schema belongs to phase 004 tables.

- The UI hides the gap instead of closing it. `web/src/stores/project-store.ts` merges `api.projects()` with `api.tasks()` into one list, and `selectProject` calls `api.setActive(String(p.id))`, which is `POST /active`, the **active-task** endpoint (`web/src/lib/api/tasks.ts:148`). A project id is sent as a task id.

- `dashboard/page.tsx` reads `api.findings()`, `api.stats()` and `api.tasks()` with no filter, so the dashboard cannot change when the project changes: there is nothing to filter on.

- Files live on three roots: `/api/workspace/*` resolves against `s.m.dir` (`server/workspace.go`), the IDE Files pane resolves against the desktop `workspaceRoot` or `project.workspace_root` (`desktop/src/main/fsbridge.ts`), and an agent session resolves against `tasks/<taskID>`. The AI reads the engine work dir; the operator edits the project folder.

This phase makes the project the single context: every row that belongs to an engagement says which project it belongs to, every file surface resolves to one root, and the dashboard reads the active project.

## Scope

**In scope**

- `tasks.project_id` (nullable for legacy, backfilled) and a delete guard matching the existing `confirm_sessions` pattern.

- A single workspace-root resolver used by the HTTP workspace API, the agent file tools, the Bash working directory and the IDE bridge.

- Project-scoped reads: findings, stats, activity, tasks, traffic, assets.

- `GET /api/projects/{id}/overview` for the dashboard.

- Dashboard reads the active project; an explicit "All projects" mode keeps the global view.

- Fix `project-store`: a project is not a task. `selectProject` activates the project and, separately, the active task that belongs to the project.

- Remove the `/function/workspace` page and its navigation entry. The HTTP API **stays** (web-mode file access depends on it) and is re-rooted.

- Upload, download and delete move into the IDE Files pane as controls.

**Out of scope**

- Agent tool surface (phase 014). This phase only provides the resolver and the data link that 014 uses.

- Agent roles and review gates (phase 016).

- Skill curation (phase 005 addendum).

- Multi-user projects, project sharing, per-project secrets.

- Renaming or renumbering any existing phase.

## User Scenarios and Testing

### User Story 1 - Switching project changes the dashboard (Priority: P1)

The operator has two engagements. Switching from A to B changes the dashboard counters, the findings list, the activity feed and the traffic summary.

**Why this priority**: this is the literal complaint. Without it the project switcher is decoration.

**Independent Test**: create two projects, give each one task with one finding, switch, compare every dashboard number against a direct SQL count.

**Acceptance Scenarios**

1. **Given** two projects with different findings, **When** the operator activates B, **Then** every dashboard counter equals the B SQL count and the A findings are absent from the list.

2. **Given** the "All projects" mode, **When** it is selected, **Then** the dashboard shows the union and labels it as global.

3. **Given** a project with no tasks, **When** it is activated, **Then** the dashboard shows zeros, not the previous project numbers and not an error.

---

### User Story 2 - One file root for operator and AI (Priority: P1)

The operator picks a folder for the project. The Files pane, the terminal, the workspace HTTP API and the agent file tools all read and write that folder.

**Why this priority**: the AI seeing a different disk than the operator is the root cause of "the AI cannot see my files".

**Independent Test**: put a sentinel file in the project root, then read it through (a) the Files pane, (b) `GET /api/workspace/read`, (c) the agent file tool, (d) `Bash pwd`. All four see the same file and the same absolute root.

**Acceptance Scenarios**

1. **Given** an active project with `workspace_root`, **When** any file surface reads `notes/scope.md`, **Then** it reads `<workspace_root>/notes/scope.md`.

2. **Given** a path that escapes the root (`../..`, absolute, symlink), **When** any surface requests it, **Then** the request is refused with one identical error shape.

3. **Given** a project without `workspace_root`, **When** a file is requested, **Then** the resolver falls back to the task work dir and the UI states which root is in use.

---

### User Story 3 - The Workspace page is gone and nothing breaks (Priority: P2)

The standalone Workspace page is removed. File management still works in the IDE, and web mode (no Electron) keeps working through the HTTP API.

**Why this priority**: it removes the second mental model, but only after the first two stories make the IDE pane complete.

**Independent Test**: run the web build without Electron; open the IDE Files pane; list, read, write, upload, download and delete. Then confirm `/function/workspace` is gone and the sidebar has no entry.

**Acceptance Scenarios**

1. **Given** the web build, **When** the Files pane opens, **Then** it lists the project root through the HTTP API (the existing `virusai.ts` fallback), not `s.m.dir`.

2. **Given** the packaged desktop build, **When** the Files pane opens, **Then** it lists the same root through the FsBridge.

3. **Given** the old route, **When** it is requested, **Then** it is gone and no link points to it.

---

### User Story 4 - Deleting a project cannot orphan evidence (Priority: P2)

Deleting a project that still owns tasks is refused unless the operator confirms the exact task count, the same way sessions already work.

**Independent Test**: project with 3 tasks, `DELETE` without `confirm_tasks` returns 409 with the real count; a wrong number returns 409; the exact number returns 200 and the tasks keep their rows with `project_id` set to NULL.

**Acceptance Scenarios**

1. **Given** a project with N tasks, **When** delete is called with `confirm_tasks != N`, **Then** the request is refused and nothing is deleted.

2. **Given** the same project, **When** delete is called with `confirm_tasks == N`, **Then** the project row is deleted and the tasks survive with `project_id = NULL`.

### Edge Cases

- Two projects, one active-task pointer: activating a project must not silently point the engine at another project task.

- A task imported from an old database with `project_id = NULL`: it appears in "All projects", in no project, and never in the wrong one.

- A project whose `workspace_root` was deleted from disk: the resolver reports the missing root instead of falling back silently.

- Windows path casing and device prefixes: one normalisation function, no ad-hoc `filepath.Clean`.

- A finding whose `task_id` is NULL (legacy): excluded from project counts, included in global counts, and counted in an explicit `unattributed` bucket so totals still add up.

## Requirements

### Functional Requirements

- **FR-001**: `tasks` MUST gain a nullable `project_id BIGINT REFERENCES projects(id) ON DELETE SET NULL` in a numbered migration, with an index on `(project_id, created_at DESC)`.

- **FR-002**: Startup MUST backfill deterministically: orphan tasks are assigned to the currently active project; if no project exists, one `Default` project is created and activated. The backfill MUST be idempotent and MUST do nothing when no orphan task exists.

- **FR-003**: Every task-creating path MUST set `project_id` from the active project.

- **FR-004**: `GET /api/projects/{id}/overview` MUST return `project`, `counts` (tasks, findings, assets, traffic, unattributed_findings), `findings_by_severity`, `recent_activity` and `recent_traffic`, computed from that project tasks only.

- **FR-005**: `GET /api/exploration/findings`, `/api/stats`, `/api/tasks`, `/api/exploration/activity` and `/api/traffic` MUST accept an optional `project` parameter. Absent means global; an unknown id returns an empty result, not an error.

- **FR-006**: One resolver, `workspaceRootFor(taskID string) WorkspaceRoot` returning `{Path, Source}`, MUST be the only source of a file root for the workspace HTTP API, the agent file tools, the Bash working directory and the desktop bridge. Resolution order: project `workspace_root`, then task work dir, then engine work dir. `GET /api/workspace/root` MUST report the chosen root and its source.

- **FR-007**: Path validation MUST be one function shared by every surface: reject `..` after cleaning, absolute paths, symlink escapes (real-path comparison) and Windows device prefixes. The refusal message MUST be identical across surfaces.

- **FR-008**: `/api/workspace/*` MUST keep every existing route and method; only its root changes. Web-mode file access MUST keep working without Electron.

- **FR-009**: The `/function/workspace` page and its sidebar entry MUST be removed. Upload, download and delete MUST be reachable from the IDE Files pane.

- **FR-010**: `project-store` MUST stop merging tasks into the project list and MUST stop sending a project id to the active-task endpoint. Selecting a project sets the active project and, when the project has tasks, the most recent task that belongs to it; otherwise no task pointer changes.

- **FR-011**: `DELETE /api/projects/{id}` MUST accept `confirm_tasks` and refuse with the real count on mismatch, mirroring `confirm_sessions`.

- **FR-012**: The dashboard MUST read the active project by default and MUST expose an explicit global mode; the current mode MUST be visible in the header, not implied.

### Key Entities

- **Project**: engagement container. Owns sessions, memory facts and tasks. Exactly one active (existing `idx_projects_one_active`).

- **Task**: one execution graph. Gains `project_id`. A project holds any number of tasks; the number is never capped.

- **Finding**: unchanged. Its project is derived through `tasks.project_id`; findings with no task are reported as `unattributed`.

## Success Criteria

- **SC-001**: Switching projects changes every dashboard number; a script comparing the UI payload to SQL counts reports zero mismatches for two projects.

- **SC-002**: Four surfaces (Files pane, HTTP API, agent tool, Bash) report the same absolute root and read the same sentinel file.

- **SC-003**: Zero regressions in the workspace API contract: every existing route keeps its method, status codes and response shape.

- **SC-004**: Web mode without Electron can list, read, write, upload, download and delete inside the project root.

- **SC-005**: A path-escape matrix (8 payloads) is refused by all four surfaces with the same shape.

## Assumptions

- The desktop `workspaceRoot` setting becomes a default for new projects, not a second source of truth.

- Legacy rows may stay `NULL`; "All projects" is the honest home for them.

- A project with no `workspace_root` uses the task work dir, and the UI states it.

- No new port and no new service; everything stays on the engine existing listener.

## Dependencies and gates

- **Depends on**: 002 (IDE Files pane), 004 (projects, sessions, memory), 011 (web-mode file fallback).

- **Depended on by**: 014 (resolver and `project_id`), 016 (per-project findings and reviews).

- **Gates**: G-build, G-run, G-scope (path escape matrix), G-evidence (SC-001 numeric proof), G-ship.

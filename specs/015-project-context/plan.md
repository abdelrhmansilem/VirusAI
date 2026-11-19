# Implementation Plan: 015 Project Context

**Spec**: `spec.md` | **Status**: draft | **Owner**: chief (plan), builder (execution)

## 1. Approach

Four vertical slices. Each one is demoable on its own and none of them leaves the tree half-migrated.

| Slice | Delivers | Demo |
|---|---|---|
| S1 data link | `tasks.project_id`, backfill, `?project=` on read APIs | SQL count equals API count |
| S2 resolver | `workspaceRootFor`, `/api/workspace/root`, re-rooted workspace API, AI tools, Bash cwd | one sentinel file seen by four surfaces |
| S3 UI | scoped dashboard, store fix, Files pane controls, page removal | switch project, numbers change |
| S4 guard | `confirm_tasks` delete guard, contract tests | 409 with the real count |

## 2. Data model

New migration `db/migrations/0008_project_task_link.sql`:

```sql
ALTER TABLE tasks ADD COLUMN IF NOT EXISTS project_id BIGINT REFERENCES projects(id) ON DELETE SET NULL;
CREATE INDEX IF NOT EXISTS idx_tasks_project ON tasks(project_id, created_at DESC);
```

Backfill lives in Go (`db/projects_backfill.go`), called from `db.Open` after migrations, because it is conditional:

1. `SELECT count(*) FROM tasks WHERE project_id IS NULL` - zero means return.

2. Read the active project. If none exists, insert `Default` with `active = true` inside a transaction (the partial unique index allows one active row, so the insert must not race a second starter).

3. `UPDATE tasks SET project_id = $1 WHERE project_id IS NULL`.

4. Log one line with the number of rows adopted.

The backfill never rewrites a non-null `project_id` and never deletes a project.

## 3. The resolver

New file `server/workspace_root.go`:

```go
type WorkspaceRoot struct { Path string; Source string }
func (s *Server) workspaceRootFor(taskID string) WorkspaceRoot
func safeJoin(root, rel string) (string, error)
```

Resolution order, first hit wins:

1. `project.workspace_root` when the task has a project and the directory exists. Source: `project`.

2. `<workDir>/tasks/<taskID>` when the task exists. Source: `task`.

3. `s.m.dir`. Source: `engine`.

When the configured root is missing on disk the resolver MUST return the path with source `project-missing`; callers refuse the operation with a message that names the path. It MUST NOT silently fall through to the task dir.

`safeJoin` is the only path validator. It cleans the input, rejects absolute paths and `..` segments, resolves symlinks with `filepath.EvalSymlinks` and re-checks the prefix, and rejects `\\?\` and `\\.\` prefixes. It returns `ErrPathEscape` and every caller maps that to the same 403 body.

Call sites to convert:

- `server/workspace.go` (`wsResolve` and every handler that uses it).

- `server/workspace_tools.go` (`read_workspace_file`, `list_workspace_files`).

- The agent Bash working directory (`server/assembly.go` / `agent` tool context).

- Phase 014 tools (they consume the resolver, they do not re-implement it).

`GET /api/workspace/root` returns `{path, source, exists}`. The Files pane shows it in the header.

## 4. API

Helper `projectFilter(r *http.Request) *int64` parses `?project=` and rejects non-numeric with 400. Every listed handler passes it down to the store method.

| Endpoint | Change |
|---|---|
| `GET /api/exploration/findings` | join `tasks` on `findings.task_id`, filter `tasks.project_id` |
| `GET /api/stats` | same join for every counter |
| `GET /api/tasks` | `WHERE project_id = $1` when present |
| `GET /api/exploration/activity` | filter by task ids of the project |
| `GET /api/traffic` | filter by task ids of the project (SQLite store already keys by task) |
| `GET /api/projects/{id}/overview` | new handler, one query per counter, one response |
| `DELETE /api/projects/{id}` | new `confirm_tasks` field, same 409 shape as sessions |
| `GET /api/workspace/root` | new, returns resolver output |

`unattributed_findings` counts findings with `task_id IS NULL`; it is returned only in the overview and in the global mode so the totals are explainable.

## 5. UI

- `web/src/stores/project-store.ts`: remove the `api.tasks()` merge. `selectProject` calls `api.activateProject(id)`, then picks the most recent task of that project as the active task, or leaves the pointer untouched. `fetchProjects` uses `api.projects()` only.

- `web/src/app/(main)/dashboard/page.tsx`: replace the six independent fetches with one `api.projectOverview(active.id)` call plus a global mode that calls the old endpoints. Header shows `Project: name` or `All projects`.

- `web/src/components/ide/files-pane.tsx`: add Upload, Download, Delete, and a root badge fed by `/api/workspace/root`.

- Delete `web/src/app/(main)/function/workspace/page.tsx` and its sidebar entry (search `components/app-sidebar` or the nav config for the label `Workspace`).

- `web/src/lib/virusai.ts` keeps the HTTP fallback unchanged; only the server root changes.

## 6. Security analysis

- **Path escape**: `safeJoin` is the single gate; the test matrix runs against the HTTP API, the desktop bridge and the agent tool so a future caller cannot skip it.

- **Project id is a filter, not a grant**: a project parameter must never widen a result set. Every query keeps its existing ownership conditions and adds `AND tasks.project_id = $n`. A test asserts that a project filter returns a subset of the unfiltered result for every endpoint.

- **Delete guard**: deleting a project with tasks would orphan evidence; `confirm_tasks` makes the count explicit and the transaction locks the project row first, like `DeleteProject` does today.

- **No silent widening**: the resolver never falls back from a missing project root to another disk; it fails closed with a named path.

- **Scope gate untouched**: this phase adds no target-touching code, so `intercept/target_gate.go` and `server/manager.go` call sites stay as they are.

## 7. Tests and gates

| Gate | Evidence |
|---|---|
| G-build | `go build ./...` and `tsc --noEmit` exit 0 |
| G-run | clean data dir, `/api/health` 200, `/api/workspace/root` returns a source |
| G-scope | 8 payload path matrix refused on all four surfaces |
| G-evidence | script: two projects, SQL counts vs `/api/projects/{id}/overview`, zero mismatches |
| G-ship | packaged portable build opens the IDE and reads a project file |

Unit tests: `db/projects_backfill_test.go`, `db/tasks_project_test.go`, `server/workspace_root_test.go`, `server/workspace_contract_test.go`, `server/dashboard_project_test.go`.

## 8. Risks and mitigations

| Risk | Mitigation |
|---|---|
| Web-mode file access breaks | contract test over every `/api/workspace/*` route before and after |
| Active task pointer jumps to another project | transition table: project switch never sets a task outside the project |
| Old database has tasks and no project | backfill creates `Default` once, logged, idempotent |
| Existing tests assume `s.m.dir` | update them to assert the resolver source, not a hardcoded path |
| Dashboard becomes slow with many tasks | overview uses indexed counts; no per-task loop |

## 9. Rollout order

S1 (data) -> S2 (resolver) -> S3 (UI) -> S4 (guard). Phase 014 starts only after S2 is green, because it consumes `workspaceRootFor`.

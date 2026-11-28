# 015 QA — project context

Date: 2026-11-28. Branch `release/0.2.0-beta` @ ebf32f3. QA: qa role (this
engagement), implemented by builder sessions 2026-11-27/28.

## FR / SC coverage

| ID | Requirement | Evidence | Status |
|---|---|---|---|
| FR-001 | tasks.project_id + backfill adopts orphans, idempotent, logged | `db/migrations/0008_project_task_link.sql`, `db/projects_backfill.go`; `evidence/015-T01-project-task-link.md`, `evidence/015-T01-startup-wiring.md`; tests `TestProjectTaskLinkMigrationAndBackfill`, `TestOpenRunsProjectTaskBackfillAndReopenIsNoop` | PASS |
| FR-002 | One workspace root: project → task → engine, project-missing terminal | `server/workspace_root.go` `workspaceRootFor`; `TestWorkspaceRootFallbackNoDB`, PG branch `TestWorkspaceRootProjectResolutionPG` (skips w/o DSN by design) | PASS |
| FR-003 | `GET /api/workspace/root` reports path + source | `workspace_root.go:262`; `TestWorkspaceRootHTTP` | PASS |
| FR-004 | safeJoin refuses the 8 payload classes on every file surface | `TestSafeJoinEscapePayloads`, `TestFSToolsEscapePayloads`, `TestWorkspaceEscapeMatrixHTTP` | PASS |
| FR-005 | `?project=` on findings/stats/tasks/activity/traffic; unknown → empty | commits ebf32f3; `TestProjectScopedListEndpoints`, `TestFindingsProjectFilter`, `TestPageTaskSetFilter` | PASS |
| FR-006 | One resolver for HTTP API, agent tools, Bash cwd | `wsResolve` re-rooted (6deab00); `TestWorkspaceFourSurfaceSentinel` | PASS |
| FR-007 | One shared refusal message | `tools_fs.EscapeMessage` through HTTP 400 body, tool results, safeJoin | PASS |
| FR-008 | `/api/workspace/*` keeps routes/methods/shapes; web mode works | `TestWorkspaceRouteContract` (SC-003/SC-004) | PASS |
| FR-009 | `GET /api/projects/{id}/overview` | `TestProjectsOverviewAndTaskGuard` | PASS |
| FR-010 | confirm_tasks delete guard, 409 with real count | `TestDeleteProjectRequiresTaskCount`, `TestProjectsOverviewAndTaskGuard` | PASS |
| FR-011 | Workspace page retired; per-project dashboard | server half done (`/overview`, scoped endpoints); **UI contract written (`UI-HANDOFF.md`), web edits pending** | PARTIAL (UI) |

## Acceptance scenarios (spec.md P1)

| Scenario | Status |
|---|---|
| SC-001 numbers change with project | server-side PASS; UI numeric diff pending UI work |
| SC-002 four surfaces read one sentinel | PASS (`TestWorkspaceFourSurfaceSentinel`) |
| SC-003 route contract zero regressions | PASS (`TestWorkspaceRouteContract`) |
| SC-004 web-mode file access | PASS (httptest = web mode) |
| SC-005 escape matrix refused everywhere | PASS |

## Known gaps / environment notes

1. **UI work not landed** — the handoff doc (T-06) is signed; `web/**` edits
   (dashboard `?project=`, Files pane re-root, Workspace page removal) are the
   remaining UI-owner work. The engine answers every widget the handoff lists.
2. DSN-gated server tests that exercise unrelated subsystems fail on THIS
   Windows host for environment reasons (PowerShell 5.1 has no `&&` compound
   separator; evidence blob sync hits an ACL) — verified pre-existing on
   6deab00 via a clean worktree. CI (Linux) unaffected.
3. The production upgrade path (0008 backfill against the installed cluster at
   8792) was deliberately not exercised; the migration + backfill are proven on
   isolated clusters only.

## Verdict

**Implemented (engine) — UI integration pending per UI-HANDOFF.md.** No ship
claim beyond the engine scope until the UI owner lands the handoff.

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
| FR-011 | Workspace page retired; per-project dashboard | UI half landed per `UI-HANDOFF.md`: `/function/workspace` route + sidebar entry removed (absent from the `next build` route table), every dashboard widget + traffic page send `?project=<activeProjectId>` and re-fetch on project switch, Files pane roots at `GET /api/workspace/root` with the source badge; `verify/G-evidence.md` "UI half" section (build exit 0) | PASS |

## Acceptance scenarios (spec.md P1)

| Scenario | Status |
|---|---|
| SC-001 numbers change with project | server-side PASS; UI wiring landed — every dashboard card re-fetches with `?project=` on project switch (numbers are per-deployment; wiring described in `verify/G-evidence.md` UI half) |
| SC-002 four surfaces read one sentinel | PASS (`TestWorkspaceFourSurfaceSentinel`) |
| SC-003 route contract zero regressions | PASS (`TestWorkspaceRouteContract`) |
| SC-004 web-mode file access | PASS (httptest = web mode) |
| SC-005 escape matrix refused everywhere | PASS |

## Known gaps / environment notes

1. **UI work landed** (this update) — dashboard `?project=` on every widget,
   traffic page scoping, Files pane re-rooted at the resolver with the source
   badge, web bridge surfaces the shared refusal message, project-store stops
   treating projects as tasks (FR-010) and sends both delete confirms (FR-011),
   `/function/workspace` route + sidebar entry removed. `npm run build` exit 0
   (`G-evidence.md` UI half). A standalone UI numeric-diff script (SQL counts vs
   live payloads) was not run; SC-001 parity rests on the server-side test plus
   the scoped-payload wiring.
2. DSN-gated server tests that exercise unrelated subsystems fail on THIS
   Windows host for environment reasons (PowerShell 5.1 has no `&&` compound
   separator; evidence blob sync hits an ACL) — verified pre-existing on
   6deab00 via a clean worktree. CI (Linux) unaffected.
3. The production upgrade path (0008 backfill against the installed cluster at
   8792) was deliberately not exercised; the migration + backfill are proven on
   isolated clusters only.

## Verdict

**Implemented (engine + UI) per UI-HANDOFF.md.** The engine answered every
widget the handoff lists; the web half (dashboard `?project=` scoping with an
explicit global mode, Files pane resolver root + source label, Workspace page
retirement, project-store FR-010/FR-011 fixes) is landed and the web build is
strict-clean (`next build` exit 0, `/function/workspace` gone from the route
table). Remaining pre-ship items are environment-level (gap 2/3), not scope.

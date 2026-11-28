# 015 / T-06 — UI handoff (planner → UI owner)

Date: 2026-11-28. Branch: `release/0.2.0-beta`. Backend surface is complete and
committed (f15d4a1 → ebf32f3). This note is the contract for the `web/**` work;
no web file may be edited before this handoff is signed (015 T-06 rule).

## 1. Endpoints per widget

| Widget (file) | Data it must now read | Exact request |
|---|---|---|
| Dashboard task card (`web/src/app/(main)/dashboard/page.tsx` or the tasks store) | Tasks scoped to the selected project | `GET /api/tasks?project=<id>` — `{"tasks": [...], "active": "<id>"}`; unknown/absent project → `{"tasks": []}` |
| Dashboard findings card | Findings scoped to the selected project | `GET /api/exploration/findings?page=1&limit=50&project=<id>` — `{items,total,page,page_size}`; bare-array dashboard form also accepts `?project=` |
| Dashboard numbers (traffic/assets/LLM) | Per-project snapshot | `GET /api/stats?project=<id>` — global fields unchanged + `project: {id,name,task_count,finding_count,session_count,asset_count,traffic_count}` |
| Activity feed | Aggregated across the project's tasks | `GET /api/exploration/activity?project=<id>` — same `{items,cursor}` shape, each item additionally carries `task_id` |
| Traffic page | Exchanges attributed to the project's tasks | `GET /api/traffic?project=<id>` — same shape; `count` stays the global total |
| Project dashboard / overview card | One-call snapshot | `GET /api/projects/<id>/overview` — `{project_id,name,task_count,finding_count,session_count,asset_count}` |
| Project delete confirmation | Real counts for both confirms | `GET /api/projects/<id>/overview` → delete with `?confirm_sessions=<n>&confirm_tasks=<m>`; a 409 body carries `session_count` and/or `task_count` |
| Files pane (`web/src/components/ide/files-pane.tsx`) | Unchanged routes, new root | `GET /api/workspace/root` already reports the resolver root; list/read/write/upload/download/delete contracts unchanged — only re-point the tree root at the reported `path` when `source != "project-missing"` |
| Workspace page | RETIRED | Remove the route + sidebar entry (FR-011); the Files pane inside the IDE is the single file surface |

## 2. Project-switch transition table

| Event | Old behavior | Required behavior |
|---|---|---|
| `activeProject` changes in `web/src/stores/project-store.ts` | Global lists only | Every widget above re-fetches with `?project=<new id>`; dashboard numbers change on every card (SC-001) |
| Project with zero tasks selected | n/a | Empty lists, zeros in the snapshot — no error toasts |
| Deleted project still referenced in the store | n/a | Fetches return empty payloads (not errors); the project list refresh clears the stale selection |
| Files pane open during switch | Engine dir listing | Root re-read from `GET /api/workspace/root`; tree re-roots; escape refusals surface the shared message `access denied: path escapes workspace root` |

## 3. Removal list

1. The standalone Workspace page (route + sidebar item) — superseded by the
   resolver-rooted Files pane.
2. Any web call constructing engine-dir paths outside `/api/workspace/*`
   responses (the server now owns the root).
3. Hardcoded engine-dir labels in the Files pane header — show the reported
   root's `source` (`project` / `task` / `engine`) instead.

## 4. Out of bounds for the UI owner

- No response-shape changes may be assumed: every endpoint keeps its existing
  shape (SC-003); `?project=` only narrows.
- No new endpoints; `confirm_sessions` alone no longer deletes a project that
  has tasks — the UI must send both counts.
- No direct file paths from `lib/api.ts` constants: the root always comes from
  `/api/workspace/root`.

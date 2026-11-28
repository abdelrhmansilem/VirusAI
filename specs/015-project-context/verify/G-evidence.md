# 015 verify — G-evidence (SC-001 numeric / SC-002 four-surface / SC-003 contract / SC-004 web mode)

Date: 2026-11-28 @ ebf32f3.

SC-001 (numbers change with the project) — server-side proof in
TestProjectScopedListEndpoints: findings total narrows 3→2→1 for the same data
set across three projects and the stats snapshot reports the matching counts.
The full UI numeric-diff script runs when the UI owner lands T-06's contract
(handoff in `../UI-HANDOFF.md`); the server half is pinned by tests above.

SC-002 (four surfaces, one sentinel):

```
$ go test ./server -run 'TestWorkspaceFourSurfaceSentinel' -count=1 -v
--- PASS: TestWorkspaceFourSurfaceSentinel (0.19s)
    HTTP read + read_workspace_file + list_workspace_files + fs resolver path
    equality + Bash cwd visibility, all on the same absolute path
```

SC-003 (route contract):

```
$ go test ./server -run 'TestWorkspaceRouteContract' -count=1 -v
--- PASS (root/mkdir/write/list/read/download/upload/delete/root-guard/404)
```

SC-004 (web mode without Electron): every request in the contract tests is a
bare httptest call — no desktop bridge — so web-mode file access is proven by
construction.

SC-005 (escape matrix): see G-scope.md.

---

## UI half (T-06 web work, handoff `../UI-HANDOFF.md`)

Date: 2026-11-28, branch `release/0.2.0-beta`. The web half of the handoff is
landed; every §1 widget sends `?project=<activeProjectId>` and the §2 transition
table + §3 removal list are in.

**SC-001 wiring (numbers change with the project).** `dashboard/page.tsx`
subscribes to `useProjectStore.activeProject`; every widget re-fetches with
`?project=<id>` when it changes (all three poll effects depend on `projectId`):
`GET /api/tasks?project=` (task card + task table), `GET
/api/exploration/findings?project=` (findings card + severity buckets), `GET
/api/stats?project=` — the asset-nodes and traffic-exchanges cards read the
snapshot's `asset_count` / `traffic_count` (the task/finding counts come from the
scoped lists themselves), `GET /api/exploration/activity?project=` (activity
feed), and `GET /api/traffic?project=` (traffic page, status-code breakdown +
recent requests). `function/traffic/page.tsx` scopes its own fetches the same
way. The numbers themselves are deployment/data-dependent, so the UI-side proof
is this wiring plus the scoped payloads; the numeric parity rests on the
server-side test above (`TestProjectScopedListEndpoints`). An explicit
"All projects" mode (FR-012) sends no `project` param and shows the global
union, labelled in the dashboard header next to the project name.

**Build** (`cd web && npm run build`, Node on the Windows host; first attempt
after deleting the page failed only on a stale `web/.next/dev` generated route
validator that still imported `function/workspace/page` — cleared the gitignored
`.next` cache and rebuilt clean):

```
> virusai-web@0.1.0-beta.1 build
> next build

▲ Next.js 16.4.6 (Turbopack)
✓ Running next.config.mjs took 6.4s

  Creating an optimized production build ...
✓ Compiled successfully in 11.3min
  Running TypeScript ...
✓ Finished writing to filesystem cache in 21.5s
  Finished TypeScript in 5.9min ...
  Collecting page data using 7 workers ...
  Generating static pages using 7 workers (0/35) ...
✓ Generating static pages using 7 workers (35/35) in 17.0s
  Finalizing page optimization ...

Route (app)
┌ ○ /
├ ○ /_not-found
├ ○ /chat
├ ○ /dashboard
├ ○ /function/assets
├ ○ /function/browser
├ ○ /function/commands
├ ○ /function/findings
├ ○ /function/findings/detail
├ ○ /function/llm-records
├ ○ /function/proxy
├ ○ /function/sync
├ ○ /function/tasks
├ ○ /function/tasks/detail
├ ○ /function/terminal
├ ○ /function/traffic
├ ○ /icon.png
├ ○ /icon.svg
├ ○ /ide
├ ○ /login
├ ○ /setup
├ ○ /system/agents
├ ○ /system/agents/detail
├ ○ /system/intercept
├ ○ /system/intercept/approvals
├ ○ /system/intercept/assets
├ ○ /system/llm
├ ○ /system/logs
├ ○ /system/mcp
├ ○ /system/notify
├ ○ /system/settings
├ ○ /system/skills
└ ○ /system/tools

ƒ Proxy (Middleware)

○  (Static)  prerendered as static content
```

exit code 0; `/function/workspace` is absent from the emitted route table (the
sidebar entry and search-dialog entry — both derive from
`navigation/sidebar/sidebar-items.ts` — are removed with it).

**Files pane re-root.** `components/ide/files-pane.tsx` reads the root from
`GET /api/workspace/root` (via `workspaceApi.workspaceRoot()`) on mount and on
every `virusai:project-switched` event, re-points the tree at the reported
`path` only when `source != "project-missing"` (otherwise the bridge root is
kept), and shows the reported root source (`project` / `task` / `engine`) as a
badge in the tree header. The web bridge (`lib/virusai.ts`) now reports the
resolver path from `fs.root()` and surfaces the backend error body on
list/read/write/mkdir/delete failures, so escape refusals reach the pane as the
shared message `access denied: path escapes workspace root`.

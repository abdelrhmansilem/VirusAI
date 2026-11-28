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

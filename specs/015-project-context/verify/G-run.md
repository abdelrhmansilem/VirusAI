# 015 verify — G-run (project scoping end to end, isolated cluster)

Date: 2026-11-28 @ ebf32f3. Isolated postgres on 127.0.0.1:8795 (repo pgsql
binaries); installed cluster untouched.

```
$ VIRUSAI_PG_DSN=postgres://virusai@127.0.0.1:8795/virusai?sslmode=disable \
  go test ./server -run 'TestProjectsOverviewAndTaskGuard|TestProjectScopedListEndpoints' -count=1 -v
--- PASS: TestProjectsOverviewAndTaskGuard (12.46s → 0.43s warm)
    overview: task_count=1 finding_count=1 session_count=0 asset_count=0
    delete guard: 409 {"error":"project has 1 tasks","task_count":1}
    ?confirm_tasks=abc → 400; ?confirm_tasks=1 → 200 deleted
    task survives deletion with project_id IS NULL
--- PASS: TestProjectScopedListEndpoints (0.55s)
    findings?project=A total=2 (subset); unknown → total=0; notanumber → total=0
    tasks?project=A → 1 row; unknown → 0
    stats?project=A → {task_count:1,finding_count:2}; unknown → zeros
    activity?project=A → {items:[],cursor:0}; unknown → empty
    traffic?project=999999999 → exchanges:[], total=0
```

DB-level proofs:

```
$ go test ./db -run 'FindingsProjectFilter|DeleteProjectRequiresTaskCount' -count=1 -v
--- PASS: TestFindingsProjectFilter (0.27s)
--- PASS: TestDeleteProjectRequiresTaskCount (0.25s)
```

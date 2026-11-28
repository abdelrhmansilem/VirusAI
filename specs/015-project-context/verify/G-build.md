# 015 verify — G-build

Date: 2026-11-28. Branch `release/0.2.0-beta` @ ebf32f3.

```
$ go build ./...
(exit 0 — no output)

$ go test ./db -run 'DeleteProject|ProjectOverview|FindingsProjectFilter' -count=1
ok      github.com/abdelrhmansilem/virusai/db

$ go test ./traffic -count=1
ok      github.com/abdelrhmansilem/virusai/traffic    83.052s

$ go test ./server -run 'TestWorkspace|TestFSTools|TestProjectsOverviewAndTaskGuard|TestProjectScopedListEndpoints' -count=1
ok      github.com/abdelrhmansilem/virusai/server
```

Note: full `./server` with no DSN: ok (15.6s at commit 1e9cb38). DSN-gated runs
use an isolated postgres (repo pgsql binaries, port 8795, databases
`virusai_db` / `virusai_server_db`); the installed cluster at 8792 was never
touched.

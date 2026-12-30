# 024 T002 - nine family roles in the 016 registry

**Commit base**: `main` @ `08377b3`
**Change**: additive only. Nine rows appended to the `seededRoles` catalog in `db/roles.go`; no
existing role edited, renamed or renumbered. `SeedRoles` inserts with `ON CONFLICT DO NOTHING`,
so an existing database picks the nine rows up on its next start with no migration.

| Role | Capabilities | Tool families |
|---|---|---|
| family-injection | find | fs, term, proxy, browser, hunting |
| family-client-side | find | fs, term, proxy, browser, hunting |
| family-access-auth | find | fs, term, proxy, browser, hunting |
| family-request-forgery | find | fs, term, proxy, browser, hunting |
| family-file-path | find | fs, term, proxy, browser, hunting |
| family-business-logic | find | fs, term, proxy, browser, hunting |
| family-infra | find | fs, term, proxy, browser, hunting |
| family-api | find | fs, term, proxy, browser, hunting |
| family-llm-security | find | fs, term, proxy, browser, hunting |

They carry `find` and never `validate` or `report`: a family role that could validate would be
able to approve its own candidate, which is the one thing SC-002 forbids. The tool families are
the same set the 016 finder roles carry, so this PR widens the roster without widening what any
role can reach.

## Acceptance: 9 new roles, 0 removed

`go test ./db -run TestFamilyRolesAreSeededFinders -v` on this branch:

```
=== RUN   TestFamilyRolesAreSeededFinders
--- PASS: TestFamilyRolesAreSeededFinders (0.00s)
PASS
ok  	github.com/abdelrhmansilem/virusai/db	0.006s
```

`VIRUSAI_PG_DSN` was not set for that run. This test reads the seed catalog in memory and needs
no database, so the result is a real pass rather than a skip.

`go build ./...` and `go vet ./db` also exit 0.

The one existing assertion that changes is the row count in `TestRolesSeededExactly` (10 to 19).
It needs a database, and the database was provisioned in this sandbox afterwards: `go test ./db
-count=1 -v` on `feat/024-t011-family-prompts` at `52a6576` (this branch plus T010/T011), with
`VIRUSAI_PG_HOME` and `VIRUSAI_PG_DSN` set to a local zonky cluster, reports 298 pass, 0 fail and
0 skip, `TestRolesSeededExactly` among them. `SeedRoles` inserts the nine rows into a fresh
database, which is what the 19-row assertion now checks.

Without `VIRUSAI_PG_HOME` this package fails rather than skips; without `VIRUSAI_PG_DSN` its
DSN-based tests skip silently. The run above had both set.

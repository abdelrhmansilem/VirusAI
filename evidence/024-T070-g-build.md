# 024 T070 - G-build

Acceptance: `go build ./...` + `go test ./...` + `tsc --noEmit`, all green.

Run on `feat/024-t070-g-build`, branched from `origin/main` at 17bb817 (the merge of
#204). PostgreSQL was running locally on 127.0.0.1:55433 with a **fresh** database
for the run (`gate_db`), so no leftover row from an earlier run could change a
result.

| Check | Result |
|---|---|
| `go build ./...` | clean |
| `gofmt -l .` | empty |
| `go test ./...` (26 packages with tests) | all `ok`, no failures |
| `npx tsc --noEmit` (web/) | clean |

`VIRUSAI_PG_HOME` and `VIRUSAI_PG_DSN` were set for every Go test run, so the
db-backed tests ran rather than skipped: 19 packages in the first pass, `server`
separately (77.5s), and the remaining 6 in a third pass. Five packages have no
test files (`enrich`, `pty`, `scripts`, `server/tools_browser`, `server/tools_ide`),
which is not a skip.

`go test ./...` was split across three commands only because a single run does not
fit in one shell call here; the union is every package `go list ./...` reports.

## What this does not cover

- The web build itself (`npm run build`) is not run here: it is OOM-killed in this
  environment, and CI's web job is the real build. `tsc --noEmit` is the type check.
- Nothing here is a claim about a running instance; T071 is the smoke run.

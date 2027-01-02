---
owner: builder (T028)
created: 2027-01-02
status: green
---

# G-build

Gate question (plan §9): the phase builds from a clean tree with no Docker, and its tests run where they are written.

## Commands

From the repository root, on Linux, `go1.26.10 linux/amd64`:

```bash
go build ./...
go vet ./server/ ./bridge/... ./db/ ./report/
go test -count=1 ./bridge/strix ./report ./internal/speccheck
```

The three commands above need nothing running. The database-backed packages in this phase need PostgreSQL, and the variable is named here so the claim can be repeated:

```bash
export PATH=/workspace/pgsql16/bin:$PATH
export VIRUSAI_PG_HOME=/workspace/pgsql16
export VIRUSAI_PG_DSN='postgres://virusai@127.0.0.1:55433/virusai_test?sslmode=disable'
go test -count=1 ./server ./db
```

No Docker is involved in any of them: the engine binary is a name the bridge reads from configuration, and the bridge's own tests put a fake `strix` on `PATH`.

## Observed output (verbatim, trimmed to the exit markers and the package lines)

```
build exit=0
vet exit=0
ok  	github.com/abdelrhmansilem/virusai/bridge/strix	3.349s
ok  	github.com/abdelrhmansilem/virusai/report	0.028s
ok  	github.com/abdelrhmansilem/virusai/internal/speccheck	0.058s
test exit=0
```

`./server` and `./db` on the same head, with `VIRUSAI_PG_DSN` set as above:

```
ok  	github.com/abdelrhmansilem/virusai/server	101.053s
ok  	github.com/abdelrhmansilem/virusai/db	46.457s
```

## What this does not prove

The web half is not built here. The panel's two reads are covered by the Go tests in `G-auth.md` and `G-evidence.md`, and the page itself is type-checked and linted (`npx tsc --noEmit`, `npx biome check`) rather than rendered in this document.

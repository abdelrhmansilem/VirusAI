# G-run — 019 hunting methodology

Date: 2026-12-31 | Base: `main` at `f0e0ad6` | Toolchain: `go1.26.10 linux/amd64`, PostgreSQL 16.16 (local)

| Claim | Where it lives | What verifies it | Verdict |
|---|---|---|---|
| The engine starts against a real database and answers a health check | `server/router.go:37` (`GET /api/health`), `cmd/virusai/main.go` | the run below: `{"ok":true,"os":"linux"}` | PASS |
| It prints the build it is, so a bug report can name a version | `cmd/virusai/main.go` banner | the startup line: `version dev · linux/amd64 · go1.26.10 · listening on 127.0.0.1:8899` | PASS |
| `dev` is the default and a release build replaces it | `cmd/virusai/main.go:28`, `build.sh:230` (`-X main.version=${VIRUSAI_BUILD_VERSION}`) | read in the tree; the binary above was built without the flag and says `dev` | PASS |
| The recording proxy and the scope gate come up with the server | `server/manager.go` (the block that injects the scope loader, the exemptions and `EnableAttributionChallenge`) | **not asserted by this run**: no proxy request was made | NOT VERIFIED (open question 1) |

```
$ VIRUSAI_PG_DSN=postgres://virusai@127.0.0.1:55433/virusaigate?sslmode=disable \
  VIRUSAI_DATA_DIR=/tmp/virusai-gate-data /tmp/virusai-gate -addr 127.0.0.1:8899
  VirusAI  ·  offensive security workspace
  version dev  ·  linux/amd64  ·  go1.26.10  ·  listening on 127.0.0.1:8899

$ curl -s http://127.0.0.1:8899/api/health
{"ok":true,"os":"linux"}
```

`VIRUSAI_PG_DSN` was set to a real local database; without it the engine falls back to its embedded cluster, which is a different path from the one recorded here.

## Open questions

1. **The proxy path was not exercised by this run.** `G-scope` covers the gate's behaviour with tests, but nothing in this file proves that a started server accepts a proxied request end to end. Dated 2026-12-31: recording it here keeps the claim honest instead of letting "the engine runs" imply "the proxy runs".

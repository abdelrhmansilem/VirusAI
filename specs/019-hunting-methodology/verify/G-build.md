# G-build — 019 hunting methodology

Date: 2026-12-31 | Base: `main` at `f0e0ad6` | Toolchain: `go version go1.26.10 linux/amd64`

| Claim | Where it lives | What verifies it | Verdict |
|---|---|---|---|
| The tree compiles, including the chain gate and the threat-model tools | `agent/hunting_workflow.go`, `agent/tools.go`, `server/threat_model_tools.go` | `go build ./...` | PASS |
| Formatting is uniform, so a diff shows behaviour rather than whitespace | whole tree | `gofmt -l $(git ls-files '*.go')` returns nothing | PASS |
| Vet finds nothing on the same tree | whole tree | `go vet ./...` | PASS |
| The engine binary builds and reports its version | `cmd/virusai/main.go` (`var version = "dev"`, injected by `build.sh`) | `go build -o /tmp/virusai-gate ./cmd/virusai` then the startup banner | PASS |

```
$ go build ./...
(exit 0)
$ gofmt -l $(git ls-files '*.go')
(no output)
$ go vet ./...
(exit 0)
$ go build -o /tmp/virusai-gate ./cmd/virusai && ls -l /tmp/virusai-gate
-rwxr-xr-x 1 sandbox sandbox 48556029 ... /tmp/virusai-gate
```

No environment variables were needed for these four; none of them touch a database.

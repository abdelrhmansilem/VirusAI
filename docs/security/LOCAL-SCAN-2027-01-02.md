# Local dependency scan — 2027-01-02

Base commit: `9c1a377` (main).

This is the local equivalent of the two CI lines in 013 ("Add govulncheck to CI", "Add npm audit to CI"), which stay blocked because the token that can push here has `public_repo` and nothing else: GitHub refuses a push that touches `.github/workflows/` without the `workflow` scope. The scan below needs no CI and no extra permission, so it is run by hand and recorded here, the same way `DEPENDABOT-TRIAGE-2026-12-28.md` records its own pass.

## Commands

Go, against the built binary rather than the source tree:

```
go install golang.org/x/vuln/cmd/govulncheck@latest
go build -o /tmp/virusai-bin ./cmd/virusai
govulncheck -mode=binary /tmp/virusai-bin
```

Binary mode is deliberate. A source-mode `govulncheck ./...` is the better scan, but on this box it is killed by the OOM killer before it finishes. Binary mode reads the build info of the artifact that actually ships, so what it reports is the reachable set for that binary; what it misses is a vulnerable symbol reachable only from a test or from a package the binary does not link.

Node, for every manifest in the tree:

```
npm audit --json    # in web/, desktop/, skills/api-recon/scripts/
```

## Before

`govulncheck -mode=binary`, on `9c1a377` with Go 1.26.10:

> Your code is affected by 6 vulnerabilities from the Go standard library.
> This scan also found 0 vulnerabilities in packages you import and 1 vulnerability in modules you require, but your code doesn't appear to call these vulnerabilities.

| Advisory | Where | Fixed in |
|---|---|---|
| GO-2026-7052 excessive CPU in ReverseProxy trailer forwarding | `net/http`, and `golang.org/x/net` v0.62.0 | Go 1.26.12, `x/net` v0.64.0 |
| GO-2026-7051 excessive CPU in IDNA processing | `net/http`, and `golang.org/x/net` v0.62.0 | Go 1.26.12, `x/net` v0.64.0 |
| GO-2026-7049 HTTPS proxy HTTP/2 connection pooled under the target authority | `net/http` | Go 1.26.12 |
| GO-2026-7039 large Content-Disposition headers pin memory | `mime/multipart` | Go 1.26.12 |
| GO-2026-7037 excessive allocations in media type parsing | `net/http`, `net/http/httputil`, `mime/multipart` | Go 1.26.12 |
| GO-2026-6859 HTTP/1 server crash, `MaxBytesReader` header race | `net/http` | Go 1.26.11 |

Those are the six. `GO-2026-7049` matters most here: this product runs an intercepting proxy, and the advisory is a connection being pooled under the authority of the proxy target rather than the origin. The module-level finding was GO-2026-5932, `golang.org/x/crypto/openpgp` being unmaintained and unsafe by design. Nothing in the tree imports `openpgp`, so it was never reachable; the bump below drops it from the report, which is not a statement that the package became safe.

`npm audit` on all three manifests: 0 vulnerabilities of any severity, before and after. There was nothing to fix on the Node side.

## Change

- `go.mod`: the `go` directive moves from `1.26.10` to `1.26.12`. CI reads `go-version-file: go.mod`, so the workflow moves with it without touching a workflow file.
- `golang.org/x/net` v0.62.0 to v0.64.0, and the transitive set `go mod tidy` moved with it: `x/crypto` v0.58.0 to v0.60.0, `x/text` v0.43.0 to v0.44.0, `x/sys` v0.49.0 to v0.50.0, `x/sync` v0.24.0 to v0.25.0, `x/mod` v0.41.0 to v0.42.0, `x/tools` v0.51.0 to v0.52.0.

## After

```
$ go version
go version go1.26.12 linux/amd64
$ go build -o /tmp/virusai-bin2 ./cmd/virusai && govulncheck -mode=binary /tmp/virusai-bin2
No vulnerabilities found.
```

Tests on the same head, with PostgreSQL 16.16 up and `VIRUSAI_PG_DSN` set:

```
go build ./...                                            exit 0
go test ./agent -count=1                                  ok  27.127s
go test ./db -count=1                                     ok  71.086s
go test ./internal/... ./server/tools_proxy/... ./server/tools_fs/... -count=1   ok
go test ./server -run 'TestToolFindingEntersCandidate|TestActivityCoverage100PercentPG|TestProxyOutOfScopeZeroRowsPG|TestBridge|TestTerm|TestFSTools|TestToolAudit' -count=1   ok  7.672s
```

## What this does not cover

- **CI.** The two 013 lines stay open: the same commands are still not wired into a workflow, and cannot be from this account. What exists now is a recorded manual run and a reproducible command, not a gate.
- **Source-mode scanning.** As above: it OOMs here, so a vulnerable symbol reachable only from a test file would not appear in this scan.
- **Dependabot alerts.** This does not re-triage the 116 alerts in `DEPENDABOT-TRIAGE-2026-12-28.md`; it only says what a scan of this tree and this binary reports today.

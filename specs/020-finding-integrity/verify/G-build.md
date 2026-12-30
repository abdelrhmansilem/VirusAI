# 020 verify — G-build

Date: 2026-12-30. Branch `docs/020-verify-gates` off main @ f1062d1. PostgreSQL 16 from
`/workspace/pgsql16`, cluster at `/tmp/pgdata` on port 55433.

```
$ gofmt -l . | grep -v ^vendor/
(no output)

$ go build ./...
(exit 0, no output)

$ go vet ./...
(exit 0, no output)

$ go test ./report -count=1
ok      github.com/abdelrhmansilem/virusai/report       0.011s
```

The go job in CI runs `gofmt` over `git ls-files '*.go'`, then `go build ./...`,
then `go vet ./...`, then `go test -p 1 ./...`. A formatting difference fails the
job before any test runs, which is why the first command here is the format check.

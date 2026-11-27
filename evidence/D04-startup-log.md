# D04 startup log

## Change
`cmd/virusai/main.go` and `config.PostgresDSN()` (used by `server/manager.go`) now report normalized DB sources:
- embedded cluster
- `DATABASE_URL environment`
- `config file`

instead of raw env labels.

## Verification
Command:
```
& "C:\Program Files\Go\bin\go.exe" build ./...
```
Output: (no output, build succeeded)

Runtime log observed:
```
[pg] database config source: DATABASE_URL environment
```

## Not verified
- Full startup with embedded cluster on this machine's installed data dir was not exercised end-to-end in this session (build only).
# C03 file API (workspace)

## Change
`server/workspace_root.go`: default workspace root is now `<data>/workspace` (created if missing).
`server/workspace.go`: directory listings hide `pg`, `traffic`, `bridge.json`, `pg_ctl.log`, `userdata`, `keys`, `engine.log`, `_index`, `_blobs`, `_ca`, and `*.key`.
Confinement (`safeJoin`) and explicit project roots are unchanged.

## Verification
Command:
```
$env:VIRUSAI_PG_DSN='postgres://virusai:...@127.0.0.1:8792/virusai?sslmode=disable'
$env:GOMODCACHE='D:\Temp\gopath\pkg\mod'; $env:GOCACHE='D:\Temp\gocache'
& "C:\Program Files\Go\bin\go.exe" test ./server -run 'TestWorkspace' -count=1 -timeout 120s
```
Output:
```
ok  	github.com/abdelrhman.../virusai/server	15.267s
```

## Not verified
- UI-level listing behavior (backend tests only).
- Symlink/junction confinement on non-Windows hosts.
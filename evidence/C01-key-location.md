# C01 key location

## Change
`config/config.go`: `KeyDir()` now defaults to a per-user location:
- Windows: `%APPDATA%\VirusAI\keys`
- macOS: `~/Library/Application Support/VirusAI/keys`
- Linux: `$XDG_DATA_HOME/virusai/keys` or `~/.local/share/virusai/keys` (keys moved here from
  `$XDG_CONFIG_HOME/virusai/keys`, which is still read as a migration source)
`VIRUSAI_JWT_KEY_DIR` override is preserved. Legacy `jwt.key`/`secret.key` from `BaseDir()` are copied (not moved) when missing in the new dir.

## Verification
Command:
```
$env:GOMODCACHE='D:\Temp\gopath\pkg\mod'; $env:GOCACHE='D:\Temp\gocache'
& "C:\Program Files\Go\bin\go.exe" test ./config -count=1 -timeout 120s
```
Output:
```
ok  	github.com/abdelrhmansilem/virusai/config	1.336s
```

## Not verified
- Actual file copy on an upgraded install with legacy keys in BaseDir() (unit tests use temp dirs/env; real upgrade path not exercised).
- macOS path not exercised on this Windows host.
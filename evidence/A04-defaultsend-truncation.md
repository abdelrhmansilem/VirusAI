# A04 defaultSend truncation

## Change
`server/tools_proxy/rawhttp.go`: `sendWithLimits` now takes `truncate bool`.
- `defaultSend` passes `true`: oversized response body is clipped to `body[:limit]` (no error).
- `SendRepeater` passes `false`: oversized response keeps the error.

## Verification
Command:
```
$env:GOMODCACHE='D:\Temp\gopath\pkg\mod'; $env:GOCACHE='D:\Temp\gocache'
& "C:\Program Files\Go\bin\go.exe" test ./server/tools_proxy -count=1 -timeout 120s
```
Output:
```
ok  	github.com/abdelrhmansilem/virusai/server/tools_proxy	0.427s
```

New tests:
- `TestSendWithLimitsTruncate`
- `TestDefaultSendTruncatesAndRepeaterErrors`

## Not verified
- Live end-to-end proxy tool call against a real upstream (httptest only).
- `go test ./config ./traffic ./server/tools_proxy -count=1` traffic package has pre-existing slow tests (`TestGetFallsBackToLegacyTree`, `TestDeleteReclaimsIndexSpace`) that did not finish within the tool timeout; config and tools_proxy portions passed.
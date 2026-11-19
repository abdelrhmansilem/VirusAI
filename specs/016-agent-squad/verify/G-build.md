# G-build - 016

Command:
  $env:GOMODCACHE=D:\Temp\gopath\pkg\mod ; $env:GOCACHE=D:\Temp\gocache
  & "C:\Program Files\Go\bin\go.exe" build ./...
Result: BUILD_EXIT=0 (build.out, build.exit)

Full-suite package result (fullsuite.out): db, cmd, config, egress, identities,
intercept, llmpool, llmrec, mcphttp, notify, pgkit, report, sidequestion, traffic = ok.
Red packages are the D-008 baseline set, reproduced at base 9cca74e.

G-build: GREEN

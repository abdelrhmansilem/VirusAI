---
owner: builder (T-09)
created: 2026-11-19
status: green
---

# G-build

Gate question (plan §9): Does the whole Go repo build, and does the desktop TypeScript project typecheck?

## Commands

Go repo build, from `D:\Security\VirusHunt\VirusAI`:

```powershell
$env:GOMODCACHE='D:\Temp\gopath\pkg\mod'; $env:GOCACHE='D:\Temp\gocache'; $go="C:\Program Files\Go\bin\go.exe"
& $go build ./...
```

Desktop typecheck, from `D:\Security\VirusHunt\VirusAI\desktop`:

```powershell
& .\node_modules\.bin\tsc.cmd --noEmit -p tsconfig.json
```

## Observed output (verbatim)

`go build ./...`:

```
COMMAND: go build ./...
EXIT=0
---OUTPUT (verbatim)---
(no output)
```

`tsc --noEmit -p tsconfig.json` (from `desktop/`):

```
COMMAND (from desktop/): .\node_modules\.bin\tsc.cmd --noEmit -p tsconfig.json
EXIT=0
---OUTPUT (verbatim)---
(no output)
```

Environment at run time: Go 1.27.0 windows/amd64, HEAD `84074a1`. Both commands re-run fresh at verification time (not only cited from family reports).

## Verdict

**GREEN.** Both build gates exit 0 with no output. This matches T-08, T-02, T-04, T-05, TINT and the chief 15:09Z run, all of which recorded exit 0 for the same two commands.

## Coverage limits

- `go build ./...` proves compilation/linking only. It does not execute tool behavior, gate logic, or the desktop runtime.
- `tsc --noEmit` proves the desktop TypeScript type-checks under the project's `tsconfig.json`; it does not prove a packaged Electron app launches, attaches CDP, or renders anything. That is G-ship.
- HEAD at verification (`84074a1`) is ahead of the pinned baseline `1a31098` (002 cert fix + T-05 + TINT commits). Concurrent agents had edits in the working tree; this note reports the tree as observed, with no source modified by T-09.

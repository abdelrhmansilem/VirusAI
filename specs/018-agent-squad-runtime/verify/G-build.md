# G-build — 018 agent-squad runtime

Date: 2026-12-05
Branch: `release/0.2.0-beta` (HEAD `fda527b` + the 018 working tree)
Toolchain: `go version go1.27.0 windows/amd64`, Node/npm from `web/node_modules`.

## Gates run

| Gate | Command | Result |
|---|---|---|
| Go build | `go build ./...` | exit 0 |
| Go vet | `go vet ./agent ./server` | exit 0 |
| Web typecheck | `npx tsc --noEmit -p tsconfig.json` (cwd `web/`) | exit 0 |
| Web lint/format | `npx biome check <4 changed files>` (cwd `web/`) | exit 0 (3 warnings, 7 infos — all pre-existing advisories in `types.ts`; no errors) |

Raw output: `raw-build.out`.

```
# go version: go version go1.27.0 windows/amd64
## go build ./...
exit=0
## go vet ./agent ./server
exit=0
## web: npx tsc --noEmit -p tsconfig.json
exit=0
## web: biome check (changed files)
Checked 4 files in 1701ms. No fixes applied.
Found 3 warnings.
Found 7 infos.
exit=0
```

## What this covers

- The Go changes of this phase: `server/graph_api.go` (read + operator stop),
  `server/router.go` (two routes), `server/role_manifest.go` (capability-gated
  `squad` family), plus the pre-existing 018 runtime files.
- The web changes: `web/src/app/(main)/function/agent-graph/page.tsx`,
  `src/lib/api/agents.ts`, `src/lib/types.ts`,
  `src/navigation/sidebar/sidebar-items.ts`.

## Note on the web page path

T-028 names `web/src/pages/AgentGraph.tsx`. This repository is Next.js App
Router and has no `src/pages` directory; the page therefore lives at
`web/src/app/(main)/function/agent-graph/page.tsx` and is reachable at
`/function/agent-graph`, with the sidebar entry in the Functions group. This is
a deliberate, documented deviation — creating `src/pages` would add a second
router that does not exist in this build.

## Verdict

PASS. Build, vet, typecheck and lint are green on the current tree.
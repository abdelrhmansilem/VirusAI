# Implementation Plan: External Strix Engine

**Feature Branch**: `021-external-strix-engine` | **Spec**: `spec.md` | **Created**: 2026-11-22
**Status**: ready for implementation; blocked until 017, 016, 020 and 003 proxy checks are green.

## Technical Context

- Bridge: Python stdio MCP server shipped as an optional asset, or a Go wrapper that speaks MCP over stdio to a small Python adapter. The Go side owns scope and audit.
- Invocation: `strix -n -t <target> --scan-mode <mode> --max-budget <usd>` in a subprocess with a bounded environment.
- Registry: existing 005 MCP server table; tools namespaced `mcp__strix__*`.
- Importer: reuse 020 schema and the existing ingest precedent in `agent/bbot_ingest.go` and `agent/scan_ingest.go`.
- Evidence: existing `evidence/store.go` atomic write path.

## Port manifest

| Strix source | VirusAI target | Mode | Note |
|---|---|---|---|
| `core/runner.py:215` run_strix_scan | bridge `scan_start` | DESIGN | Called through CLI, not imported |
| `interface/cli.py` exit codes | bridge result mapping | PORT | 0 clean, 1 error, 2 findings |
| `report/writer.py` artifacts | importer input | PORT | Filenames and JSON structure |
| `report/sarif.py` | importer secondary source | DESIGN | JSON authoritative |
| `tools/mcp/config.py` schema | bridge registration | PORT | Only the config shape, not the client |
| `runtime/session_manager.py` | Docker preflight | DESIGN | No code carried over |

## Constitution check

- Principle I: opt-in, disabled by default, no installer change. Green.
- Principle II: FR-005 and FR-006 are the decisive controls. Red until the proxy test passes; the phase cannot ship while red.
- Principle III: imports are candidates with evidence attachments. Green.
- Principle IV: external process, Apache notice in NOTICE. Green.
- Principles V and VI: UI disabled state; key in bridge config only. Green.

## Project structure

```
bridge/strix/server.py                  MCP stdio server, five tools
bridge/strix/scope.py                   lab allowlist and scope assertions
bridge/strix/import_map.py              Strix to 020 field map
server/strix_bridge.go                  Go-side registration, scope fence, audit
server/strix_importer.go                candidate creation and evidence attach
server/strix_preflight.go               Docker/Strix checks
db/migrations/0013_external_scans.sql   scans, policies, import results
web/src/pages/ExternalEngines.tsx       status, policy, scans, candidates
verify/G-scope.md                       decisive gate evidence
```

## Implementation order

1. Preflight and disabled state. Implement checks and UI; ship this before any scan capability.
2. Scope fence. Lab allowlist, blocked policy, refusal before subprocess, violation events. Test with a public target. This is the gate.
3. Proxy routing. Implement `proxied` mode with CA injection and a relay from the Docker network; prove with traffic.db that nothing bypasses the gate. If this cannot be proven, ship `lab-only` and `blocked` only and record the limitation.
4. Bridge tools. Register five MCP tools; implement status, cancel and process ownership.
5. Importer. Map fields, recompute CVSS, create candidates with actor `tool`, attach evidence, flag incomplete reports.
6. UI and gates. Show policy, scans and candidates. Write G-scope evidence first; other gates follow.

## Test plan

- Unit: policy parsing, allowlist matching, exit-code mapping, field map, incomplete detection.
- Integration: disabled machine, lab-only refusal, lab-only allowed scan, proxied traffic assertion, cancel, restart with orphan.
- Security: out-of-scope refusal before process start, no key in artifacts, scope change cancels scan.
- Gate: `verify/G-scope.md` must contain the control and attack matrix; red gate stops the line.

## Risk mitigations

- Scope bypass: default `lab-only` and refusal before process start; `proxied` only after a proven traffic.db test.
- Docker network: the proxy is bound to loopback; a small relay is required. Treat the relay as a new attack surface and test it under 017's SSRF rules.
- Provider cost: require a budget on every `scan_start`; no unlimited runs.
- Licence: external process only; no Strix code linked; NOTICE updated.

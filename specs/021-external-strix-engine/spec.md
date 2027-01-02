# Feature Specification: External Strix Engine - optional second engine with scope fence

**Feature Branch**: `021-external-strix-engine`
**Created**: 2026-11-22
**Status**: **Updated 2027-01-02:** the bridge and the importer are in the tree and tested (T015-T026) - `bridge/strix/` is the MCP server that fences, spawns, stops, maps and hashes, and `server/strix_importer.go` is the only writer of imported findings - but no scan has run end to end: the runner is T010-T014 (needs Docker), nothing calls the importer when a scan finishes, the bridge is registered in the 005 MCP registry only when the capability is enabled (T004), and the panel lists the scans and the imported candidates through two read-only endpoints (T027), so with it off by default nothing is reachable and no `mcp__strix__*` tool exists to call. **As written 2027-01-01:** Phase 1 preflight landed 2027-01-01 (`server/strix_preflight.go`, T001/T002): the capability is off by default, each check reports its own detail, and a scan start has a guard to call before anything runs. There is still no Strix engine integration in the tree - no bridge, no importer, no engine subprocess (the preflight itself runs two version probes, nothing scan-shaped) - and `TestToolsNotRegisteredWhenDisabled` (T004) waits for phase 4. What exists under `cmd/skillimport/` is the skill-pack importer, which is 005B's slice, not this one.
**Input**: Run upstream Strix as an optional external scanner, import its findings, and never let it escape the scope gate.

## Why this phase exists

018-020 make VirusAI's native squad capable. Strix still has one thing VirusAI does not: a Kali sandbox with a large preinstalled tool belt. Rebuilding that sandbox inside the product would break constitution principle I (no Docker in the install). Running Strix as an external process preserves the install contract, but creates the highest-risk surface in this whole suite: its container has network freedom and ignores VirusAI's fail-closed gate.

This phase therefore treats the external engine as a fenced capability, not a feature. It is off by default, requires an explicit scope decision, and imports findings only through the same candidate path as every other tool.

## Scope

In scope:

- A local MCP server `strix-bridge` exposing `scan_start`, `scan_status`, `findings`, `report`, `cancel`.
- Registration through the existing MCP registry in 005; tools appear namespaced as `mcp__strix__*`.
- Subprocess invocation of `strix -n` with an explicit run directory, budget, timeout and mode.
- A findings importer mapping Strix JSON and SARIF to VirusAI's `file_finding` schema, entering as `candidate` with actor `tool`.
- Scope policy with three choices: `lab-only` (default), `proxied`, `blocked`. `lab-only` accepts only targets from a local lab allowlist; `proxied` requires routing through the 003 intercept proxy with our CA installed.
- Docker and Strix preflight with a clear disabled state in the UI when unavailable.
- Evidence preservation: run directory, artifacts and hashes stored as evidence attachments.

Out of scope:

- Running Strix Cloud or any remote SaaS.
- A native Kali sandbox or copying the container image into the installer.
- Automatic scheduling, auto-submission of findings, or bypass of 016/020.
- Using the external engine before 017 SH-01 and SH-02 are closed.

## User Scenarios and Testing

### User Story 1 - Install untouched, capability explicit (Priority: P1)

On a machine without Docker, the app runs normally and the Strix panel shows "not available: Docker not running" with the exact failed preflight check. With Docker and Strix present, the operator must still enable the capability explicitly and choose a scope policy.

Why: the install is the product; an optional tool must never become a hidden requirement.

Independent test: start the app with no Docker; assert health 200, the panel shows the disabled reason, and `mcp__strix__scan_start` is not registered.

Acceptance scenarios:

1. Given no Docker, when the app starts, then the engine starts normally and the Strix capability is reported disabled with the preflight reason.
2. Given Docker present but Strix absent, then the reason names the missing binary or package.
3. Given both present, when the capability is disabled, then no Strix MCP tools are registered.
4. Given both present, when the operator enables it, then the operator must also select a scope policy before `scan_start` is available.

### User Story 2 - A scan cannot leave the fence (Priority: P1)

`scan_start` refuses any target not in the declared scope. In `lab-only`, only addresses from a local lab allowlist are accepted. In `proxied`, the bridge sets the HTTP proxy to the 003 intercept proxy and injects our CA; a target request that bypasses the proxy is a defect. In `blocked`, every call is refused.

Why: this is the only part of the suite that can violate principle II without a local code change.

Independent test: with `lab-only`, start a scan against a public host and assert refusal before the subprocess starts; with `proxied`, scan a lab host and assert every request appears in the traffic store.

Acceptance scenarios:

1. Given an out-of-scope target, when `scan_start` is called, then it is refused, no subprocess is started, and a violation event is written.
2. Given `lab-only`, when the target is RFC1918 but not on the allowlist, then it is refused.
3. Given `proxied`, when the scan runs, then Docker is configured with the proxy and CA, and all observed traffic is recorded in traffic.db.
4. Given `blocked`, when any Strix tool is called, then the call is refused with the policy name.

### User Story 3 - Findings enter as candidates (Priority: P1)

When Strix finishes, the bridge parses `vulnerabilities.json` and `findings.sarif`, maps fields to VirusAI's report schema, and creates candidate findings linked to the task. No finding is reported without 016 validation and 020 proof binding.

Why: an external scanner's output is a deterministic tool hit, exactly the case 016 FR-010 covers.

Independent test: run Strix against a lab target with one known finding; assert one candidate row with actor `tool`, one evidence attachment with the run directory hash, and zero rows in `reported` state.

Acceptance scenarios:

1. Given a Strix report with a valid CVSS breakdown, when imported, then vector and score are recomputed by 020, not copied.
2. Given a Strix report with missing counterevidence, when imported, then it is stored as a candidate with an `incomplete_import` note and cannot be filed until the missing fields are supplied.
3. Given `http_exchange_ids` from Caido, when imported, then they are not bound to VirusAI traffic; the importer records that the evidence source differs.
4. Given a duplicate of an existing finding, when imported, then 020 dedupe handles it.

### User Story 4 - Lifecycle is observable and cancellable (Priority: P2)

`scan_status` reports queued, running, completed, failed or cancelled with progress from Strix's run directory. `cancel` stops the subprocess and records the reason. A crash does not leave an unowned process.

Acceptance scenarios:

1. Given a running scan, when `scan_status` is called, then it returns status, run id, elapsed time and artifact paths.
2. Given a running scan, when `cancel` is called, then the process is stopped and the status becomes `cancelled` with an audit row.
3. Given the engine restarts, then any orphaned Strix subprocess is detected and stopped or reported.
4. Given a scan that exits with code 2, then findings are imported; exit 1 is recorded as an error with the stderr tail.

## Edge Cases

- Docker socket missing but CLI present: preflight fails with a distinct reason.
- Two concurrent scans: limited by a configurable maximum, default 1.
- Provider key for Strix: stored in the bridge config only, never in a finding, log or spec.
- A Strix artifact larger than the evidence cap: hashed and stored outside the DB with a path reference.
- SARIF and JSON disagree: JSON is authoritative; the disagreement is recorded.
- Scope widened while a scan runs: the running scan is cancelled, not allowed to continue.

## Requirements

### Functional Requirements

- FR-001: The Strix capability MUST be disabled by default and MUST require explicit operator enablement.
- FR-002: Preflight MUST check Docker availability, Strix availability and version, and report each check independently.
- FR-003: The bridge MUST be registered only through the existing MCP registry and MUST expose exactly the five tools named above.
- FR-004: `scan_start` MUST accept target list, mode, budget, timeout and scope assertion; it MUST refuse if the scope assertion is absent.
- FR-005: Scope policy MUST default to `lab-only`. `blocked` MUST refuse every scan. `proxied` MUST route all container traffic through the 003 intercept proxy with our CA and MUST be tested against traffic.db.
- FR-006: No subprocess MUST be started before the scope check passes. A refusal writes a violation event.
- FR-007: The bridge MUST enforce a maximum of one concurrent scan by default, configurable.
- FR-008: `scan_status` MUST read Strix's `.state/agents.json` and `run.json` without modifying them.
- FR-009: `cancel` MUST stop the subprocess and its descendants, and MUST write an audit row.
- FR-010: The importer MUST map Strix fields to the 020 schema and MUST recompute CVSS; it MUST NOT copy a score from Strix.
- FR-011: Imported findings MUST enter as `candidate` with actor `tool` and a task id, and MUST follow 016 review and 020 proof gates.
- FR-012: Incomplete Strix reports MUST be imported as candidates with an `incomplete_import` note, never as filed findings.
- FR-013: Artifacts MUST be stored as evidence attachments with sha256, size and path; the run directory is immutable after import.
- FR-014: The provider key MUST be stored in the bridge config and MUST be redacted from logs, status output and findings.
- FR-015: A scope change while a scan is active MUST cancel the scan.
- FR-016: The UI MUST show the disabled reason, the selected policy, active scans and imported candidates.
- FR-017: Apache-2.0 attribution MUST be present in NOTICE; the external process is not linked into the Go binary.

### Key Entities

- Bridge config: enabled, policy, docker path, strix path, provider profile, max concurrent.
- Scan: id, targets, mode, budget, status, process id, run directory.
- Import result: created candidates, skipped duplicates, incomplete reports, evidence paths.

## Success Criteria

- SC-001: On a machine without Docker, the engine starts and the Strix panel reports a named disabled reason.
- SC-002: 100 percent of out-of-scope `scan_start` calls are refused before any subprocess starts.
- SC-003: In `proxied` mode, every request from the scan appears in traffic.db; zero requests bypass the proxy.
- SC-004: 100 percent of imported findings are `candidate` with actor `tool`; zero reach `reported` without validation.
- SC-005: Cancel leaves no orphaned subprocess and writes one audit row.
- SC-006: No provider key appears in any artifact, log or spec.

## Assumptions

- 017 SH-01 and SH-02 are closed before any live test of this phase.
- 005 MCP registry can host a local stdio server.
- 003 intercept proxy can be reached from the Docker bridge network through a documented relay.

## Dependencies and gates

- Depends on: 017 (scope blockers), 003 (proxy), 005 (MCP registry), 016, 020.
- Depended on by: nothing. This is the last optional capability.
- Gates: G-build, G-run, G-auth (explicit enable), G-scope (the decisive gate), G-evidence (import candidates and artifacts), G-ship (disabled behaviour in a packaged build).

# Feature Specification: Platform Control Plane - the agent operates every surface

**Feature Branch**: `014-platform-control-plane`

**Created**: 2026-11-19

**Status**: Approved 2026-11-19 as a planning baseline - implementation not started, no code written

**Input**: the AI must see and control everything in the platform - browser, terminal, IDE, proxy - not only the Workspace files.

## Why this phase exists

Today an agent can run `Bash`, read and write inside its own task directory, and see traffic only when capture is on. It cannot drive the browser pane, the IDE terminal, the proxy UI, the operator project files or the editor. The product claim "the AI controls the platform" is therefore false, and every prompt that tells the model to "open the page" or "replay the request" asks it to do something it has no tool for.

Existing surface, measured from the code:

| Surface | Today |
|---|---|
| Files | SDK `Read/Write/Edit/LS/Glob/Grep` jailed to the task dir; `read_workspace_file` and `list_workspace_files` resolve to `s.m.dir` (`server/workspace_tools.go`) |
| Shell | SDK `Bash`, working directory is the task dir |
| Browser | no tool; the pane is driven only by the operator through Electron IPC |
| Terminal | no tool; xterm is bound to `/api/pty` in the renderer only |
| Proxy | `traffic_*` read tools when capture is on; pending and decide exist as `/api/intercept/pending*`, but replay and raw send exist in neither the API nor the UI |
| IDE | no tool |

This phase gives the agent one audited, scope-gated tool family per surface, and one rule: nothing that touches a target skips the gate.

## Scope

**In scope**

- Root-aware file tools that consume `workspaceRootFor` from phase 015.

- A browser bridge between the engine and the desktop main process, plus the browser tool family.

- Terminal tools on the existing PTY.

- Proxy tools over the existing intercept REST handlers plus a replay path.

- Two IDE tools so the operator can follow the agent.

- A single target-scope check shared by every target-touching tool.

- Audit rows and per-agent tool bindings.

**Out of scope**

- Agent roles, delegation and review gates (phase 016).

- Project data model and dashboard (phase 015).

- A new browser UI; the existing pane stays the view.

- Web-only mode gaining browser control. Without the desktop runtime the browser tools degrade; they do not fake it.

- Multi-machine operation. Engine and desktop are assumed on one host, loopback only.

## User Scenarios and Testing

### User Story 1 - The agent works inside the project folder (Priority: P1)

The agent lists, greps, reads, writes and edits files under the project root, and runs shell commands with that root as the working directory.

**Why this priority**: it is the prerequisite for every other capability and it fixes the visible complaint that the AI reads the wrong disk.

**Independent Test**: sentinel file in the project root; `fs_read`, `fs_grep`, `fs_glob`, `Bash pwd` and `fs_write` all land on the same absolute path.

**Acceptance Scenarios**

1. **Given** a project root, **When** the agent calls `fs_read notes/scope.md`, **Then** the content matches the file on disk.

2. **Given** a path outside the root, **When** the agent calls any `fs_*` tool, **Then** the call is refused with the same 403 shape the HTTP API returns.

3. **Given** a write, **When** it succeeds, **Then** one `activity` row records tool, path and bytes.

## User Story 2 - The agent drives the browser the operator sees (Priority: P1)

The agent navigates, clicks, types, reads the DOM, reads console and network, and takes screenshots of the same tab the operator has open.

**Why this priority**: web testing without a browser is guessing; this is the core capability the product sells.

**Independent Test**: open a local test page with a form; the agent fills it, submits, and a screenshot shows the result page.

**Acceptance Scenarios**

1. **Given** an open tab, **When** the agent calls `browser_navigate`, **Then** the operator sees the page change and the tool returns the final URL and title.

2. **Given** a page with a login form, **When** the agent calls `browser_type` then `browser_click`, **Then** the request appears in the recording proxy.

3. **Given** a console error, **When** the agent calls `browser_console`, **Then** the message is returned with its source URL and line.

4. **Given** no desktop runtime, **When** a browser tool is called, **Then** it returns `desktop runtime required` and the session continues.

## User Story 3 - The agent controls the proxy (Priority: P1)

The agent lists pending requests, inspects one, decides allow or deny, replays a captured exchange with a modified parameter, and sends a raw request through the proxy.

**Why this priority**: the proxy is where evidence comes from; an agent that cannot replay cannot prove a finding.

**Independent Test**: capture a request with a known parameter, replay it with the parameter changed, confirm a second exchange with a different response.

**Acceptance Scenarios**

1. **Given** a pending request, **When** the agent calls `proxy_pending` then `proxy_decide`, **Then** the request leaves the queue and the decision is recorded with actor `model`.

2. **Given** a captured exchange, **When** the agent calls `proxy_replay` with a changed header, **Then** a new exchange exists and its response differs where expected.

3. **Given** an out-of-scope host, **When** the agent calls `proxy_send`, **Then** the call is refused before any packet leaves the machine.

## User Story 4 - The agent drives the terminal the operator can see (Priority: P2)

The agent runs an interactive command in the same PTY the IDE terminal renders, so the operator can watch and take over.

**Why this priority**: `Bash` runs one command and returns; real tooling needs a session with a cwd, an environment and a prompt.

**Independent Test**: agent starts a session, runs `pwd`, gets the project root, operator sees the same output in the terminal pane.

**Acceptance Scenarios**

1. **Given** an active project, **When** the agent calls `term_open`, **Then** a session starts with cwd equal to the project root and a session id is returned.

2. **Given** an open session, **When** the agent calls `term_run` with `pwd`, **Then** the output contains the absolute project root.

3. **Given** the operator typed in the same session, **When** the agent calls `term_read`, **Then** the agent sees the operator output too, with an actor tag per chunk.

4. **Given** a session owned by another task, **When** the agent calls `term_run` on it, **Then** the call is refused.

---

### User Story 5 - The operator follows the agent in the editor (Priority: P3)

When the agent writes or edits a file, it can open that file in the IDE and show the diff.

**Why this priority**: it is comprehension, not capability; it can ship last without blocking a test.

**Independent Test**: agent writes a change, calls `ide_show_diff`, and the IDE shows the before and after.

**Acceptance Scenarios**

1. **Given** a file outside the root, **When** the agent calls `ide_open_file`, **Then** the call is refused.

2. **Given** a successful edit, **When** the agent calls `ide_show_diff` on the same path, **Then** the IDE opens the diff view for that file.

### Edge Cases

- Engine started headless (no desktop): browser and IDE tools must fail with a typed error, never hang and never pretend.

- Browser tab closed by the operator mid-call: the tool returns `no active tab` and does not crash the run.

- Proxy pause with nobody to decide: the request must time out to the configured policy, and the tool must report the timeout.

- Two agents calling `term_open` at once: each gets its own session; a session is never shared across tasks.

- A model that loops on a failing tool: per-tool call budget with a circuit breaker that returns a hard stop, not an infinite retry.

- Screenshot size: images are capped and downscaled before they enter the model context.

## Requirements

### Functional Requirements

- **FR-001**: Every new tool MUST resolve its file root through `workspaceRootFor` (phase 015). No tool may hold its own path logic.

- **FR-002**: `fs_*` tools MUST expose list, read, grep, glob, write and edit inside the resolved root, and MUST refuse absolute paths, `..`, symlink escapes and device prefixes with the phase-015 error body.

- **FR-003**: `Bash` MUST run with the resolved root as cwd; the existing SDK tool is kept, only its cwd changes, so no prompt rewrite is required.

- **FR-004**: `browser_*` MUST operate on the live desktop `WebContentsView` through the main process over a loopback bridge with a per-run token; the tool set is navigate, click, type, key, scroll, wait, dom, text, console, network, screenshot, tabs.

- **FR-005**: Every browser navigation MUST pass the target-scope gate before the request leaves the machine, and MUST be recorded in `activity` with the actor `model`.

- **FR-006**: `term_*` MUST create and drive PTY sessions through the existing `/api/pty` implementation, with cwd equal to the resolved root, one session per task, and an actor tag on every chunk.

- **FR-007**: `proxy_*` MUST cover list pending, inspect, decide (allow/deny/edit), replay and raw send, and MUST reuse the existing scope gate in `intercept/target_gate.go` rather than a second implementation.

- **FR-008**: Replay and raw send MUST be attributable: the resulting exchange row records `actor = model`, the tool, and the task id.

- **FR-009**: `ide_*` MUST open a file and show a diff in the IDE for a path inside the resolved root only.

- **FR-010**: Every tool call MUST write one `activity` row: tool, task, actor, target (path, host or exchange id), outcome, duration.

- **FR-011**: Tool visibility MUST come from the per-agent binding table, so a role can be granted or denied a family without a prompt edit.

- **FR-012**: When the desktop runtime is absent, `browser_*` and `ide_*` MUST return a typed `desktop_unavailable` error; the agent loop MUST continue and the run MUST NOT fail.

- **FR-013**: A per-tool call budget MUST stop a runaway loop: exceeding it returns a terminal error and marks the step failed.

- **FR-014**: A headless/e2e mode MUST allow the browser family to target a local Playwright/Chrome instance for tests, behind the same tool contract, so the feature is testable without a GUI session.

### Key Entities

- **ToolBinding**: agent id, tool name, enabled. Extends the existing `tools` table; no new table unless the existing one cannot express it.

- **Activity row**: actor (operator or model), tool, target, outcome, task id, timestamp.

- **PtySession**: session id, task id, cwd, owner, created at, state.

- **BrowserTab**: tab id, url, title, owner engine session.

## Success Criteria

- **SC-001**: One sentinel file is readable through `fs_read`, `Bash cat`, the Files pane and `GET /api/workspace/read` with the same absolute path.

- **SC-002**: An agent completes a scripted login on a local test page using only `browser_*` tools and a screenshot proves the post-login page.

- **SC-003**: A replay with one changed parameter produces a second exchange whose diff is limited to that parameter.

- **SC-004**: 100 percent of target-touching tool calls in the test run have a matching `activity` row.

- **SC-005**: An out-of-scope host is refused by `browser_navigate`, `proxy_send` and `proxy_replay` with the same error code, and no packet is sent (verified by a capture with zero rows).

- **SC-006**: A denied tool family is absent from that agent tool list at runtime, proven by the resolved tool manifest, not by prompt text.

## Assumptions

- The desktop main process can host a loopback HTTP/WS bridge with a token minted per engine run.

- Electron `webContents.debugger` (CDP) is available on the packaged build; no extra dependency is required.

- The PTY endpoint is usable server-side without a renderer attached.

- The intercept layer already carries the scope gate; this phase wires it, it does not rebuild it.

## Dependencies and gates

- **Depends on**: 002 (browser and terminal panes), 003 (intercept gate), 015 (`workspaceRootFor`).

- **Depended on by**: 016 (roles need a tool surface to bind), 005 addendum (skills declare required tools).

- **Gates**: G-build, G-run, G-auth (bridge token), G-scope (out-of-scope matrix), G-evidence (activity coverage), G-ship.

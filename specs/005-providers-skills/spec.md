# Feature Specification: Providers, curated skills and MCP servers

**Feature Branch**: `005-providers-skills`

**Created**: 2026-11-17

**Status**: In progress (2026-12-31). 11 tasks ticked, and the provider pool is on main (`llmpool/`: pool, health, health policy), with the skill library beside it (`skills/`, `server/skill_library.go`). The task list was written before the work landed, so read it as a record, not as a to-do.

**Input**: "Configure my AI providers, load only the skills that matter, and connect MCP servers — all
from the app, with keys encrypted and nothing leaving the machine except the provider call."

## Why this phase exists

The engine currently reports `configured: false` at `/api/llm`: it is idle until a provider is set.
Ten skills are already shipped under `skills/` (`api-recon`, `api-security`, `bbot-recon`,
`codeaudit`, `edr-bypass-re`, `patch-diff`, `php2shell`, `playwright-cli`, `rea`, `scopesentry`) and
an MCP client exists in `mcphttp/client.go`. What is missing is the product surface that lets an
operator configure providers, choose a subset of the much larger `D:\skills` catalogue, and manage
MCP servers without editing files.

## User Scenarios & Testing

### User Story 1 - Configure a provider in the app (Priority: P1)

An operator adds an Anthropic or OpenAI-compatible provider, gives it a base URL and key, selects a
model, and sends a test message. The key is stored encrypted and is never printed in a log or an
API response.

**Acceptance Scenarios**:

1. **Given** no provider, **When** the operator saves a valid configuration, **Then**
   `/api/llm` reports `configured: true`, `key_set: true` and never returns the key itself.
2. **Given** a configured provider, **When** a test message is sent, **Then** a reply arrives and the
   exchange is recorded in the LLM record view.
3. **Given** a bad base URL, **When** the test is sent, **Then** the error names the connection
   failure without echoing the key or the full request headers.

### User Story 2 - Load only the important skills (Priority: P1)

The machine has a much larger skills catalogue at `D:\skills`. The operator chooses a small subset
to bundle; the rest is ignored. The app shows what is loaded and why.

**Acceptance Scenarios**:

1. **Given** the repository's ten curated skills, **When** the Skill page opens, **Then** all ten are
   listed with name, description and enabled state.
2. **Given** an enabled skill, **When** the agent needs it, **Then** its instructions are available in
   the session and no disabled skill is loaded.
3. **Given** a skill directory that fails validation, **When** the app starts, **Then** it reports
   the invalid skill and continues with the rest.

### User Story 3 - MCP servers (Priority: P2)

An operator adds an HTTP or SSE MCP server, sees its tools, enables a subset, and the agent can call
those tools. A server that is down does not stop startup.

**Acceptance Scenarios**:

1. **Given** an MCP endpoint, **When** it is added, **Then** its tool list is fetched and displayed.
2. **Given** an enabled tool, **When** the agent calls it, **Then** the call appears in the tool
   execution log with its arguments and result.
3. **Given** a server that times out, **When** the app starts, **Then** it is marked unavailable and
   the rest of the app works normally.

### Edge Cases

- A provider key must not appear in the engine log, a spec, a report, a screenshot, or a commit.
- A provider call aimed at an in-scope target must still pass the AI target gate from phase 003.
- Disabling a skill must remove it from future sessions, not only from the UI list.
- Importing a skill from `D:\skills` must copy it; it must not create a live dependency on that path.

## Requirements

- **FR-001**: Provider configuration MUST support at least Anthropic and an OpenAI-compatible base URL.
- **FR-002**: Keys MUST be encrypted at rest using the existing at-rest secret machinery and MUST be
  write-only through the API.
- **FR-003**: The UI MUST show provider, base URL, model and key-set state, never the key.
- **FR-004**: Skill loading MUST honour an explicit enable/disable list, defaulting to the ten curated
  skills in `skills/`.
- **FR-005**: A skill import MUST copy the directory into the app's skill root.
- **FR-006**: MCP servers MUST support HTTP and SSE transports through the existing `mcphttp` client.
- **FR-007**: Every AI tool call MUST pass the same scope source as the proxy gate (phase 003).
- **FR-008**: An unavailable provider, skill or MCP server MUST degrade locally, not crash startup.

## Success Criteria

- **SC-001**: A configured provider answers a test message and `/api/llm` reports it without leaking
  the key.
- **SC-002**: Disabling a skill removes it from the next session's available tools.
- **SC-003**: One dead MCP server does not delay startup beyond five seconds.

## Assumptions

- Provider calls are the only outbound traffic allowed by default; the browser and the AI target
  gate remain under the scope rule.
- The curated ten skills are the starting set; the wider `D:\skills` catalogue is an import source,
  not a runtime dependency.
- LLM host exemption in the proxy gate is narrow and configured, never a wildcard.

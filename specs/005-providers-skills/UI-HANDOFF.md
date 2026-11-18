# UI Handoff — Phase 005: Providers, Curated Skills, and MCP Servers

---
owner: planner
task: P005-T10
created: 2026-11-18
updated: 2026-11-18
status: completed
---

## 1. Scope and Directive

All UI pages for Phase 005 already exist on disk within the `web/` application. The builder was strictly prohibited from modifying frontend UI code in accordance with the Phase 005 boundary lock.

**CRITICAL DIRECTIVE FOR UI ENGINEERS / GEMINI**:
Before making any modifications to the frontend pages listed below, you MUST re-read them in full along with the API response contracts documented in this handoff.

---

## 2. Page Inventory and API Field Mapping

### 1. LLM Provider Configuration
- **File**: `web/src/app/(main)/system/llm/page.tsx`
- **Endpoints**:
  - `GET /api/llm`
  - `POST /api/llm`
  - `POST /api/llm/test`
- **Fields Contract**:
  - `configured` (bool): Whether an active LLM provider profile is configured.
  - `provider` (string): Normalized provider type (`anthropic`, `openai`, `openai-responses`, `ollama`).
  - `model` (string): Model identifier (e.g. `claude-3-5-sonnet-20241022`, `gpt-4o`).
  - `base_url` (string): Base URL of API endpoint.
  - `key_set` (bool): `true` if an encrypted API key exists in storage. **Raw key is NEVER returned over the API**.
  - `proxy` (string): Masked proxy URL.
  - `proxy_set` (bool): Whether proxy is active.

### 2. MCP Servers Management
- **File**: `web/src/app/(main)/system/mcp/page.tsx`
- **Endpoints**:
  - `GET /api/mcp`
  - `POST /api/mcp`
  - `GET /api/mcp/{id}/tools`
  - `POST /api/mcp/{id}/toggle`
- **Fields Contract**:
  - `id` (int64): Unique MCP server identifier.
  - `name` (string): Display name.
  - `transport` (string): Transport type (`stdio`, `http`, `sse`).
  - `url` / `command`: Connection target.
  - `healthy` (bool): Health check status probe result.
  - `last_error` (string): Captured degradation warning if unreachable.
  - `tools` (array): Array of discovered tool definitions `{ name, description, inputSchema }`.

### 3. Curated and Custom Skills
- **File**: `web/src/app/(main)/system/skills/page.tsx`
- **Endpoints**:
  - `GET /api/skills`
  - `GET /api/visibility/skill/{name}`
  - `POST /api/visibility/skill/{name}/toggle`
  - `POST /api/skills/upload`
- **Fields Contract**:
  - `name` (string): Directory name identifier of the skill.
  - `description` (string): Summary extracted from frontmatter.
  - `enabled` (bool): Current visibility status.
  - `mcps` (array of strings): Declared MCP dependencies.

### 4. LLM Records and Audit Logs
- **File**: `web/src/app/(main)/function/llm-records/page.tsx`
- **Endpoints**:
  - `GET /api/llm/records`
  - `GET /api/llm/records/{id}`
- **Fields Contract**:
  - `id` (int64): Record identifier.
  - `task_id` / `conversation_id`: Context correlation.
  - `provider` / `model`: Model used.
  - `prompt_tokens` / `completion_tokens` / `cost`: Metering metrics.
  - Note: Raw request headers are never captured; API keys never enter LLM records.

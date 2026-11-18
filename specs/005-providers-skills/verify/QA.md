---
owner: chief + builder
task: P005-T11
created: 2026-11-18
updated: 2026-11-18
status: closed
phase: 005-providers-skills
---

# Phase 005 QA Closure Document — Providers, Curated Skills, and MCP Servers

## 1. Executive Summary

Phase 005 has achieved complete verification across all functional requirements (FR-001 through FR-008) and success criteria (SC-001 through SC-003). Covered-existing capabilities in the Go engine were thoroughly audited and verified without regressions or unnecessary rebuilds. All decisions (D1a, D2a, D3b, D4a) are formally documented and locked.

---

## 2. Decision Record

| Decision | Selection | Rationale | Status |
|---|---|---|---|
| **D1** (Curated skills seed) | **D1a** | All 10 curated skills (`skills/*`) seeded insert-if-absent to `{auto, pentest, worker}` in `db/db.go`. Toggle-off survives re-seeding. | **Locked & Verified** |
| **D2** (Skill import) | **D2a** | Zip upload via `fsUploadSkill` copies files strictly into `config.SkillDir()`. No external filesystem path dependency retained. | **Locked & Verified** |
| **D3** (MCP tool gating) | **D3b** | Enforced per-tool visibility at `agent_visibility.mcp_tool_name` level to permit granular agent subsets. | **Locked & Verified** |
| **D4** (MCP discovery degradation) | **D4a** | Startup MCP probe executes in an asynchronous background goroutine with 90s context; startup delta < 0.1s. | **Locked & Verified** |

---

## 3. Requirements and Success Criteria Verification Matrix

| Identifier | Subject | Verify Note | Verification Summary |
|---|---|---|---|
| **FR-001** | Provider Config (Anthropic & OpenAI) | `verify/FR-001.md` | Dual provider formats normalized, tested, and stored with encryption. |
| **FR-002** | Write-Only Keys at Rest | `verify/FR-002.md` | AES-256-GCM encryption in `db/secrets.go`. Keys never leaked in GET, logs, or UI. |
| **FR-003** | UI Key Secrecy | `UI-HANDOFF.md` | UI pages present masked status (`key_set`), never raw secrets. |
| **FR-004** | Curated Skills Default Seeding | `verify/FR-004.md` | 10 curated skills seeded; toggle-off persistence verified via `db/skill_visibility_test.go`. |
| **FR-005** | Skill Upload Directory Containment | `verify/FR-005.md` | Path traversal (`../`, absolute paths) blocked; copy confined to `skillDir`. |
| **FR-006** | MCP over HTTP/SSE & Tool List | `verify/FR-006.md` | Streamable HTTP & SSE supported; per-tool enable enforced. |
| **FR-007** | Scope Source Consistency | `verify/FR-007.md` | Both proxy gate and AI target gate call identical `ScopeAllowsHost` implementation. |
| **FR-008** | Fault-Tolerant Local Degradation | `verify/FR-008.md` | Dead providers, invalid frontmatter, and unreachable MCPs log warnings without stopping the engine. |
| **SC-001** | LLM Profile Test Completion | `verify/SC-001.md` | Profile test answered cleanly; 401 error returns sanitized failure message. |
| **SC-002** | Disabled Skill Exclusion | `verify/SC-002.md` | Dynamically excluded from agent's next session; verified via `server/assembly_test.go`. |
| **SC-003** | Dead MCP Startup Delta < 5s | `verify/SC-003.md` | Async probe maintains startup delta well below 0.1s (budget 5.0s). |

---

## 4. Phase 005 Sign-Off

All acceptance scenarios are verified. Phase 005 is hereby closed.

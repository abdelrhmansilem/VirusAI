# Strix → VirusAI integration: master plan and coverage matrix

**Created**: 2026-11-22 | **Status**: planning complete, no code written | **Owner**: chief
**Sources**: VirusAI HEAD `c8a8ea9` (branch `release/0.1.0-beta`), Strix clone @ `a1ccf77` (v1.7.1, Apache-2.0) at `D:\Security\VirusHunt\strix`
**Predecessor**: `STRIX_INTEGRATION_ANALYSIS.md` (analysis only). This document converts that analysis into Spec Kit phases.

## 1. Decision

Do **not** merge the repositories and do **not** embed a Python runtime or Docker in the install path. Port the parts that change behaviour and ship the rest as an optional external engine.

| Mode | Meaning | Applies to |
|---|---|---|
| `[PORT]` | Copy/adapt Strix source with its Apache-2.0 notice retained. | Prompt text, skill content, CVSS metric tables, report field lists, dedupe prompt. |
| `[NATIVE]` | Same design and same contract, reimplemented in Go against VirusAI's types. | Agent graph, coordinator, mailboxes, tools, state store, exporters. |
| `[DESIGN]` | Concept only; no Strix code is carried over. | Scope-gate policy, integration with 014/016, UI placement. |

Rationale for `[NATIVE]`: the constitution (principle I) forbids a Docker/WSL requirement, and the agent graph must share VirusAI's scope gate, tool audit and PostgreSQL session store. A Python subprocess cannot be the primary engine without breaking invariants 2 and 3 of `PLAN-2026-11-19.md`.

The owner confirmed that direct code porting is acceptable where it helps. That lowers cost for `[PORT]` items only; it does not change the `Zero Docker` rule.
## 2. Coverage matrix - every Strix feature has an owner
| Strix capability | Source location | Phase | Mode |
|---|---|---|---|
| Root agent delegates only | `agents/prompts/system_prompt.jinja:4-12` | 019 | PORT |
| create_agent spawn, inherit_context, max 5 skills | tools/agents_graph/tools.py:495-606 | 018 | NATIVE |
| send_message_to_agent mailbox + interrupt | tools/agents_graph/tools.py:170-270 | 018 | NATIVE |
| wait_for_agents one blocking wait, 300 s default | tools/agents_graph/tools.py:294-490 | 018 | NATIVE |
| view_agent_graph tree snapshot | tools/agents_graph/tools.py:118-166 | 018 | NATIVE |
| agent_finish structured completion report | tools/agents_graph/tools.py:610-751 | 018 | NATIVE |
| stop_agent graceful stop + cascade | tools/agents_graph/tools.py:755- | 018 | NATIVE |
| Agent statuses / active vs terminal sets | core/agents.py:25-38 | 018 | PORT |
| Per-agent session + resume snapshot | core/agents.py:41-53,637-684 | 018 | DESIGN |
| Budget stop/pause, reserve, wake | core/agents.py:91-231, core/runner.py:254-259 | 018 | NATIVE |
| Subagent turn limits, idle auto-resume, recovery | core/execution.py:391,457,539,693,1156 | 018 | NATIVE |
| Threat model get/save/amend, mandatory re-read | tools/threat_model/tools.py:481,521,640 | 019 | PORT |
| Scan modes quick / standard / deep / diff | skills/scan_modes/*.md | 019 | PORT |
| Discovery then validation then reporting chain | system_prompt.jinja:321-434 | 019 | NATIVE |
| Skill cap 1-3 / max 5, specialisation | system_prompt.jinja:400-420 | 019+005B | PORT |
| Coverage record/update/list + reconciliation | tools/coverage/tools.py:378,453,507 | 019 | NATIVE |
| Notes / todo / think tools | tools/notes/tools.py:345-486, tools/todo/tools.py | 019 | PORT |
| Web search tool | tools/web_search/tool.py | 019 | NATIVE |
| 77 internal skills, 11 categories (67 installable) | skills/**/*.md | 005B | PORT |
| On-demand load_skill | tools/load_skill/tool.py | 005B | NATIVE |
| Strict report schema (PoC, remediation, counterevidence) | tools/reporting/tool.py:155-332,982- | 020 | PORT |
| Server-side CVSS 3.1 from 8 metrics | tools/reporting/tool.py:30-60,135-150 | 020 | PORT |
| http_exchange_ids bound to live proxy | tools/reporting/tool.py, tools/proxy/tools.py | 020 | DESIGN |
| code_locations path validation, fix verification | tools/reporting/tool.py:41-60,335-355 | 020 | PORT |
| LLM dedupe, separate model, root-cause based | report/dedupe.py:68-136,347-416 | 020 | NATIVE |
| penetration_test_report.md, per-vuln MD, JSON, CSV | report/writer.py:139-198 | 020 | NATIVE |
| SARIF 2.1.0 (findings.sarif) | report/sarif.py | 020 | NATIVE |
| coverage.json, run.json | report/coverage.py, report/runs.py | 020 | NATIVE |
| Headless -n, exit codes 0/1/2 | interface/cli.py, AGENTS.md | 022 | NATIVE |
| GitHub Action PR gating, diff scope | Strix README.md:263-295 | 022 | DESIGN |
| Docker Kali sandbox + tool belt | containers/Dockerfile, runtime/session_manager.py | 021 | DESIGN |
| Caido proxy + proxy tools | tools/proxy/* | none | NOT IMPORTED: 003 is stronger |
| MCP client config | tools/mcp/* | none | NOT IMPORTED: 005 registry exists |
| Run viewer SPA / TUI | interface/viewer, interface/tui | none | NOT IMPORTED: 009/011 UI exists |
| Resume/session persistence | report/state.py | none | NOT IMPORTED: Postgres sessions exist |
| Budget/cost ledger | report/usage.py, pricing.py | none | NOT IMPORTED: budget.go + llm_usage exist |
| Cloud CLI / billing / auth | interface/cloud/* | none | OUT OF SCOPE |

## 3. Phase order

The frozen plan (PLAN-2026-11-19.md) is unchanged: 017 then 002 then 015 then 014 then 016 then 005A then 015 S3-S4. The Strix phases slot in after it: 018 needs 016 roles and 014 tools, 005B needs 005A importer and manifest, 020 needs the FP-gate columns.

018 agent graph runtime (P1, native) -> 019 hunting methodology (P1, prompt + tools) -> 020 finding integrity/export (P1, CVSS + SARIF + FP gate) -> 005B Strix skill pack (P2, parallel with 018 once 005A closes) -> 021 external Strix engine (P2, optional, Docker) -> 022 headless + CI (P3).

018 and 005B can be built in parallel: one imports behaviour, the other content. 019 depends on 018; 020 depends on 019 and the FP-gate data; 021 is last because it is the only phase that can bypass the scope gate; 022 consumes 020 exporters.

A phase may be specified now and built later. No phase in this document authorises code today.

## 4. Invariants carried from the frozen plan

1. One gate. Every packet sent to a target passes intercept/target_gate.go. The external engine in 021 is the only exception risk, handled by default-deny policy, not by trust.
2. One auditor. Every tool call writes an activity row with actor, target and outcome. New tools in 018/019/020 use ToolSet/writeTool, never a direct HTTP call.
3. Finder is not validator. 019 binds to 016 state machine; it does not re-implement it. 021 imports Strix hits as candidate with actor tool.
4. One root. Threat-model repository paths and code_locations.file resolve through workspaceRootFor and stay relative.
5. Install is the product. Docker is opt-in in 021. Without Docker the rest of VirusAI runs unchanged and the UI says why the capability is off.

## 5. Constitution check

018: no new dependency, child scope subset, completion report cites artifacts, no upstream code, graph view in UI, no keys in snapshot.
019: no new dependency, all target tools gated, validation chain mandatory, skill text keeps notice, tools in app, no keys in notes.
020: Go lib only, traffic ids checked, PoC + counterevidence required, Apache notice, export reachable in UI, keys redacted in SARIF.
005B: files only, import summary, NOTICE updated, Skills page, pattern scan.
021: opt-in Docker, default-deny plus lab or proxy, importer keeps evidence, external process, disabled state shown, provider key in bridge config only.
022: CLI flag, scope file required, same gates, shell launches it, no keys in CI logs.

## 6. Documents in this suite

018-agent-squad-runtime/spec.md, plan.md, tasks.md - native graph runtime: spawn, message, wait, lifecycle, budget, graph UI.
019-hunting-methodology/spec.md, plan.md, tasks.md - threat model, scan modes, orchestration contract, validation chain, notes/coverage.
020-finding-integrity/spec.md, plan.md, tasks.md - strict report schema, CVSS, FP gate, dedupe, SARIF/JSON/CSV/MD exports.
005B-strix-skill-pack/spec.md, plan.md, tasks.md - 78-skill import, provenance, tool-agnostic rewrite, skill cap.
021-external-strix-engine/spec.md, plan.md, tasks.md - MCP bridge, importer, scope policy, Docker preflight.
022-headless-ci/spec.md, plan.md, tasks.md - one-shot CLI, exit codes, GitHub Action.

## 7. Risks and non-goals

Scope bypass is the highest risk: Strix container has NET_ADMIN/NET_RAW and ignores the gate. 021 is default-deny and lab-only unless proxy routing is built and tested. No external Strix run against a real target before SH-01/SH-02 from 017 close.

Cost: a graph of 20 agents at 500 turns is not affordable here. 018 must enforce per-agent turn caps and a run-level budget before 019 enables reactive spawning.

Prompt bloat: up to 67 installed Strix skills plus 50 from 005A exceed the description budget. 005B namespaces the pack; 019 enforces 1-3 skills per agent, max 5.

Status vocabulary collision: 016 specifies draft/candidate/critiqued/validated; the DB uses pending/in_progress/confirmed. 020 keeps lifecycle in event rows and does not overwrite the human disposition column.

Not in scope: Strix Cloud/billing, Strix TUI and viewer SPA, a native Kali sandbox for the primary engine, package publishing, replacing 003 proxy, replacing 005 MCP client.

## 8. Implementation note on migration numbers

Migration numbers in the phase plans (0010 to 0013) are placeholders showing the intended sequence. The frozen plan still has 015 S3-S4 before 018, and that work may add migrations. At implementation time assign the next free number in `db/migrations/` and update the affected plan and tasks file. Never renumber an existing migration.

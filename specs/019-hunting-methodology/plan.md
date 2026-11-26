# Implementation Plan: Hunting Methodology

**Feature Branch**: `019-hunting-methodology` | **Spec**: `spec.md` | **Created**: 2026-11-22
**Status**: ready for implementation; blocked until 016 and 018 are closed.

## Technical Context

- Prompts live in `agent_prompts` (DB) and are rendered by the existing renderer in `agent/promptcatalog.go` / `agent/prompt.go`.
- New tools are `actool.CoreTool` handlers in a new `agent/hunting_tools.go`, registered in `agent/toolcatalog.go`.
- New persistence: `db/migrations/0011_threat_models.sql` for models, amendments, notes, todos. Coverage reuses `db/coverage_ledger.go`.
- Scan modes are data in a Go manifest or a DB table; FR-006 requires data-driven changes.
- No Python, no Docker.

## Port manifest (Strix @ a1ccf77)

| Strix source | VirusAI target | Mode | Note |
|---|---|---|---|
| `skills/coordination/root_agent.md` | root prompt block | PORT | Keep the no-hands-on rule and the finish checklist |
| `system_prompt.jinja:4-12` | root directive | PORT | Same rule, adapted to VirusAI role names |
| `system_prompt.jinja:244-280` | vulnerability focus block | PORT | Priority list, real-impact rule |
| `system_prompt.jinja:282-434` | multi-agent block | PORT then bound | Replace "spawn" wording with 018 tools; drop persistence exaggeration |
| `skills/scan_modes/quick.md` | `quick` mode data | PORT | Time boxed, high-impact only |
| `skills/scan_modes/standard.md` | `standard` mode data | PORT | Full surface, systematic |
| `skills/scan_modes/deep.md` | `deep` mode data | PORT | Bounded by run budget |
| `skills/scan_modes/diff.md` | `diff` mode data | PORT | Changed files only |
| `tools/threat_model/tools.py:481,521,640` | three CoreTools | PORT contract | Normalisation and section validation ported |
| `tools/coverage/tools.py:378,453,507` | existing ledger wrapper | NATIVE | Update in place, no duplicate rows |
| `tools/notes/tools.py:345-486` | notes CoreTools | PORT | Attributed edits |
| `tools/todo/tools.py` | todo CoreTools | PORT | Owner and state |
| `tools/thinking/tool.py` | think CoreTool | PORT | Private |
| `tools/web_search/tool.py` | web search CoreTool | NATIVE | Through existing egress controller |

## Constitution check

- Principle I: no new dependency. Green.
- Principle II: web search and all hunting tools use the one gate and the one auditor. Green.
- Principle III: FR-011 makes PoC and replay structural. Green.
- Principle IV: ported text keeps Apache-2.0 notice; no code is copied into Go unchanged. Green.
- Principle V: prompt controls and coverage view appear in the existing UI. Green.
- Principle VI: notes and models contain no provider keys; add a pattern scan on write. Green.

## Project structure

```
db/migrations/0011_threat_models.sql    models, amendments, notes, todos
db/threat_model.go                      store
agent/scan_modes.go                     mode manifest and validation
agent/hunting_tools.go                  threat model, coverage, notes, todo, think, web search
agent/hunting_prompt.go                 root/hunter prompt blocks and interpolation
agent/hunting_workflow.go               chain enforcement (discovery -> validate -> report)
agent/hunting_tools_test.go             tool contract tests
agent/hunting_workflow_test.go          chain and finish-gate tests
web/src/pages/ThreatModel.tsx           model view with amendments
web/src/pages/Coverage.tsx              coverage ledger view
NOTICE                                  attribution for ported prompt text
```

## Implementation order

1. Data model and store. Migration 0011, threat models, amendments, notes, todos. Test round trip.
2. Scan modes as data. Four entries with phases, time box, class list, skip list. Test mode validation and diff history fallback.
3. Threat-model tools. Normalisation, section validation, amendment append, fold at finish. Test alias and injection cases.
4. Prompt blocks. Port and adapt the four Strix sections; render conditionally by role and mode. Assert prompt size stays under the existing budget.
5. Chain enforcement. Bind to 016: discovery cannot file, validator needs PoC + replay, reporter needs both. Test all three refusal paths.
6. Coverage tools. Wrap the existing ledger; implement update-in-place and `needs_follow_up` reconciliation. Test duplicate key.
7. Small tools. Notes, todo, think, web search through egress. Test attribution and audit rows.
8. Finish gate. Refuse finish with open follow-ups unless each has a reason. Write gate evidence.

## Test plan

- Unit: mode validation, target normalisation, section validation, amendment append, duplicate coverage key.
- DB: model round trip, amendment ordering, note attribution, todo state.
- Security: worker cannot file; web search audited; repository path cannot escape workspace root.
- Integration: one run per mode with a stub provider; assert phase lists and time boxes.
- Regression: `go test ./...` and `tsc --noEmit`.

## Risk mitigations

- Prompt bloat: only the selected mode and the agent's assigned skills are injected; the full mode catalogue stays out of the prompt.
- Over-enforcement: the finish gate can be satisfied by an explicit operator acceptance reason, so a blocked scan can still close honestly.
- Strix's "no give up" rule is omitted on purpose; the prompt says persist within budget and pivot when a path is exhausted.

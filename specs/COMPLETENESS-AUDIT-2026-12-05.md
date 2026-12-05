# Specs completeness audit — 2026-12-05

Method: read `specs/README.md` + `specs/HANDOFF-2026-11-28.md`, counted every
`tasks.md` checkbox, and probed the code for the files/symbols each phase
declares. Checkbox state alone is not trusted (016 has real code with 0 ticks;
005A has 8/8 with the commit landed).

Branch: `release/0.2.0-beta` @ `fda527b`. Working tree has 6 uncommitted files
(018 noTargetTools + gofmt cleanup) — see §5. `go build ./...` is green.

## 1. Verdict table

| Spec | Declared | Code probe | Verdict | Exact gap |
|---|---|---|---|---|
| 001 engine-baseline | implemented | cmd/, server/, pgkit/ present | COMPLETE | — |
| 002 ide-workspace | in progress | terminal/browser/editor code present | NEARLY | SC-006 live cert-pin run never recorded |
| 003 interceptor | implemented + verified | intercept/, traffic/ present, 12 tests | COMPLETE | — |
| 004 memory-projects | 004A done, 004B deferred | projects/sessions/memory present | COMPLETE (004A) | 004B per-project roots deliberately deferred |
| 005 providers-skills | complete | providers, MCP registry, skill loader | COMPLETE | curation continued in 005A (landed) |
| 005A skill-library | in progress | `skills/library.json`, `cmd/skillimport`, `server/skill_library.go`; QA.md 8/8 | COMPLETE | — |
| 005B strix-skill-pack | not started | no `skills/strix`, no `scripts/import-strix-skills.go` | MISSING | 18/18 tasks |
| 006 distribution | portable built | installer skeleton, no signing | PARTIAL | code signing, auto-update, icon are owner/ops gates |
| 007 disposable-identities | implemented | identities/ + engine APIs | COMPLETE | — |
| 008 backend-hardening | implemented | FR-A..D verify/ present, QA.md | COMPLETE | — |
| 009 unified-ide-omni-ui | implemented + verified | web/ IDE, Omni HUD | COMPLETE | — |
| 010 workspace-proxy-omni-polish | in progress | raw editor, themes present | MOSTLY | no closing verify file |
| 011 web-app-platform | implemented + verified | web/ static export | COMPLETE | — |
| 012 desktop-production-hardening | in progress | 23/23 tasks ticked | MOSTLY | open items tracked in 023 |
| 013 code-review-fixes | in progress | 54/69 | PARTIAL | 15 tasks: web e2e suite (7), golang-migrate/schema_migrations (3), CI hardening (govulncheck, npm audit, Renovate, SBOM, make) |
| 014 platform-control-plane | code complete | 9/10, verify/ + QA.md | CODE COMPLETE | T-10 final gate waits on packaged-desktop ship (owned by 023) |
| 015 project-context | complete | commits 3bea1c0..fabc622, QA.md | COMPLETE | — |
| 016 agent-squad | complete | d89e4c3, migration 0010, 30+ tests | COMPLETE | tasks.md never ticked — documentation debt only |
| 017 security-hardening | complete | 8851c02 S1-S8 | COMPLETE | — |
| 018 agent-squad-runtime | in progress | graph.go/graph_snapshot.go/db store/tools/tests present | PARTIAL (~70%) | see §2 |
| 019 hunting-methodology | not started | no scan_modes.go / threat_model.go / hunting_workflow.go; no threat-model tools | MISSING | 27/27 tasks |
| 020 finding-integrity | not started | no report/cvss.go, no report/sarif.go, no strict report tool | MISSING | 25/25 tasks |
| 021 external-strix-engine | not started | no strix_preflight.go, no bridge/strix | MISSING | 29/29 tasks |
| 022 headless-ci | not started | no internal/headless | MISSING | 15/15 tasks |
| 023 v0.2.0-beta-hardening | partial | proxy attribution/repeater/hardening landed | PARTIAL | 40 tasks open; several are owner/ops gates (signing, Defender, clean VM, release artifacts) |
| 024 agent-families-validation-tiers | not started | no `agent/families/`, no families symbol anywhere | MISSING | 36/36 tasks |

## 2. Spec 018 — what the code already has vs what is missing

Already in the tree (verified, not just claimed):
- `db/migrations/0011_agent_graph.sql`, `db/agent_graph.go` store
- `agent/graph.go` (statuses incl. `budget_paused`, spawn/send/wait/stop/graph/terminal notice,
  interrupts map, `SetParkResumeHooks`, `MaxIdleRechecks = 3`)
- `agent/graph_snapshot.go`, 11 coordinator tests
- `server/graph_tools.go` six tools wired into `orchestrationTools()`, spawn hook creating a real
  child task, stop hook pausing it
- `server/graph_tools_test.go`: `TestRootCannotAgentFinish`, `TestToolCallsAreAudited`,
  `TestSquadSpawnChildTask`

Missing (this is the real remaining work):
1. `TestWorkerCannotSpawn` (T020) — manifest must drop squad tools for non-manage roles.
2. T022 interrupt-on-message mid-turn: the `interrupts` channel is stored/deleted but no turn loop
   consumes it.
3. T024 budget policy wiring: `SetParkResumeHooks` is defined but never called by the server;
   nothing parks an agent as `budget_paused` before the next LLM call, nothing resumes it.
4. T025 idle auto-resume: `MaxIdleRechecks = 3` and "stall notice" are declared but unused.
5. T023 crash/unexpected-exit terminal notices are not emitted from the runtime.
6. T026 integration test with two real workers + stub provider.
7. T027 `GET /api/tasks/{id}/agent-graph` — file `server/graph_api.go` does not exist, no route.
8. T028/T029 web page + sidebar entry — no agent-graph route in `web/`.
9. T030/T031 `verify/G-*.md` + critic note — `specs/018-agent-squad-runtime/verify/` is empty.
10. tasks.md checkboxes all still `[ ]`.

## 3. Dependency order (and why)

```
018 finish ──► 019 hunting-methodology ──► 020 finding-integrity ──► 021 external-strix
     │                │                          │                        │
     │                └────────► 022 headless-ci ◄┘                        │
     └──► 005B strix-skill-pack (independent of 019/020)                   │
                            └────────────► 024 agent families ◄────────────┘
                                                    └──► 023 release ship
```

- 019 needs 018's spawn/wait (hunter spawn requires a threat model; chain enforcement reuses
  the 016 lifecycle).
- 020 is self-contained but 021 and 022 both import its CVSS + exporter + dedupe.
- 005B only needs the 005A manifest schema (landed) — it can run in parallel with 018.
- 024 depends on 019/020 state machines.
- 023 release is last and half its tasks are owner gates.

## 4. Corrections to the task files (before coding 019/020/021)

Migration numbers in the task files are stale — 0011 was consumed by 018:

| Task file says | Must be |
|---|---|
| 019 `0011_threat_models.sql` | `0012_threat_models.sql` |
| 020 `0012_finding_integrity.sql` | `0013_finding_integrity.sql` |
| 021 `0013_external_scans.sql` | `0014_external_scans.sql` |

## 5. Working tree state

`git status --short`:
- `intercept/target_extract.go` — adds the six 018 squad tools to `noTargetTools` (correct and
  required: they never dial a target).
- `server/graph_tools.go`, `server/graph_tools_test.go`, `server/project_filters_test.go`,
  `server/role_manifest.go`, `server/findings_groups.go` — gofmt/alignment plus the 018 test
  harness. Commit as one unit once the 018 tests pass.

## 6. Recommended start

1. Close 018 (API + budget/idle wiring + tests + verify notes) — highest value per hour, in flight.
2. 005B in parallel (no dependency on 018, importer follows the 005A pattern).
3. 019 then 020; renumber migrations first.
4. 021, 022, 024.
5. 023 release only after the owner authorizes artifact builds.
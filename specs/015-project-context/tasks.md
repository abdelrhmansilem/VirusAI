# Tasks - phase 015: project context

---

owner: chief

created: 2026-11-19

status: implemented (engine) — UI handoff signed, web edits pending

---

One line per task. Fields: owner | input files | exact output path | done-criteria | out-of-bounds.

Order is execution order. Phase 014 T-01 is blocked until T-02 is green.

- [x] T-01 builder | in: `db/migrations/0007_*`, `db/db.go` migration runner, `db/projects.go` | out: `db/migrations/0008_project_task_link.sql`, `db/projects_backfill.go`, `db/projects_backfill_test.go` | done: column and index exist on a fresh DB and on a copy of the live DB; orphan tasks adopted by the active project; second run is a no-op; no project deleted; logged count | OOB: no schema.sql edit for existing tables, no data deletion, no live 8790/8791/8792 restart |

- [x] T-02 builder | in: `server/workspace.go`, `server/workspace_tools.go`, `server/manager.go` work dir helpers | out: `server/workspace_root.go`, `server/workspace_root_test.go` | done: `workspaceRootFor` returns project/task/engine with a source; `safeJoin` rejects 8 escape payloads; missing project root returns `project-missing` and does not fall through | OOB: no handler rewrites yet, no UI |

- [x] T-03 builder | in: `server/workspace.go`, `server/router.go` | out: re-rooted handlers + `GET /api/workspace/root`, `server/workspace_contract_test.go` | done: every existing route keeps method and status codes; root endpoint reports path and source; web-mode list/read/write/upload/download/delete pass against a project root | OOB: no route removal, no response shape change |

- [x] T-04 builder | in: `server/workspace_tools.go`, agent Bash working directory wiring | out: tools and Bash cwd use `workspaceRootFor`, test asserting one sentinel file is visible from both | done: sentinel read through HTTP API, agent tool and Bash with the same absolute path | OOB: no new agent tools (014 owns those) |

- [x] T-05 builder | in: `server/findings*.go`, `server/stats*.go`, `server/projects.go`, `server/activity*.go`, `server/traffic*.go` | out: `?project=` filters, `GET /api/projects/{id}/overview`, `confirm_tasks` guard, tests | done: filter returns a subset of the unfiltered set on every endpoint; unknown id returns empty; delete guard returns 409 with the real count | OOB: no auth model change, no traffic store schema change |

- [x] T-06 planner then UI owner | in: `web/src/stores/project-store.ts`, `web/src/app/(main)/dashboard/page.tsx`, `web/src/components/ide/files-pane.tsx`, sidebar config, `web/src/lib/api.ts` | out: `specs/015-project-context/UI-HANDOFF.md` | done: note names every file, the exact endpoint per widget, the project switch transition table, and the removal list | OOB: builder must not edit `web/**` before the handoff is signed |

- [x] T-07 builder | in: all outputs above | out: `specs/015-project-context/verify/*.md` | done: G-build, G-run, G-scope matrix, SC-001 numeric diff, SC-002 four-surface sentinel, SC-003 route contract, SC-004 web mode, SC-005 path matrix; each note holds the command and the observed output | OOB: no claim without captured output; no live instance restart |

- [x] T-08 chief + qa | in: all verify notes, `spec.md`, `plan.md` | out: `specs/015-project-context/QA.md` | done: every FR and SC has evidence or an explicit gap; the phase is marked Implemented only when all P1 scenarios pass on a clean data dir | OOB: no ship claim while a gate is red |

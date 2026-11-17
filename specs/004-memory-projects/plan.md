# Technical plan - phase 004A: projects, sessions, memory recall

**Feature Branch**: `004-memory-projects` | **Status**: In progress (engine slice)
**Owner**: chief (engine) | UI for this surface: Gemini, later phase

## Scope of this slice

Build the engine half of spec 004:

1. `projects` - one active project at a time, owning sessions and memory facts.
2. `project_sessions` - a working block bound to a project, with a scope snapshot taken at start.
3. `memory_facts` - identity / engagement / lesson facts with provenance and a
   confirmed-vs-hypothesis state; lessons can only be created by promoting a confirmed finding.
4. Memory recall - the active project's facts are injected into the worker and planner system
   prompts at task start, with a character budget.

### Non-goals (explicitly deferred)

- **Notes stay files on disk.** The web UI already writes markdown under `notes/` in the workspace
  with images under `notes/img/`; that satisfies FR-003/FR-004 operationally. No second note store
  is created. Binding a project to its own workspace root (per-project `notes/`) is 004B.
- No change to `wsResolve` / the workspace API base directory.
- No exploration-session rewrite. `GET /api/exploration/main-sessions` keeps working unchanged.
- No UI work. Endpoint shapes below are the contract Gemini builds against later.

## Data model (migration `db/migrations/0005_projects_memory.sql`)

`schema.sql` is the idempotent base executed on every start; **new DDL goes in a numbered
migration** (rule in `db/db.go`). Add `0005_projects_memory.sql`, never edit 0001-0004.

```sql
CREATE TABLE IF NOT EXISTS projects (
    id             BIGSERIAL PRIMARY KEY,
    name           TEXT NOT NULL,
    description    TEXT NOT NULL DEFAULT '',
    workspace_root TEXT NOT NULL DEFAULT '',
    active         BOOLEAN NOT NULL DEFAULT false,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_projects_name ON projects (lower(name));
-- At most one active project. The partial unique index makes the invariant a
-- database property, not a handler convention.
CREATE UNIQUE INDEX IF NOT EXISTS idx_projects_one_active ON projects ((active)) WHERE active;
DROP TRIGGER IF EXISTS trg_projects_upd ON projects;
CREATE TRIGGER trg_projects_upd BEFORE UPDATE ON projects
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE IF NOT EXISTS project_sessions (
    id             BIGSERIAL PRIMARY KEY,
    project_id     BIGINT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    title          TEXT NOT NULL DEFAULT '',
    started_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    closed_at      TIMESTAMPTZ,
    summary        TEXT NOT NULL DEFAULT '',
    scope_snapshot JSONB NOT NULL DEFAULT '{}'::jsonb
);
CREATE INDEX IF NOT EXISTS idx_project_sessions_project
    ON project_sessions(project_id, started_at DESC);

CREATE TABLE IF NOT EXISTS memory_facts (
    id           BIGSERIAL PRIMARY KEY,
    -- NULL project_id is reserved for identity facts (who the operator is),
    -- which are global by design. Engagement and lesson facts are project-bound.
    project_id   BIGINT REFERENCES projects(id) ON DELETE CASCADE,
    layer        TEXT NOT NULL CHECK (layer IN ('identity','engagement','lesson')),
    state        TEXT NOT NULL DEFAULT 'hypothesis'
                 CHECK (state IN ('hypothesis','confirmed')),
    text         TEXT NOT NULL,
    source_kind  TEXT NOT NULL DEFAULT 'operator',
    source_id    BIGINT,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_used_at TIMESTAMPTZ,
    CHECK (layer = 'identity' OR project_id IS NOT NULL)
);
CREATE INDEX IF NOT EXISTS idx_memory_facts_project
    ON memory_facts(project_id, layer, state);
-- A finding can produce one lesson per project; the guard is the index, not a handler check.
CREATE UNIQUE INDEX IF NOT EXISTS idx_memory_lesson_source
    ON memory_facts(project_id, source_kind, source_id)
    WHERE layer = 'lesson' AND source_id IS NOT NULL;
```

## API contract

All routes are registered in `server/server.go` next to the existing route groups and are covered
by the same `requireAuth` wrapper. JSON helpers: `writeJSON`, `writeErr`. Path ids use
`r.PathValue("id")` + `strconv.ParseInt`.

Memory fact JSON:

```json
{"id":1,"project_id":2,"layer":"engagement","state":"confirmed","text":"...",
 "source_kind":"operator","source_id":null,"created_at":"...","last_used_at":null}
```

Project JSON adds counts:

```json
{"id":1,"name":"Client A","description":"","workspace_root":"","active":true,
 "created_at":"...","updated_at":"...","session_count":2,"fact_count":5}
```

| Method | Path | Body / query | Result |
|---|---|---|---|
| GET | `/api/projects` | - | `{"projects":[...]}` newest first |
| POST | `/api/projects` | `{"name","description?","workspace_root?"}` | `{"project":{...}}`, 400 empty/duplicate name |
| GET | `/api/projects/active` | - | `{"project":{...}}` or `{"project":null}` |
| GET | `/api/projects/{id}` | - | `{"project":{...}}`, 404 |
| PATCH | `/api/projects/{id}` | `{"name?","description?","workspace_root?"}` | `{"project":{...}}` |
| POST | `/api/projects/{id}/activate` | - | `{"project":{...}}` (deactivates the previous one in one statement) |
| DELETE | `/api/projects/{id}` | `?confirm_sessions=N` | 409 `{"error":"project has N sessions","session_count":N}` when missing/mismatched; otherwise `{"deleted":true}` |
| GET | `/api/projects/{id}/sessions` | - | `{"sessions":[...]}` newest first |
| POST | `/api/projects/{id}/sessions` | `{"title?"}` | `{"session":{...}}`; snapshot `{task_id, scope:[...], captured_at}` from the active task's `task_scope` rows (empty object when no active task) |
| PATCH | `/api/sessions/{id}` | `{"title?","summary?","close?"}` | `{"session":{...}}`; `close:true` sets `closed_at` once |
| DELETE | `/api/sessions/{id}` | - | `{"deleted":true}` |
| GET | `/api/memory` | - | `{"facts":[...]}` identity facts only (project_id null) |
| POST | `/api/memory` | `{"text"}` | `{"fact":{...}}` identity fact, confirmed |
| GET | `/api/projects/{id}/memory` | `?layer=&state=` | `{"facts":[...]}` project facts |
| POST | `/api/projects/{id}/memory` | `{"layer":"engagement","text","state?"}` | `{"fact":{...}}`; `layer:"lesson"` => 400 `"lessons are promoted from confirmed findings"` |
| PATCH | `/api/memory/{id}` | `{"text?","state?"}` | `{"fact":{...}}`; layer immutable |
| DELETE | `/api/memory/{id}` | - | `{"deleted":true}` |
| POST | `/api/projects/{id}/memory/promote` | `{"finding_id","text"}` | `{"fact":{...}}` lesson, confirmed, `source_kind:"finding"`; 404 unknown finding, 409 finding not confirmed, 409 already promoted |

Validation: `text` trimmed, 1-2000 chars; `state` in `hypothesis|confirmed`; identity facts are
always `confirmed`.

## Promotion rule (product gate)

`lesson` facts cannot be created through the generic POST. The only path is
`POST /api/projects/{id}/memory/promote`, which requires `findings.status = 'confirmed'` for the
given finding. A duplicate promotion is a 409 backed by `idx_memory_lesson_source`. This is the
product version of the agency rule: only a confirmed finding may write a lesson, and chat cannot
bypass it.

## Recall integration

- `db.RenderMemory(facts []MemoryFact, maxChars int) string` - header per layer, every hypothesis
  line labelled `UNCONFIRMED`, hard budget (1400 chars).
- `server/memory_recall.go` - `memoryBlock()` resolves the active project, loads identity facts
  (global) + that project's facts ordered `identity, lesson, engagement`, renders, and best-effort
  stamps `last_used_at` on the recalled ids.
- `agent.Worker.SetMemoryBlock` / `agent.Planner.SetMemoryBlock` - appended after the existing
  lessons block in `workerSystem` / `plannerSystem` (worker.go:450, planner.go:514).
- Wire once at task start next to `s.wireTaskLessons(t, wk, pl)` in
  `server/task_llm.go:772`. No active project => no block, no error.

## Files

| File | Action |
|---|---|
| `db/migrations/0005_projects_memory.sql` | new |
| `db/projects.go`, `db/projects_test.go` | new |
| `db/memory.go`, `db/memory_test.go` | new |
| `server/projects.go`, `server/projects_api_test.go` | new |
| `server/memory.go`, `server/memory_api_test.go` | new |
| `server/memory_recall.go`, `server/memory_recall_test.go` | new |
| `server/server.go` | register routes only |
| `agent/worker.go`, `agent/planner.go` | add `memoryBlock` field + setter + append in system prompt |
| `server/task_llm.go` | one wiring call |

## Tests (must pass)

- `db`: create/get/update/delete project; duplicate name rejected; activation leaves exactly one
  active; delete guard counts sessions; session create/close idempotent close; memory identity is
  global, engagement is isolated per project, lesson promotion requires source, duplicate source
  rejected; `RenderMemory` budget + `UNCONFIRMED` label.
- `server`: every route above, including 404/409/400 cases; lesson POST 400; promote unconfirmed
  409; promote confirmed 200 then duplicate 409; recall block contains active project fact and
  does not contain the other project's fact.
- `go build ./...` clean.

## Acceptance for this slice (G2 evidence)

Run a **second, isolated engine instance** - `-addr 127.0.0.1:8890 -proxy 127.0.0.1:8891
-pg-port 8892 -data <temp dir> -pg-home <repo>\pgsql` - so the live app on 8790/8791/8792 is
never restarted. Create a project, activate it, add an engagement fact, start a session, promote
nothing, and read the facts back; then create a second project and prove the first project's facts
are absent. Stop the instance and delete the temp dir.

## Out of bounds for this slice

`web/`, `run-desktop.bat`, `specs/004-memory-projects/tasks.md` (Gemini's), `desktop/`, existing
migration files, existing endpoint behaviour, new dependencies, any restart of the running app.

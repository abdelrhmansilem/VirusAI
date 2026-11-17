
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

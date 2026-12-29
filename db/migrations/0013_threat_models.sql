-- 019 Hunting Methodology, phase 1: the shared threat model per target, its
-- append-only amendments, and the run's notes and todos (spec T001).
--
-- Everything is additive and idempotent. The threat model is unique per
-- (task, target) because the spec's whole point is that one run has one model
-- per target rather than one per agent: two agents hunting the same target must
-- read the same body, and a disagreement is recorded as an amendment instead of
-- overwriting it.

CREATE TABLE IF NOT EXISTS threat_models (
    id         BIGSERIAL PRIMARY KEY,
    task_id    BIGINT NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
    -- Normalised target key: the host or repository path the model describes.
    target_key TEXT NOT NULL,
    body       TEXT NOT NULL DEFAULT '',
    -- Scan mode the model was written under, so a reader can tell a quick
    -- orientation model from a deep one.
    mode       TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (task_id, target_key)
);
CREATE INDEX IF NOT EXISTS idx_threat_models_task ON threat_models(task_id, id);

-- Append-only amendments. The body above is never rewritten by an amendment;
-- accepted_at is the only mutable field, and it records that the root folded the
-- amendment into the body (or accepted it with a reason) before finishing.
CREATE TABLE IF NOT EXISTS threat_model_amendments (
    id              BIGSERIAL PRIMARY KEY,
    model_id        BIGINT NOT NULL REFERENCES threat_models(id) ON DELETE CASCADE,
    agent_id        TEXT NOT NULL DEFAULT '',
    body            TEXT NOT NULL,
    accepted_at     TIMESTAMPTZ,
    accepted_reason TEXT NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_threat_model_amendments_model ON threat_model_amendments(model_id, id);

-- Run notes: attributed, append-only, scoped to the task.
CREATE TABLE IF NOT EXISTS run_notes (
    id         BIGSERIAL PRIMARY KEY,
    task_id    BIGINT NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
    agent_id   TEXT NOT NULL DEFAULT '',
    body       TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_run_notes_task ON run_notes(task_id, id);

-- Run todos: owned work items with a target surface and a state.
CREATE TABLE IF NOT EXISTS run_todos (
    id         BIGSERIAL PRIMARY KEY,
    task_id    BIGINT NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
    owner      TEXT NOT NULL DEFAULT '',
    surface    TEXT NOT NULL DEFAULT '',
    state      TEXT NOT NULL DEFAULT 'open',
    body       TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_run_todos_task ON run_todos(task_id, id);

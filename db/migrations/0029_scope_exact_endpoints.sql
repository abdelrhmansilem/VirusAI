-- 024 T050 / FR-010: the exact-endpoint scope profile, per engagement.
--
-- The host gate's scope is a set of pinned hosts: on a pinned host every path and
-- query is allowed. An owner who wants "this one endpoint, nothing else" needs a
-- narrower statement, and it belongs next to the scope it narrows rather than in
-- a separate gate.
--
-- Opt-in: no rows means no profile, and the gate behaves exactly as before.
-- Fail-closed: the rows are parsed as one profile when the gate loads them, and
-- one malformed rule rejects the whole profile there - nothing is filtered out
-- here, because a loader that drops what it cannot read leaves a scope wider than
-- the one that was written.

CREATE TABLE IF NOT EXISTS scope_exact_endpoints (
    id         BIGSERIAL PRIMARY KEY,
    task_id    BIGINT NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
    position   INTEGER NOT NULL DEFAULT 0,
    rule       TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_scope_exact_endpoints_rule
    ON scope_exact_endpoints(task_id, rule);

CREATE INDEX IF NOT EXISTS idx_scope_exact_endpoints_task
    ON scope_exact_endpoints(task_id, position);

COMMENT ON TABLE scope_exact_endpoints IS
    'per-engagement exact-endpoint rules; empty means the engagement did not opt in';

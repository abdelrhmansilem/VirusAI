-- 024 T051b / FR-011: staged execution for mutating probes.
--
-- An approval stops the run and waits for a person. Staging does the opposite:
-- the run keeps going, and the request it wanted to send waits outside the run
-- for an operator to release or discard. The spec calls it a capability of its
-- own, and it is: the work does not block on a human, and the generated request
-- is a thing that exists afterwards, with a target, a reason and an expiry.
--
-- Nothing here releases automatically. A staged request that nobody releases
-- expires, and its status says expired - not released - because the two mean
-- different things to whoever reads it later.
--
-- request holds the tool call as the model wrote it, so the staged row is the
-- request rather than a summary of it: a summary is not something an operator can
-- hand back to the engine and have executed.

CREATE TABLE IF NOT EXISTS staged_probes (
    id          BIGSERIAL PRIMARY KEY,
    task_id     BIGINT NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
    method      TEXT NOT NULL,
    url         TEXT NOT NULL,
    host        TEXT NOT NULL,
    port        INTEGER NOT NULL DEFAULT 0,
    tool        TEXT NOT NULL DEFAULT '',
    request     JSONB NOT NULL DEFAULT '{}'::jsonb,
    reason      TEXT NOT NULL,
    status      TEXT NOT NULL DEFAULT 'staged'
                CHECK (status IN ('staged','released','used','discarded','expired')),
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at  TIMESTAMPTZ NOT NULL,
    released_at TIMESTAMPTZ,
    released_by TEXT NOT NULL DEFAULT '',
    used_at     TIMESTAMPTZ
);

-- One live staged request per (task, method, url): a run that asks twice for the
-- same probe has one request waiting, not two identical ones.
CREATE UNIQUE INDEX IF NOT EXISTS uq_staged_probes_live
    ON staged_probes(task_id, method, url) WHERE status = 'staged';

CREATE INDEX IF NOT EXISTS idx_staged_probes_task
    ON staged_probes(task_id, status, created_at DESC);

COMMENT ON TABLE staged_probes IS
    'mutating requests recorded instead of sent; released only by an operator, and expired otherwise';

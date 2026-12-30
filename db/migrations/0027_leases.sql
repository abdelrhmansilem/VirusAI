-- 024 T040 / FR-008: the scheduler claims a task before anything launches, and
-- the claim lives in the database rather than in one process's memory.
--
-- A claim held in memory is a claim that dies with the process that made it, and
-- two server instances over the same queue would each launch the same task. The
-- row here is the claim: owner plus expiry, one live row per task.
--
-- fence is the ephemeral token. It goes up on every claim, so a worker that lost
-- its lease (expired, requeued, re-claimed by someone else) holds a fence that is
-- no longer the live one. T041 uses it to refuse evidence from that worker: the
-- point of a fence is that being late is detectable, not that being late is
-- unlikely.
--
-- One row per task, kept forever: an expired or released lease is taken over by
-- the next claim, which clears released_at and bumps the fence. A new row per
-- claim would reset the fence to 1 and make a stale worker's fence indistinguishable
-- from a live one, which is the one thing a fence must never be.

CREATE TABLE IF NOT EXISTS leases (
    id          BIGSERIAL PRIMARY KEY,
    task_id     BIGINT NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
    owner       TEXT NOT NULL,
    fence       BIGINT NOT NULL DEFAULT 1,
    acquired_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at  TIMESTAMPTZ NOT NULL,
    released_at TIMESTAMPTZ,
    released_by TEXT NOT NULL DEFAULT ''
);

-- One lease row per task, ever. Releasing does not remove it; the next claim
-- reuses it, so the fence only ever goes up.
CREATE UNIQUE INDEX IF NOT EXISTS idx_leases_task ON leases(task_id);

CREATE INDEX IF NOT EXISTS idx_leases_expiry
    ON leases(expires_at) WHERE released_at IS NULL;

COMMENT ON TABLE leases IS
    'one lease row per task; fence increments on every claim so a stale worker is detectable';
COMMENT ON COLUMN leases.fence IS
    'ephemeral fence token; the live value is the one on the live lease row';

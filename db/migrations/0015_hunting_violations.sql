-- 019d T012: a refused chain step has no finding to attach an event to.
--
-- The finding_events table records an FR-011 violation against a finding that
-- already exists. When a find-only role calls report_finding, there is no
-- finding yet: the refusal is the whole event. This table is where that goes,
-- one row per refused attempt, so an operator can see who tried what without
-- reading the tool audit log.
--
-- Additive and idempotent like 0012: a fresh database gets the table, an
-- existing one gets it too, and re-running changes nothing.
CREATE TABLE IF NOT EXISTS hunting_violations (
    id          BIGSERIAL PRIMARY KEY,
    task_id     BIGINT NOT NULL,
    agent_id    TEXT NOT NULL DEFAULT '',
    role        TEXT NOT NULL DEFAULT '',
    tool        TEXT NOT NULL,
    stage       TEXT NOT NULL DEFAULT '',
    reason      TEXT NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_hunting_violations_task ON hunting_violations(task_id, created_at DESC);

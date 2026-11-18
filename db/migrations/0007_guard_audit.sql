-- PERF-01: persist the guard's in-memory audit ring to PostgreSQL.
-- The Guard stays DB-agnostic: server/manager.go installs a best-effort sink
-- that writes each record here. task_id is deliberately a plain BIGINT (no FK):
-- audit rows are append-only telemetry and must survive task row churn.
CREATE TABLE IF NOT EXISTS guard_audit (
    id      BIGSERIAL PRIMARY KEY,
    task_id BIGINT NOT NULL,
    ts      BIGINT NOT NULL,
    tool    TEXT NOT NULL,
    action  TEXT NOT NULL,
    reason  TEXT NOT NULL DEFAULT '',
    command TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_guard_audit_task_ts ON guard_audit(task_id, ts);

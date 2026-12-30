-- 019d T014: the key that keeps a deterministic tool finding from being filed twice.
--
-- A scanner re-run, or two scanners reporting the same host, must land on one
-- candidate rather than a new one per ingest. The key is computed in Go
-- (db.ToolFindingKey) so the 021 importer can reuse it instead of inventing a
-- second scheme; this column is where it is enforced.
--
-- Additive and idempotent like 0012. Existing rows keep an empty key, which the
-- partial unique index ignores, so a finding filed before this migration stays
-- exactly as it was and cannot collide with a new one.
ALTER TABLE findings ADD COLUMN IF NOT EXISTS tool_key TEXT NOT NULL DEFAULT '';

CREATE UNIQUE INDEX IF NOT EXISTS idx_findings_tool_key
    ON findings(task_id, tool_key)
    WHERE tool_key <> '';

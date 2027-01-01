-- 021 External Strix Engine, phase 2 (T005): the scans table, the import ledger
-- and the lab allowlist.
--
-- The task line named 0013_external_scans.sql; 0013 is already the threat models
-- from 019, and migrations are numbered by what exists, so this is 0033.
--
-- Three tables, because the phase needs three different guarantees:
--
--   external_scans        one row per scan an operator started, with the policy
--                         it ran under. The policy is stored, not derived: a
--                         scan that ran under lab-only must still read that way
--                         after the setting changes.
--   external_scan_imports one row per finding the importer looked at, imported
--                         or refused. A refusal is recorded because "Strix found
--                         nothing" and "we dropped what it found" are different
--                         answers to the same question.
--   external_scan_allowlist the lab allowlist the lab-only policy reads. Empty
--                         by default: lab-only with nothing on the list refuses
--                         every target, which is the fail-closed direction.
--
-- Everything is additive and idempotent, like the migrations before it.

CREATE TABLE IF NOT EXISTS external_scans (
    id           BIGSERIAL PRIMARY KEY,
    task_id      BIGINT REFERENCES tasks(id) ON DELETE CASCADE,
    engine       TEXT NOT NULL DEFAULT 'strix',
    -- queued -> running -> done | failed | cancelled. A queued row is what the
    -- concurrency rule counts, so it exists before the process does.
    status       TEXT NOT NULL DEFAULT 'queued'
                 CHECK (status IN ('queued','running','done','failed','cancelled')),
    -- The policy in force when the scan was started (lab-only, proxied, blocked).
    policy       TEXT NOT NULL DEFAULT 'lab-only',
    mode         TEXT NOT NULL DEFAULT '',
    targets      JSONB NOT NULL DEFAULT '[]'::jsonb,
    budget       TEXT NOT NULL DEFAULT '',
    timeout_secs INTEGER NOT NULL DEFAULT 0,
    -- The run directory the engine wrote to, and the pid of the process while it
    -- is alive. Both are cleared or kept for the operator, never for the engine.
    run_dir      TEXT NOT NULL DEFAULT '',
    pid          INTEGER NOT NULL DEFAULT 0,
    started_by   TEXT NOT NULL DEFAULT '',
    error        TEXT NOT NULL DEFAULT '',
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    started_at   TIMESTAMPTZ,
    finished_at  TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS idx_external_scans_task ON external_scans(task_id, id DESC);
CREATE INDEX IF NOT EXISTS idx_external_scans_active ON external_scans(status) WHERE status IN ('queued','running');

-- One live scan per task. FR-007 makes the limit configurable, and the bridge
-- enforces it; this index is the version that cannot be bypassed by a second
-- caller or a restarted process.
CREATE UNIQUE INDEX IF NOT EXISTS uniq_external_scans_live_per_task
    ON external_scans(task_id) WHERE status IN ('queued','running') AND task_id IS NOT NULL;

CREATE TABLE IF NOT EXISTS external_scan_imports (
    id           BIGSERIAL PRIMARY KEY,
    scan_id      BIGINT NOT NULL REFERENCES external_scans(id) ON DELETE CASCADE,
    -- Where the record came from: the engine's own JSON, or its SARIF export.
    source       TEXT NOT NULL DEFAULT 'strix-json',
    -- The engine's identifier for the finding, so a second import of the same
    -- run updates one row instead of appending duplicates.
    external_key TEXT NOT NULL,
    finding_id   BIGINT REFERENCES findings(id) ON DELETE SET NULL,
    -- imported | refused. A refused row carries the reason, verbatim.
    status       TEXT NOT NULL DEFAULT 'imported' CHECK (status IN ('imported','refused')),
    reason       TEXT NOT NULL DEFAULT '',
    payload      JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (scan_id, external_key)
);
CREATE INDEX IF NOT EXISTS idx_external_scan_imports_finding ON external_scan_imports(finding_id);

CREATE TABLE IF NOT EXISTS external_scan_allowlist (
    id         BIGSERIAL PRIMARY KEY,
    -- A host or a CIDR, stored lower-case and without a port: the match is on
    -- the target's host, and a port in the list would silently never match.
    entry      TEXT NOT NULL,
    note       TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (entry)
);

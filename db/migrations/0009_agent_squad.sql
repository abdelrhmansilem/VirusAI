-- 016 Agent Squad: role registry, finding lifecycle events/reviews, coverage matrix.
-- Append-only; safe to re-run on a fresh or already-migrated database.

CREATE TABLE IF NOT EXISTS roles (
    name          TEXT PRIMARY KEY,
    prompt_key    TEXT NOT NULL,
    capabilities  TEXT[] NOT NULL,
    tool_families TEXT[] NOT NULL,
    active        BOOLEAN NOT NULL DEFAULT true,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

ALTER TABLE tasks ADD COLUMN IF NOT EXISTS role TEXT REFERENCES roles(name);
ALTER TABLE tasks ADD COLUMN IF NOT EXISTS delegated_by BIGINT REFERENCES tasks(id);

ALTER TABLE findings ADD COLUMN IF NOT EXISTS found_by TEXT;
ALTER TABLE findings ADD COLUMN IF NOT EXISTS validated_by TEXT;
-- Lifecycle state is validated by a server-side whitelist (db/finding_state.go).
-- No CHECK, matching the findings.status convention: published columns cannot
-- gain a CHECK that old databases could not backfill.
ALTER TABLE findings ADD COLUMN IF NOT EXISTS lifecycle_state TEXT NOT NULL DEFAULT 'draft';

CREATE TABLE IF NOT EXISTS finding_events (
    id         BIGSERIAL PRIMARY KEY,
    finding_id BIGINT NOT NULL REFERENCES findings(id) ON DELETE CASCADE,
    from_state TEXT,
    to_state   TEXT NOT NULL,
    actor      TEXT NOT NULL,
    role       TEXT,
    reason     TEXT,
    event_type TEXT NOT NULL DEFAULT 'transition',
    evidence   JSONB NOT NULL DEFAULT '[]'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_finding_events_finding ON finding_events(finding_id, id);

CREATE TABLE IF NOT EXISTS finding_reviews (
    id              BIGSERIAL PRIMARY KEY,
    finding_id      BIGINT NOT NULL REFERENCES findings(id) ON DELETE CASCADE,
    stage           TEXT NOT NULL CHECK (stage IN ('critique','validation')),
    verdict         TEXT NOT NULL,
    reviewer        TEXT NOT NULL,
    role            TEXT NOT NULL,
    gates           JSONB NOT NULL DEFAULT '[]'::jsonb,
    kill_conditions JSONB NOT NULL DEFAULT '[]'::jsonb,
    evidence        JSONB NOT NULL DEFAULT '[]'::jsonb,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_finding_reviews_finding ON finding_reviews(finding_id, id);

CREATE TABLE IF NOT EXISTS coverage (
    task_id    BIGINT NOT NULL,
    asset      TEXT NOT NULL,
    class      TEXT NOT NULL,
    state      TEXT NOT NULL,
    reason     TEXT,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (task_id, asset, class)
);
CREATE INDEX IF NOT EXISTS idx_coverage_task ON coverage(task_id);
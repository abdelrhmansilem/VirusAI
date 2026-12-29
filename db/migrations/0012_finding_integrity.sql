-- 020 Finding Integrity, phase 1: the columns and append-only history a report
-- needs before anything can be validated against them (spec T001).
--
-- Everything here is additive and idempotent: a fresh database runs schema.sql
-- first and then this file, and an existing database gets the same shape
-- without touching a row. No column is backfilled, because a finding that was
-- filed before scoring existed must stay visibly unscored rather than inherit a
-- score nobody computed.

-- CVSS 3.1: the vector is the authoritative value (it carries every metric), the
-- score is the number reports state. Both are written by the engine from the
-- vector, never supplied by the model. Empty vector + NULL score = not scored.
ALTER TABLE findings ADD COLUMN IF NOT EXISTS cvss_vector TEXT NOT NULL DEFAULT '';
ALTER TABLE findings ADD COLUMN IF NOT EXISTS cvss_score NUMERIC(3,1)
    CHECK (cvss_score IS NULL OR (cvss_score >= 0 AND cvss_score <= 10));
-- Weakness classification (CWE-79, CWE-89, ...) and how strong the conclusion is.
ALTER TABLE findings ADD COLUMN IF NOT EXISTS cwe_id TEXT NOT NULL DEFAULT '';
-- confidence: observed / inferred. proof_basis: executed-live / executed-lab /
-- static-analysis-unexecuted. Both are free text validated by a server-side
-- whitelist, the same convention as findings.status.
ALTER TABLE findings ADD COLUMN IF NOT EXISTS confidence TEXT NOT NULL DEFAULT '';
ALTER TABLE findings ADD COLUMN IF NOT EXISTS proof_basis TEXT NOT NULL DEFAULT '';
-- Frozen copy of the finding's inputs at filing time, so a later edit to the
-- report cannot retroactively change what the evidence was judged against.
ALTER TABLE findings ADD COLUMN IF NOT EXISTS feature_snapshot JSONB NOT NULL DEFAULT '{}'::jsonb;
ALTER TABLE findings ADD COLUMN IF NOT EXISTS updated_at TIMESTAMPTZ NOT NULL DEFAULT now();

CREATE INDEX IF NOT EXISTS idx_findings_cvss ON findings(cvss_score DESC) WHERE cvss_score IS NOT NULL;

-- Append-only triage trail: every status change keeps who moved it, from where,
-- to where and why. findings.status stays the current value; this is the history
-- that makes "why was this closed as informative" answerable after the fact.
CREATE TABLE IF NOT EXISTS finding_triage_events (
    id          BIGSERIAL PRIMARY KEY,
    finding_id  BIGINT NOT NULL REFERENCES findings(id) ON DELETE CASCADE,
    from_status TEXT NOT NULL DEFAULT '',
    to_status   TEXT NOT NULL,
    actor       TEXT NOT NULL DEFAULT '',
    reason      TEXT NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_finding_triage_events_finding ON finding_triage_events(finding_id, id DESC);

-- Append-only revision trail for everything that is not a status change: the
-- changed fields, the new values and who changed them. changes holds only the
-- fields that actually moved, so a revision is readable without diffing rows.
CREATE TABLE IF NOT EXISTS finding_update_history (
    id         BIGSERIAL PRIMARY KEY,
    finding_id BIGINT NOT NULL REFERENCES findings(id) ON DELETE CASCADE,
    changes    JSONB NOT NULL DEFAULT '{}'::jsonb,
    actor      TEXT NOT NULL DEFAULT '',
    reason     TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_finding_update_history_finding ON finding_update_history(finding_id, id DESC);

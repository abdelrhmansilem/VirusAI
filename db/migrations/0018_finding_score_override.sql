-- 020b T004: keep the score the model tried to send.
--
-- FR-007 says the engine computes vector, score and severity from the eight
-- metrics and that a model-supplied score is ignored and logged. 0012 said the
-- same thing about the columns; this is where "logged" gets a home.
--
-- The row is an audit record of an attempt, not a value: nothing reads it back
-- into a finding. It is append-only for the same reason the triage trail is -
-- the fact that a caller tried to set its own severity does not stop being true.
CREATE TABLE IF NOT EXISTS finding_score_overrides (
    id          BIGSERIAL PRIMARY KEY,
    finding_id  BIGINT NOT NULL REFERENCES findings(id) ON DELETE CASCADE,
    field       TEXT NOT NULL,
    value       TEXT NOT NULL,
    actor       TEXT NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_finding_score_overrides_finding
    ON finding_score_overrides(finding_id, id);

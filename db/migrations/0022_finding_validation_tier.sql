-- 024 T030: the validation ladder.
--
-- The lifecycle column says where a finding is in the process; this column says
-- how strong its proof is. They are different questions, and folding the ladder
-- into lifecycle_state would make the report gate (reported requires validated)
-- mean two things at once.
--
--   ''                     no tier yet
--   specialist_validated   a family specialist asserted it for a class it owns
--   poc_verified           an owner-enrolled canary was reached independently
--   replay_stable          the same HTTP signature reproduced (weaker than a canary)
--   not_reproduced         a retest did not reproduce it
--   unsupported            no check applies
--   inconclusive           no objective result was possible
--   blocked                the target refused or the run stopped
--   error                  the check itself failed
--   manual_review          waiting for a human decision
--   approved / rejected    a human decided, and nothing moves it again
--
-- finding_tier_events is append-only, like finding_events: one row per change
-- and per refused attempt, with the actor, the role, and for a human decision the
-- authenticated principal that actually made it. A tier a month from now is only
-- defensible if the record says who set it and what they were allowed to do.
--
-- Additive and idempotent like 0012 and 0019.
ALTER TABLE findings ADD COLUMN IF NOT EXISTS validation_tier TEXT NOT NULL DEFAULT '';

CREATE TABLE IF NOT EXISTS finding_tier_events (
    id          BIGSERIAL PRIMARY KEY,
    finding_id  BIGINT NOT NULL REFERENCES findings(id) ON DELETE CASCADE,
    from_tier   TEXT NOT NULL DEFAULT '',
    to_tier     TEXT NOT NULL,
    actor       TEXT NOT NULL,
    role        TEXT NOT NULL DEFAULT '',
    -- The authenticated principal for a human decision: the login session that
    -- pressed, not the actor string the caller claimed.
    principal   TEXT NOT NULL DEFAULT '',
    reason      TEXT NOT NULL DEFAULT '',
    evidence    JSONB NOT NULL DEFAULT '[]'::jsonb,
    -- tier: an allowed change. violation: a refused attempt, recorded so a
    -- finder reaching for a tier it may not assert stays visible.
    event_type  TEXT NOT NULL DEFAULT 'tier',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_finding_tier_events_finding ON finding_tier_events(finding_id, id);
CREATE INDEX IF NOT EXISTS idx_findings_validation_tier ON findings(validation_tier);

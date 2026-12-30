-- 024 T032: why a finding could not reach poc_verified.
--
-- With no owner-enrolled canary there is no poc_verified, and the decision
-- (spec.md 5.2) is explicit that the finding records that in its own field
-- instead of being silently capped at a lower tier. Silently capping would make
-- a finding look weaker than the evidence it actually had, and the operator
-- would have no way to see that the only thing missing was an enrolment.
--
-- The field is cleared when a poc_verified claim later succeeds, so it always
-- reads as the current reason rather than a history. The history lives in
-- finding_tier_events and the review rows.

ALTER TABLE findings ADD COLUMN IF NOT EXISTS poc_blocked_reason TEXT NOT NULL DEFAULT '';

COMMENT ON COLUMN findings.poc_blocked_reason IS
    'why the last attempt at poc_verified could not stand: no enrolled canary, a revoked one, or one scoped to another engagement';

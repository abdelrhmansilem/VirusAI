-- 024 T031: the review row carries the tier it was deciding on.
--
-- finding_reviews already records a verdict, the evidence paths and the kill
-- conditions a reviewer stated. What the validation ladder adds is the tier: a
-- review is the place a validator claims poc_verified or replay_stable, and a
-- row that does not name the tier it was about cannot be read a month later.
--
-- '' means the review made no tier claim: a critique, or a validation that only
-- moves the lifecycle. When the row does name a tier, the tier event and the
-- row are written in one transaction, so the two can never disagree.
--
-- Additive and defaulted, so an existing row from before the ladder keeps
-- reading as "no tier claim" rather than needing a backfill.

ALTER TABLE finding_reviews ADD COLUMN IF NOT EXISTS tier TEXT NOT NULL DEFAULT '';

COMMENT ON COLUMN finding_reviews.tier IS
    'the validation tier this review asserted, or empty when it made no tier claim';

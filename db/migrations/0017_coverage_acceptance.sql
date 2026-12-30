-- 019e T017: an accepted follow-up is a recorded decision, not a missing row.
--
-- A needs_follow_up cell blocks a finish until someone with authority accepts it.
-- The acceptance lives on the cell - the place a reviewer already looks - rather
-- than in a second table, which would split the truth for no gain. It mirrors how
-- a threat-model amendment records its acceptance (accepted_at + accepted_reason).
--
-- Additive and idempotent like 0012. Existing cells keep NULL/'' , which reads as
-- "not accepted", exactly the right default for a cell that was never reviewed.
ALTER TABLE coverage_ledger ADD COLUMN IF NOT EXISTS accepted_at TIMESTAMPTZ;
ALTER TABLE coverage_ledger ADD COLUMN IF NOT EXISTS accepted_reason TEXT NOT NULL DEFAULT '';

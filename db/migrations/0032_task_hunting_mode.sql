-- 024 T052 / FR-012: the misconfiguration hunter works from cached evidence only.
--
-- The mode is a flag on the engagement, not a new agent: the same hunter runs, and
-- in this mode it makes no outbound request at all. A misconfiguration review is a
-- reading of what the engagement already captured, so a run that has nothing
-- captured has nothing to say - and saying "no cached evidence" is the honest
-- result, not an empty clean bill.
--
-- Default 'live': nothing changes for an engagement that did not ask for this.

ALTER TABLE tasks ADD COLUMN IF NOT EXISTS hunting_mode TEXT NOT NULL DEFAULT 'live'
    CHECK (hunting_mode IN ('live', 'misconfig_cached'));

COMMENT ON COLUMN tasks.hunting_mode IS
    'live (default) or misconfig_cached: the latter makes zero outbound requests and reports cached evidence only';

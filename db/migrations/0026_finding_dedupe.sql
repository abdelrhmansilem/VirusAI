-- 020b T018 / FR-014: duplicate findings, judged on root cause.
--
-- Two reports of the same defect are worse than one: they split the evidence,
-- double the reader's work and make a report look padded. The deterministic key
-- is target plus a root-cause signature - cheap, explainable, and enough to find
-- the candidates. A configured model judges the harder question (is this the same
-- root cause?) and its answer is recorded with its name and its reason, so a
-- reader can see why two findings were collapsed.
--
-- canonical_finding_id points at the finding this one duplicates. It is nullable
-- and self-referencing: a finding that is nobody's duplicate has none, and a
-- deleted canonical finding leaves its duplicates in place rather than cascading
-- the delete.
ALTER TABLE findings ADD COLUMN IF NOT EXISTS root_cause_key TEXT NOT NULL DEFAULT '';
ALTER TABLE findings ADD COLUMN IF NOT EXISTS canonical_finding_id BIGINT REFERENCES findings(id) ON DELETE SET NULL;
ALTER TABLE findings ADD COLUMN IF NOT EXISTS dedupe_model TEXT NOT NULL DEFAULT '';
ALTER TABLE findings ADD COLUMN IF NOT EXISTS dedupe_reason TEXT NOT NULL DEFAULT '';

CREATE INDEX IF NOT EXISTS idx_findings_root_cause_key
    ON findings(root_cause_key) WHERE root_cause_key <> '';

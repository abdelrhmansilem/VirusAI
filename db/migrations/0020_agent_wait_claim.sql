-- 018 FR-008: a node blocks at most once per turn. The claim has to live on the
-- node row, not in one process's memory, or two processes over the same node
-- (two server instances, or a coordinator rebuilt after a restart) each let a
-- caller block. Released at the turn boundary; a claim older than the wait
-- ceiling is treated as abandoned by a crashed process.
ALTER TABLE agent_nodes ADD COLUMN IF NOT EXISTS wait_claimed_at TIMESTAMPTZ;

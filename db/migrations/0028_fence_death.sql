-- 024 T041 / FR-008: what happened when a fence died.
--
-- A requeue is a visible thing to an operator: a task that was running comes
-- back to the queue, and the run that was working on it is gone. Without a
-- reason, the next person to look at the task cannot tell a crash from a
-- deliberate requeue, and the lease row is the only place the story lives.
--
-- requeued_at is stamped once, on the lease that died. A task can be requeued
-- more than once over its life, and each time the lease it died under records
-- its own reason.

ALTER TABLE leases ADD COLUMN IF NOT EXISTS requeued_at TIMESTAMPTZ;
ALTER TABLE leases ADD COLUMN IF NOT EXISTS requeue_reason TEXT NOT NULL DEFAULT '';

COMMENT ON COLUMN leases.requeue_reason IS
    'why the task was put back in the queue when this lease died; empty when it never did';

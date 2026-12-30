-- 018 T-031: a parent relays scope to its child inside its own ceiling. Those
-- rows are operator-derived, so they may grant - but they are not the operator's
-- own declaration and not a tool's observation, so they get their own source and
-- stay distinguishable in the audit.
ALTER TABLE task_scope DROP CONSTRAINT IF EXISTS task_scope_source_check;
ALTER TABLE task_scope ADD CONSTRAINT task_scope_source_check
    CHECK (source IN ('auto', 'agent', 'manual', 'delegated'));

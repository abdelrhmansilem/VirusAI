-- 015: link tasks to projects so the project is the single context. Every row
-- that belongs to an engagement gains project_id, the data link phase 014 (the
-- platform control plane) consumes to scope agent file tools and phase 016 uses
-- for per-project findings and reviews.
--
-- The column is nullable on purpose: legacy tasks created before this migration
-- keep NULL until the deterministic Go backfill (db/projects_backfill.go, called
-- from db.Open after migrations) adopts them into the active project. "All
-- projects" is the honest home for any row that is still NULL afterwards.
--
-- ON DELETE SET NULL mirrors the other task foreign keys that must survive
-- project churn (company_id, category_id, llm_profile_id): a task row is
-- evidence and must not vanish when a project is deleted. The delete guard in
-- phase 015 (confirm_tasks) makes the set-null path a deliberate operator act,
-- not an accident.
ALTER TABLE tasks ADD COLUMN IF NOT EXISTS project_id BIGINT REFERENCES projects(id) ON DELETE SET NULL;

-- Drive the per-project task list and the dashboard counts from an index, not a
-- scan. created_at DESC matches ListTasks ordering and the project overview.
CREATE INDEX IF NOT EXISTS idx_tasks_project ON tasks(project_id, created_at DESC);

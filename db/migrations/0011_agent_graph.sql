-- 018 Agent Squad Runtime: the persisted agent graph per task — nodes
-- (lifecycle), messages (mailboxes) and the crash-safety snapshot.
-- Append-only; safe to re-run on a fresh or already-migrated database.
--
-- Node ids are the 8-character strings create_agent returns; they are the
-- tool-facing identity across the graph, mailboxes and the HTTP view. Internal
-- BIGSERIALs are deliberately not exposed.
--
-- child_task_id links a spawned agent to the VirusAI subtask that actually
-- runs its loop (phase 018 T-021): the graph observability stays native while
-- execution reuses the existing worker/stack machinery.

CREATE TABLE IF NOT EXISTS agent_nodes (
    id            TEXT PRIMARY KEY,
    task_id       BIGINT NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
    parent_id     TEXT REFERENCES agent_nodes(id) ON DELETE SET NULL,
    name          TEXT NOT NULL,
    role_key      TEXT NOT NULL REFERENCES roles(name),
    role_snapshot JSONB NOT NULL DEFAULT '{}'::jsonb,
    status        TEXT NOT NULL DEFAULT 'running',
    task          TEXT NOT NULL DEFAULT '',
    skills        JSONB NOT NULL DEFAULT '[]'::jsonb,
    scope         JSONB NOT NULL DEFAULT '{}'::jsonb,
    turn_count    INTEGER NOT NULL DEFAULT 0,
    cost_cents    BIGINT NOT NULL DEFAULT 0,
    wait_kind     TEXT NOT NULL DEFAULT '',
    child_task_id BIGINT REFERENCES tasks(id) ON DELETE SET NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    finished_at   TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS idx_agent_nodes_task ON agent_nodes(task_id, created_at);
CREATE INDEX IF NOT EXISTS idx_agent_nodes_parent ON agent_nodes(parent_id) WHERE parent_id IS NOT NULL;

CREATE TABLE IF NOT EXISTS agent_messages (
    id         BIGSERIAL PRIMARY KEY,
    task_id    BIGINT NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
    sender     TEXT NOT NULL DEFAULT '',
    recipient  TEXT NOT NULL,
    type       TEXT NOT NULL DEFAULT 'information',
    priority   TEXT NOT NULL DEFAULT 'normal',
    body       TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    read_at    TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS idx_agent_messages_pending ON agent_messages(recipient, read_at, id);

CREATE TABLE IF NOT EXISTS agent_graph_snapshots (
    task_id    BIGINT PRIMARY KEY REFERENCES tasks(id) ON DELETE CASCADE,
    snapshot   JSONB NOT NULL DEFAULT '{}'::jsonb,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

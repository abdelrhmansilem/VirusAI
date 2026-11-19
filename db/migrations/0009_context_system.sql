-- Migration 0009: Project Context System
-- Feature: Project Context (015)
-- Purpose: Session tracking, query logging, change events, and snapshot storage
-- for the multi-agent context system

-- Table: context_agent_sessions
-- Tracks active and historical AI agent sessions for monitoring and debugging
CREATE TABLE IF NOT EXISTS context_agent_sessions (
    agent_id         TEXT PRIMARY KEY,           -- UUID v4 agent identifier
    init_time        TIMESTAMPTZ NOT NULL,       -- Session initialization time
    last_activity    TIMESTAMPTZ NOT NULL,       -- Most recent query timestamp
    query_count      BIGINT DEFAULT 0,           -- Total queries executed
    cache_hits       BIGINT DEFAULT 0,           -- Queries served from cache
    cache_misses     BIGINT DEFAULT 0,           -- Queries requiring computation
    user_agent       TEXT,                       -- Agent identifier string
    initial_index    TEXT NOT NULL,              -- Context index version at start
    terminated_at    TIMESTAMPTZ,                -- Session end time (NULL if active)
    termination_reason TEXT,                     -- "normal", "timeout", "crash"
    
    -- Constraint: Validate UUID v4 format
    CONSTRAINT agent_id_format CHECK (agent_id ~ '^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$')
);

-- Indexes for monitoring queries
CREATE INDEX IF NOT EXISTS idx_sessions_active ON context_agent_sessions(terminated_at) WHERE terminated_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_sessions_init_time ON context_agent_sessions(init_time DESC);
CREATE INDEX IF NOT EXISTS idx_sessions_last_activity ON context_agent_sessions(last_activity DESC);


-- Table: context_query_log
-- Detailed query performance tracking for optimization
CREATE TABLE IF NOT EXISTS context_query_log (
    id               BIGSERIAL PRIMARY KEY,
    agent_id         TEXT NOT NULL,              -- References context_agent_sessions(agent_id)
    query_time       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    operation        TEXT NOT NULL,              -- "getComponent", "search", "glossary"
    params           JSONB,                      -- Query parameters
    latency_ms       INTEGER NOT NULL,           -- Query execution time
    cache_hit        BOOLEAN NOT NULL,           -- Whether cache was used
    result_count     INTEGER,                    -- Number of results returned
    error            TEXT                        -- Error message if query failed
);

-- Performance analysis indexes
CREATE INDEX IF NOT EXISTS idx_query_agent_time ON context_query_log(agent_id, query_time DESC);
CREATE INDEX IF NOT EXISTS idx_query_operation_latency ON context_query_log(operation, latency_ms);
CREATE INDEX IF NOT EXISTS idx_query_slow ON context_query_log(latency_ms DESC) WHERE latency_ms > 100;


-- Table: context_change_events
-- Audit log of all context modifications and reloads
CREATE TABLE IF NOT EXISTS context_change_events (
    id               BIGSERIAL PRIMARY KEY,
    event_time       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    event_type       TEXT NOT NULL,              -- "file_modified", "index_reloaded"
    agent_id         TEXT,                       -- Agent that triggered (or NULL for fs events)
    file_path        TEXT,                       -- Affected file
    old_version      TEXT,                       -- Previous index version
    new_version      TEXT,                       -- New index version
    change_summary   JSONB                       -- Structured diff
);

-- Audit log indexes
CREATE INDEX IF NOT EXISTS idx_change_time ON context_change_events(event_time DESC);
CREATE INDEX IF NOT EXISTS idx_change_file ON context_change_events(file_path);
CREATE INDEX IF NOT EXISTS idx_change_agent ON context_change_events(agent_id) WHERE agent_id IS NOT NULL;


-- Table: context_snapshots
-- Persistent storage for agent context snapshots
CREATE TABLE IF NOT EXISTS context_snapshots (
    snapshot_id      TEXT PRIMARY KEY,           -- UUID v4 snapshot identifier
    agent_id         TEXT NOT NULL,              -- References context_agent_sessions(agent_id)
    snapshot_name    TEXT NOT NULL,              -- Human-readable name
    created_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    index_version    TEXT NOT NULL,              -- Context index version captured
    metadata         JSONB,                      -- Additional snapshot metadata
    
    -- Constraint: Validate snapshot_id UUID v4 format
    CONSTRAINT snapshot_id_format CHECK (snapshot_id ~ '^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$')
);

-- Cleanup indexes
CREATE INDEX IF NOT EXISTS idx_snapshot_agent ON context_snapshots(agent_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_snapshot_created ON context_snapshots(created_at);

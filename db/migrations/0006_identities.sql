-- Phase 007: disposable identities owned by a task.
-- No reference to projects (004B): an identity belongs to a task.
CREATE TABLE IF NOT EXISTS identities (
    id            BIGSERIAL PRIMARY KEY,
    task_id       BIGINT NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
    provider      TEXT NOT NULL,
    address       TEXT NOT NULL,
    label         TEXT NOT NULL DEFAULT '',
    purpose       TEXT NOT NULL DEFAULT '',
    -- Provider-side session material (Guerrilla sid_token). Sealed at rest by
    -- db/secrets.go; never returned by an API or a tool.
    session_ref   TEXT NOT NULL DEFAULT '',
    state         TEXT NOT NULL DEFAULT 'active'
                  CHECK (state IN ('active','expired','released')),
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at    TIMESTAMPTZ,
    UNIQUE (task_id, address)
);
CREATE INDEX IF NOT EXISTS idx_identities_task ON identities(task_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_identities_sweep ON identities(state, expires_at)
    WHERE state = 'active';

CREATE TABLE IF NOT EXISTS identity_messages (
    id               BIGSERIAL PRIMARY KEY,
    identity_id      BIGINT NOT NULL REFERENCES identities(id) ON DELETE CASCADE,
    provider_msg_id  TEXT NOT NULL,
    received_at      TIMESTAMPTZ NOT NULL,
    fetched_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    from_addr        TEXT NOT NULL DEFAULT '',
    subject          TEXT NOT NULL DEFAULT '',
    -- Sealed: bodies carry reset links and codes. provider_msg_id and
    -- body_sha256 stay clear so dedupe and ordering remain SQL-visible.
    body_text        TEXT NOT NULL DEFAULT '',
    body_html        TEXT NOT NULL DEFAULT '',
    otp              TEXT NOT NULL DEFAULT '',
    link             TEXT NOT NULL DEFAULT '',
    otp_confidence   TEXT NOT NULL DEFAULT 'none'
                     CHECK (otp_confidence IN ('none','low','medium','high')),
    score_json       JSONB NOT NULL DEFAULT '{}'::jsonb,
    body_sha256      TEXT NOT NULL DEFAULT '',
    body_bytes       BIGINT NOT NULL DEFAULT 0,
    raw_head         TEXT NOT NULL DEFAULT '',
    -- The delivered cursor: NULL means no wait has consumed this yet.
    delivered_at     TIMESTAMPTZ,
    delivered_to     TEXT NOT NULL DEFAULT '',
    UNIQUE (identity_id, provider_msg_id)
);
CREATE INDEX IF NOT EXISTS idx_identity_messages_pending
    ON identity_messages(identity_id, received_at, id) WHERE delivered_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_identity_messages_sha ON identity_messages(identity_id, body_sha256);

CREATE TABLE IF NOT EXISTS identity_providers (
    name       TEXT PRIMARY KEY,
    enabled    BOOLEAN NOT NULL DEFAULT true,
    -- Sealed. Write-only through the API; the row reads back as key_set only.
    api_key    TEXT NOT NULL DEFAULT '',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS identity_evidence_bindings (
    id         BIGSERIAL PRIMARY KEY,
    finding_id BIGINT NOT NULL REFERENCES findings(id) ON DELETE CASCADE,
    message_id BIGINT NOT NULL REFERENCES identity_messages(id) ON DELETE CASCADE,
    role       TEXT NOT NULL DEFAULT 'supporting'
               CHECK (role IN ('registration','code','reset_link','supporting')),
    note       TEXT NOT NULL DEFAULT '',
    position   INTEGER NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (finding_id, message_id)
);
CREATE INDEX IF NOT EXISTS idx_identity_bindings_order
    ON identity_evidence_bindings(finding_id, position, id);

DROP TRIGGER IF EXISTS trg_identity_providers_upd ON identity_providers;
CREATE TRIGGER trg_identity_providers_upd BEFORE UPDATE ON identity_providers
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
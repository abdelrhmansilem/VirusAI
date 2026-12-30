-- 024 T032: the canaries an owner enrolls in their own application.
--
-- The decision (O-02, spec.md section 5.2) is that VirusAI never generates a
-- canary and plants it in a system we do not own. Writing an artifact into
-- someone else's application is a write outside our authority, and it is the
-- move that turns a scanner into an intruder. So the only canary that can back
-- poc_verified is one the owner enrolled here, with a host and a token they
-- control, and no enrolled canary means no poc_verified at all.
--
-- task_id NULL means the canary is enrolled for the whole engine; a value scopes
-- it to one engagement, so a canary enrolled for one project cannot verify a
-- finding in another.
--
-- Revoking is a timestamp, not a delete: a canary that verified a finding last
-- month has to stay readable after the owner takes it down.

CREATE TABLE IF NOT EXISTS canaries (
    id          BIGSERIAL PRIMARY KEY,
    task_id     BIGINT REFERENCES tasks(id) ON DELETE CASCADE,
    host        TEXT NOT NULL,
    path        TEXT NOT NULL DEFAULT '/',
    token       TEXT NOT NULL,
    note        TEXT NOT NULL DEFAULT '',
    enrolled_by TEXT NOT NULL,
    enrolled_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    revoked_at  TIMESTAMPTZ,
    revoked_by  TEXT NOT NULL DEFAULT ''
);

-- One live canary per host+path+token. A revoked one does not block re-enrolling
-- the same canary later.
CREATE UNIQUE INDEX IF NOT EXISTS idx_canaries_live
    ON canaries(host, path, token) WHERE revoked_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_canaries_task
    ON canaries(task_id) WHERE revoked_at IS NULL;

COMMENT ON TABLE canaries IS
    'owner-enrolled canaries only; poc_verified requires one of these, never a VirusAI-generated artifact';

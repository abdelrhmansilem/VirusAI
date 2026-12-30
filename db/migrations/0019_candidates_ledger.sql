-- 024 T020: the candidate ledger.
--
-- Recon, a family specialist and the code auditor can all surface the same root
-- cause. Without one shared record the squad double-counts it and the report
-- inflates, so a candidate is a row here and every actor who submits it adds a
-- submission row pointing at that one row rather than creating a second.
--
-- dedup_key is the stable identity: the same root cause on the same target in
-- the same class produces the same key, and the UNIQUE constraint is what makes
-- "one candidate, three submissions" true in the database rather than in the
-- handler's memory.
--
-- Additive and idempotent like 0012 and 0015: a fresh database gets the tables,
-- an existing one gets them too, and re-running changes nothing.

CREATE TABLE IF NOT EXISTS candidates (
    id          BIGSERIAL PRIMARY KEY,
    -- The stable dedup key. Computed by the caller from class + target + root
    -- cause; this table only enforces that it is unique and present.
    dedup_key   TEXT NOT NULL UNIQUE,
    class       TEXT NOT NULL DEFAULT '',
    target      TEXT NOT NULL DEFAULT '',
    -- The root cause in the finder's words, kept so a reviewer can tell a true
    -- duplicate from two symptoms of different causes.
    root_cause  TEXT NOT NULL DEFAULT '',
    -- The family role that owns the class, empty when no family owns it (FR-003).
    owner_role  TEXT NOT NULL DEFAULT '',
    -- The validation ladder state. The ladder itself is phase 024 S3; this
    -- column starts at candidate and is advanced only through the audited path.
    state       TEXT NOT NULL DEFAULT 'candidate',
    -- Evidence paths the finder attached, as a JSON array of strings.
    evidence    JSONB NOT NULL DEFAULT '[]'::jsonb,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_candidates_class ON candidates(class);
CREATE INDEX IF NOT EXISTS idx_candidates_owner ON candidates(owner_role);
CREATE INDEX IF NOT EXISTS idx_candidates_state ON candidates(state, created_at DESC);

CREATE TABLE IF NOT EXISTS ledger_submissions (
    id            BIGSERIAL PRIMARY KEY,
    candidate_id  BIGINT NOT NULL REFERENCES candidates(id) ON DELETE CASCADE,
    actor         TEXT NOT NULL,
    role          TEXT NOT NULL DEFAULT '',
    -- new: this submission created the candidate.
    -- duplicate: the candidate already existed and this actor submitted the same key.
    dedup_outcome TEXT NOT NULL DEFAULT 'new',
    note          TEXT NOT NULL DEFAULT '',
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_ledger_submissions_candidate ON ledger_submissions(candidate_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_ledger_submissions_actor ON ledger_submissions(actor, created_at DESC);

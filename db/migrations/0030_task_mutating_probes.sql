-- 024 T051 / FR-011: mutating probes are opt-in per engagement.
--
-- A scanner that can POST is a scanner that can change the thing it was asked to
-- look at. The owner says so explicitly, per engagement, and says which methods:
-- an engagement that allowed POST did not thereby allow DELETE.
--
-- Default false, and an empty method list means nothing is allowed even when the
-- flag is on: both have to be set, so a half-configured engagement probes nothing
-- rather than everything.

ALTER TABLE tasks ADD COLUMN IF NOT EXISTS allow_mutating_probes BOOLEAN NOT NULL DEFAULT false;
ALTER TABLE tasks ADD COLUMN IF NOT EXISTS mutating_probe_methods JSONB NOT NULL DEFAULT '[]'::jsonb;

COMMENT ON COLUMN tasks.allow_mutating_probes IS
    'opt-in: a mutating request (POST/PUT/PATCH/DELETE) is refused before DNS/TLS unless this is true';
COMMENT ON COLUMN tasks.mutating_probe_methods IS
    'the methods the opt-in covers; empty means none, so the flag alone allows nothing';

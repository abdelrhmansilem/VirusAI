---
owner: 022 implementation
created: 2026-12-30
status: green
---

# G-run

Gate question (plan §Gates): does the CLI run against a clean data directory, with
nothing but its own configuration?

## What "clean" meant here

A database created empty (`CREATE DATABASE virusai_scan`), a data directory that
did not exist (`/tmp/scandata`), and one `llm_profiles` row inserted by hand
pointing at `http://127.0.0.1:9/v1` - a port nothing listens on.

## Observed

```
[pg] database config source: DATABASE_URL environment
[db] project task-link backfill: adopted 0 orphan task(s)
[secrets] new secret key written to /home/sandbox/.config/virusai/keys/secret.key
[engine] LLM configured from DB: openai / stub-model
[task-llm] task 1 pre-commit stream failure, retrying on the same provider after 500ms (1/2): Post "http://127.0.0.1:9/v1/chat/completions": dial tcp 127.0.0.1:9: connect: connection refused
[goals] task 1: LLM goal decomposition produced nothing, falling back to the raw goal as a single goal
```

The engine migrated the empty database, wrote its own secret key, resolved the
profile, created the task and ran. Exit code and artifacts are in G-evidence.

## What this gate does not show

A successful hunt. This sandbox has no provider that answers, so exit 0 (clean)
and exit 2 (findings) are unexercised end to end. They are covered by unit tests
over the mapping and by the artifact tests, not by a real run, and this note says
so rather than implying otherwise.

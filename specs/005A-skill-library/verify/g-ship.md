# Verify — G-ship (005A skill library)

**Date**: 2026-11-28 · **Branch**: `release/0.2.0-beta`

Plan §8: *packaged build lists the library with sources.*

**OPEN — not yet evidenced.**

What exists already:

- The library ships in the repository: 50 skill directories + `skills/library.json` + `skills/manifest.schema.json` (all committed on this branch), so any packaged build carries them.
- The provenance data the packaged build must list is verified by `--verify` (50 ok) and by `TestShippedSkillLibraryManifestMatchesDisk`.

What remains for the ship gate:

1. The runtime slice wires `server/skill_library.go` into assembly so the running server filters degraded skills and enforces the cap (T-03 residual, recorded in tasks.md).
2. The UI slice builds the Skills page per `UI-HANDOFF.md` (source, trust, roles, requirement status, modification state, remove + re-sync) — `web/**` was deliberately untouched by the 005A builder.
3. A packaged build (`build.sh`) started on this branch showing the library with sources in the Skills page — the screenshot/output closes this note.

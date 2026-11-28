# UI Handoff — Skills page: library provenance (phase 005A, T-04)

**From**: builder (005A) · **To**: UI owner · **Date**: 2026-11-28 · **OOB kept**: no file under `web/**` was touched.

The Skills page already lists directories under `skills/` (GET `/api/skills`). 005A adds a manifest — `skills/library.json`, validated by `skills/manifest.schema.json` — with provenance, trust, roles and requirement status per skill. This handoff specifies what the page must show and which flows it offers. All data already exists on disk; the only server change needed is decorating the existing response with manifest fields (see §4).

## 1. Data source

- Manifest: `skills/library.json` → `{ version, generated_at, skills: LibraryEntry[] }`.
- One entry per skill. 50 entries ship with 005A (10 `first-party` bundled + 40 `reviewed` imports; 1 of them, `cloud-iam-deep`, is `degraded` on the machine that imported it).
- Loader-side helpers already implemented in `server/skill_library.go` (pure, tested in `server/skill_manifest_test.go`):
  - `LoadSkillLibrary(path)` → `*LibraryManifest` (nil, nil when the file is absent).
  - `SkillEntryModified(e, skillsDir)` → bool — recompute the canonical sha256 of `skills/<name>/SKILL.md` and compare to `e.SHA256` (FR-010 modification state).
  - `SkillUnavailableReason(e, mcps, binaries)` → `"" | "unmet: mcp foo; binary jadx"` (FR-005 "show why").
  - `FilterSkillsForRun` / `CapSkills` — runtime filtering, not UI, but reuse the same types.
- `LibraryEntry` fields (JSON names): `name`, `dir`, `source`, `source_ref`, `imported_at`, `sha256`, `trust` (`first-party|reviewed|unreviewed`), `tags[]`, `roles[]`, `requires { mcps[], binaries[] }`, `license`, `notes`, `status` (`ok|degraded`), `unmet[]` (present only when degraded).

## 2. Widgets

1. **Skills table** (extend the existing list) — one row per skill, columns:
   - Name (`name`) + description (`GET /api/skills` already returns it).
   - **Source** (`source`, truncated with the full value in a tooltip) + **ref badge** (`source_ref`: `git:7c368cb7` / `local-snapshot:2026-10-21` / `git:<hash>` for bundled) + **imported date** (`imported_at`, date-only display). FR-003 user story: every row shows repo name + commit; nothing may render "unknown" (SC-004 — the manifest guarantees it).
   - **Trust badge** (`trust`): `first-party` (neutral), `reviewed` (green), `unreviewed` (amber). Tooltip: reviewed = passed the five SELECTION rules.
   - **Roles chips** (`roles`, the SELECTION vocabulary: recon, web, api, cloud, infra, plat, idn, ai, mobile, critic, validator, rep).
   - **Requirement status** (`status`): `ok` silently; `degraded` amber chip with the reason from `unmet[]` rendered as `unmet: mcp X` / `unmet: binary Y` (use `SkillUnavailableReason` server-side when runtime-resolving).
   - **Modification state**: when `SkillEntryModified` is true, a red `locally modified` chip; tooltip shows both short hashes (`<disk sha> != manifest <sha>` — 10-char prefixes are enough).
   - Size: the 005A spec mentions size; the manifest does not carry it (caps are import-time gates). Show `SKILL.md` size from the existing file listing or omit — do not invent a field.
2. **Filter bar**: free-text name filter + trust dropdown + role chips + status dropdown (`all | ok | degraded`) — degraded filtering is the primary operator question ("what can my agents not see right now?").
3. **Detail drawer** (row click): full `notes` (the SELECTION "why it earns a slot" reason), `license`, full `source` path, `requires` with per-requirement met/unmet marks, `imported_at`, `source_ref`, full `sha256`.

## 3. Flows

### Remove (FR-008 / FR-010)

- Existing endpoint: `DELETE /api/skills/{name}`.
- Required behaviour change (server slice): the endpoint must refuse (409) when the target directory has **no** manifest entry, unless the request carries an explicit override (`?force=1` + confirm dialog "hand-written skill — delete anyway?"). Manifest-declared skills delete normally (directory + manifest entry).
- UI: Trash action per row; confirmation dialog names the skill, its source and its roles; after success, refresh the table. Never offer remove for a skill absent from the manifest without the override path.

### Re-sync (single skill, without touching the others)

- Re-sync is an operator CLI action (`cmd/skillimport`), not a server API: the server imports happen from the source corpus which only the host machine has.
- UI: on the detail drawer of a manifest entry, show the **Re-sync** affordance as a command card the operator can copy:
  `skillimport --name <name> --force --selection specs/005A-skill-library/SELECTION.md --dest skills`
  plus, when `locally modified`, the warning that `--force` overwrites the local edit (the importer refuses without `--force`; a locally edited skill is kept and shown as modified — spec edge case).
- After a re-sync the operator reloads the page; the new `sha256`/`imported_at` come back from the manifest.

### Degraded skills

- No remove/re-sync special-casing beyond the reason display. The page is the place FR-005's "Skills page MUST show why" lands: the `unmet` list must be visible on the row (chip tooltip is acceptable) without opening the drawer.

## 4. Server-side dependency (for the backend slice, not the UI owner)

`GET /api/skills` currently returns `skillFileNode` from directory listing + `skill.LoadDir` metadata. The decoration needed: join each node with its `LibraryEntry` (by dir base name, case-insensitive) and add `library: { source, source_ref, imported_at, trust, roles, status, unmet, modified }`. Skills present on disk but absent from the manifest render with `library: null` and the UI must show them as **hand-written** (first-party treatment per plan §4, no provenance row).

## 5. Acceptance checks for the UI slice

1. All 50 rows render with source, ref, trust, roles; zero rows show "unknown".
2. `cloud-iam-deep` shows the degraded chip with `unmet: binary aws; binary az`.
3. A hand-edited SKILL.md flips the row to `locally modified` with the hash-diff tooltip.
4. Remove of a manifest skill works; remove of a hand-written skill refuses without the explicit override.

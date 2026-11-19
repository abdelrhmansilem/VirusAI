# Implementation Plan: 005A Skill Library

**Spec**: `spec.md` | **Status**: draft | **Owner**: chief (curation), builder (importer)

## 1. Slices

| Slice | Delivers | Note |
|---|---|---|
| S1 manifest | `library.json`, schema, validator | the contract everything else reads |
| S2 importer | copy, validate, dedupe, requirement check | runs offline, no server needed |
| S3 loader integration | degraded handling in `assembly.go`, cap | the server must never ship a broken skill to a model |
| S4 UI | Skills page with source, trust, roles, status, remove, re-sync | read-mostly, low risk |
| S5 curation | the 50, written in `SELECTION.md` | the actual product value |

## 2. Manifest

`skills/library.json`:

```json
{
  "version": 1,
  "generated_at": "2026-11-19T00:00:00Z",
  "skills": [
    {
      "name": "hunt-http-smuggling",
      "source": "D:/skills/Skills-Repos/Claude-BugHunter/skills/hunt-http-smuggling",
      "source_ref": "git:7f3a1c9",
      "imported_at": "2026-11-19T00:00:00Z",
      "sha256": "<hash of SKILL.md>",
      "trust": "reviewed",
      "tags": ["web", "proxy", "desync"],
      "roles": ["webapp"],
      "requires": { "mcps": [], "binaries": ["curl"] },
      "license": "see source",
      "notes": "payload tables; requires an HTTP/2 capable client"
    }
  ]
}
```

`imported_at` never changes on a no-op run. `sha256` is recomputed on every verify and compared to detect local edits.

## 3. Importer

A Go command `cmd/skillimport`, run by a developer, not by the server:

```
skillimport --selection specs/005A-skill-library/SELECTION.md --dest skills --dry-run
skillimport --name hunt-ssrf --force
skillimport --verify
skillimport --remove hunt-ssrf
```

Steps per skill:

1. Resolve the source directory, refuse if it is a symlink pointing outside the declared root.

2. Parse the frontmatter. Require `name` and `description`; require `name == dirname`.

3. Measure sizes against the caps.

4. Scan for secret patterns (AWS key, private key block, JWT, bearer token, generic high-entropy assignment). Report count and path only.

5. Resolve `mcps` against the MCP registry JSON and `binaries` against `exec.LookPath`.

6. Copy with a temp dir then rename, so a failed copy leaves nothing behind.

7. Append or update the manifest entry.

Exit codes: 0 clean, 1 refused items present, 2 usage error. The summary prints imported, skipped, refused, degraded, and each reason with the source path.

## 4. Loader integration

`server/assembly.go` already filters skills per agent. Add:

- Read the manifest at startup; a skill present on disk but absent from the manifest is `hand-written` and treated as first-party.

- A `degraded` skill is filtered out of an agent list unless the agent run declares the missing requirement as optional. Simpler and safer: filter it out entirely and show a warning in the UI.

- Enforce the 200-skill cap with a deterministic order (manifest order) and a startup warning when exceeded.

## 5. Roles

`roles.skill_tags` from phase 016 lets a role prefer a tag set. The `Skill` tool description for a role lists only that role skills first, then the shared ones, so a webapp run is not shown a mainframe skill.

## 6. Selection method

Inclusion rules, applied in order:

1. The skill changes what the agent does on a target we actually test: web app, API, mobile, cloud, or reporting. A generic software-engineering skill is out.

2. It carries concrete payloads, tables, or a procedure, not just principles.

3. It does not duplicate a bundled skill. Where it does, the bundled one wins and the entry is noted as a reference.

4. It declares no MCP server we do not ship, or it can be imported `degraded` with a stated requirement.

5. License is acceptable for local use.

The result is 40 new entries plus the 10 bundled, listed in `SELECTION.md` with source, reason and role. Any candidate that fails rules 1 to 5 is listed in the same file under `Excluded` with the reason, so the decision is auditable and re-openable.

## 7. Security analysis

- **Skill content is instruction text executed by a model.** A hostile skill is a prompt-injection vector. Mitigation: trust level per entry, source recorded, no `unreviewed` skill in a default role set, and the Skills page always shows the source.

- **Skill scripts are code.** A skill `scripts/` directory must never be auto-executed by the loader; the agent may run it through `Bash`, which is already audited by phase 014.

- **Path handling in the importer**: destination is `skills/<name>` with `name` validated against `^[a-z0-9][a-z0-9-]{1,63}$`; no traversal, no absolute names, no Windows reserved names.

- **Secret scan output** never prints the matched value, only a count and a path, so importing a bad skill does not leak the secret into a log or a report.

- **Supply chain**: `source_ref` pins a commit; a re-sync to a moved branch is a deliberate `--force` action, not silent.

## 8. Tests and gates

| Gate | Evidence |
|---|---|
| G-build | `go build ./...`; importer builds on Windows and Linux |
| G-run | clean `skills/`, import 50, server starts, `Skill` tool lists 50 |
| G-auth | three planted bad skills refused; a traversal name refused; a symlinked source outside the root refused |
| G-evidence | dry run summary; idempotence mtime diff; manifest hash verify output |
| G-ship | packaged build lists the library with sources |

Unit: `cmd/skillimport/import_test.go`, `cmd/skillimport/secret_scan_test.go`, `server/skill_manifest_test.go`.

## 9. Risks

| Risk | Mitigation |
| Imported skills duplicate each other semantically | curation by rule 3, plus a `tags` review pass; duplicates are merged, not both kept |
| 50 descriptions still bloat the prompt | cap and role filtering; measure the description bytes in a test and fail above 24 KB |
| Upstream repos change | `source_ref` pinned, re-sync explicit, hash diff shown |
| A skill instructs destructive behaviour | trust levels, and phase 014 audit plus phase 016 scope gate sit under the skill, not inside it |

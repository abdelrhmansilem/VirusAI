# Verify — G-evidence (005A skill library)

**Date**: 2026-11-28 · **Branch**: `release/0.2.0-beta`

Plan §8: *dry run summary; idempotence mtime diff; manifest hash verify output.*

## 1. Dry-run summary writes nothing

`TestDryRunWritesNothing` (`cmd/skillimport/import_test.go`) proves the dry run copies no skill and writes no manifest; the summary still reports every item. Dry-run against the real selection on the clean tree:

```
$ go run ./cmd/skillimport --all --selection specs/005A-skill-library/SELECTION.md --dest skills --dry-run
  secret-scan skills/cloud-iam-deep: pattern private-key-block, 1 hit(s) — review (value not printed)
  secret-scan skills/report-writing: pattern bearer-token, 1 hit(s) — review (value not printed)
imported=50 skipped=0 refused=0 degraded=1
```

## 2. Idempotence (FR-002 / SC-003) — second run performs zero writes

Second full import immediately after the first:

```
$ go run ./cmd/skillimport --all --selection specs/005A-skill-library/SELECTION.md --dest skills
imported=0 skipped=50 refused=0 degraded=0
  skipped api-recon: first-party entry already recorded and unchanged
  skipped aih-recon: already imported from D:/skills/Skills-Repos/Ai-Hunting/opencode/skills/aih-recon, content unchanged — no write
  ... (50 lines total)
```

Manifest byte-hash before and after that second run:

```
before=9de26eaa7f1eb8a8cc733a495300fe13250679ad7963e06e7c4c7a30f6dbb0dc
after =9de26eaa7f1eb8a8cc733a495300fe13250679ad7963e06e7c4c7a30f6dbb0dc
IDEMPOTENT_MANIFEST
```

`TestImportThenIdempotent` additionally proves the **mtime** of the copied SKILL.md does not change on a no-op run (SC-003's mtime proof), and `TestManifestRewrittenWhenEntryChanges` guards the inverse: a real change always rewrites the file (this caught a snapshot-aliasing bug during development where changes were silently swallowed).

## 3. Manifest hash verify output

```
$ go run ./cmd/skillimport --verify
ok       api-recon  trust=first-party status=ok sha256=9e591b5776
ok       api-security  trust=first-party status=ok sha256=90d784eabb
... (50 lines)
ok       security-arsenal  trust=reviewed status=ok sha256=c33ecb1a56
verify: 50 ok, 0 modified, 0 missing, 50 total
```

`TestVerifyDetectsLocalEdit` proves the negative case: editing an imported SKILL.md makes `--verify` fail with `MODIFIED <name>: sha256 ... on disk != manifest ...` and exit 1. `TestShippedSkillLibraryManifestMatchesDisk` runs the same hash check for every shipped entry on every `go test ./server` run.

## 4. Secret scan report shape (FR-011 / SC-005)

The scan reports **counts and paths only** — the matched value is never stored in the manifest nor printed:

```
  secret-scan skills/cloud-iam-deep: pattern private-key-block, 1 hit(s) — review (value not printed)
  secret-scan skills/report-writing: pattern bearer-token, 1 hit(s) — review (value not printed)
```

Manual review of the two hits (checked against the source files, not against any real credential): `cloud-iam-deep/SKILL.md:47` embeds a documentation placeholder `"private_key": "-----BEGIN PRIVATE KEY-----..."` and `report-writing/SKILL.md:90` uses the literal `Authorization: Bearer ATTACKER_TOKEN_HERE` as a redaction template. Neither is a secret; no manifest field stores a match value. `TestSecretPatternsDetectSyntheticSamples` / `TestSecretPatternsIgnoreProse` / `TestHitStructNeverCarriesValue` pin the scanner behaviour, including that serialised hits contain no matched value.

## 5. Manifest listing (provenance view, SC-004)

```
$ go run ./cmd/skillimport --list
NAME                             TRUST        STATUS    ROLES                          REF/SHA
api-recon                        first-party  ok        recon,api                      git:dfa2f3/9e591b5776
bbot-recon                       first-party  ok        recon                          git:1e9cb3/f0836e51d1
aih-recon                        reviewed     ok        recon                          local-s:2026-1/c41132ff56
hunt-source-leak                 reviewed     ok        recon,web                      git:7c368c/ab5146c6af
cloud-iam-deep                   reviewed     degraded  cloud                          git:7c368c/d495d06f40
...
total: 50
```

Every row carries a real source ref (`git:<sha>` for git sources — Claude-BugHunter pinned at `git:7c368cb7` 2026-10-25; `local-snapshot:<date>` for the non-git Ai-Hunting corpus, 2026-10-21; per-skill git commits for the bundled skills) and a real timestamp. Zero `unknown`.

## Result

**G-evidence: GREEN.**

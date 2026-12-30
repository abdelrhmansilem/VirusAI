---
owner: 005B implementation
created: 2026-12-30
status: green
---

# G-evidence

Gate question: is the pack's provenance and requirement state recorded in a form someone can audit later?

## A manifest row

```json
{
  "name": "cloud-aws",
  "dir": "strix/cloud/aws",
  "pack": "strix",
  "status": "ok",
  "sha256": "01e7b09a275572ac17c8906126120e135eca922f04ecb31087f7360ca9defc13",
  "source_ref": "a1ccf77",
  "license": "Apache-2.0"
}
```

- `dir` is the path relative to the skills root: `strix/<category>/<name>`. First-party rows use `name`,
  and older 005A rows carry a `skills/` prefix, which the lister strips rather than rewriting.
- `sha256` is the hash of the converted `SKILL.md` as written, so drift after import is detectable.
- `status` is `ok` or `degraded`; a degraded row carries `unmet`, e.g. `["binary opengrep"]`. That field is
  what the Skills page and the spawn gate read - an earlier version recorded the reason only in the
  human-readable `notes` and left `unmet` empty, which is a reason nobody could read.

## The NOTICE

```
$ sed -n '1,8p' /tmp/ev4/skills/strix/NOTICE
Strix skill pack
================

Source:  https://github.com/usestrix/strix
License: Apache License 2.0, https://www.apache.org/licenses/LICENSE-2.0
commit a1ccf777d80e812edf23fc8b82bdc17def6143ac (read from the source checkout at import time)
Imported: 67 skills, from the flat files at strix/skills/<category>/<name>.md.
```

The full 40-character commit is there because it was read from the checkout; `--source-ref` was the short
form `a1ccf77` and was not used, because the checkout answered. The file also carries the change statement
required for modified Apache-2.0 material, and the repository-level `NOTICE` points at it.

## Reproducing

```
go run ./cmd/skillimport --pack strix --source <strix checkout> --dest /tmp/ev/skills
jq '.skills | length' /tmp/ev/skills/library.json
jq -r '.skills[] | select(.status=="degraded") | .name + " " + (.unmet|join(","))' /tmp/ev/skills/library.json
sed -n '1,10p' /tmp/ev/skills/strix/NOTICE
```

## What this gate does not show

That the converted bodies read well to a model. Conversion correctness is covered by the token tests and
by reading the diff; usefulness to an agent is not measured here.

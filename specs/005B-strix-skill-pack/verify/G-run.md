---
owner: 005B implementation
created: 2026-12-30
status: green
---

# G-run

Gate question: does the importer run against the real Strix checkout and produce the pack the spec
describes?

## Setup

Source: a clone of `usestrix/strix` at `/workspace/strix-src`, checked out at `a1ccf777d80e...`.
Destination: an empty directory. No manifest existed beforehand.

## Observed

```
$ go run ./cmd/skillimport --pack strix --source /workspace/strix-src --dest /tmp/ev4/skills
imported=59 skipped=18 refused=0

$ go run ./cmd/skillimport --pack strix --source /workspace/strix-src --dest /tmp/ev4/skills
imported=59 skipped=18 refused=0
```

The second run left both files untouched: `library.json` mtime unchanged, `strix/NOTICE` mtime unchanged.
That is what T010 asks for, and it only holds because a re-import of unchanged content keeps its original
`imported_at` - the first version bumped it every run, so the bytes differed by a timestamp on every
import.

Counts against the source tree: 78 markdown files under `strix/skills/` = 77 skills + 1 category README;
10 excluded as reference-only (`analysis` 4, `coordination` 2, `scan_modes` 4); 67 manifest rows written;
59 available and 8 degraded. 67 skill directories now hold a `SKILL.md`:

```
$ find /tmp/ev4/skills -name SKILL.md | wc -l
67
```

## The eight degraded, and why

```
custom-source_aware_sast   unmet=binary opengrep
frameworks-django          unmet=binary opengrep,binary ripgrep
frameworks-springboot      unmet=binary opengrep,binary ripgrep
...
```

They name `opengrep` and `naabu`, which the image does not provide. They are imported, recorded and
**not offered to agents** (005A FR-005), which is the honest outcome: the alternative is a playbook that
tells an agent to run a tool that answers "command not found".

## What this gate does not show

A full end-to-end scan using an imported skill. No agent ran a playbook here; the gate covers import,
conversion and the requirement decision, not the model following the instructions.

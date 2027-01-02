---
owner: builder (T028)
created: 2027-01-02
status: green
---

# G-ship

Gate question (plan §9): the external engine ships as an optional capability with its attribution present, off by default, and nothing of it vendored or installed into this product.

## Commands

```bash
sed -n '28,46p' NOTICE
find . -path ./.git -prune -o -name 'strix*' -print | grep -v '^./web/node_modules'
grep -n -i 'strix|docker' install.sh
grep -n 'Enabled:       false' server/strix_preflight.go
go test ./cmd/skillimport/ -count=1
```

## Observed output (verbatim, trimmed)

Attribution (FR-017), from `NOTICE`:

```
Strix v1.7.1 — agent orchestration design (Apache License 2.0)
  Source: https://github.com/usestrix/strix, revision a1ccf77
  Licence: Apache License 2.0, https://www.apache.org/licenses/LICENSE-2.0
  ...
  no Strix source is vendored, linked or executed, and no Strix runtime is installed.

Strix skill pack - imported playbooks (Apache License 2.0)
  Source: https://github.com/usestrix/strix, the skill files under strix/skills/
```

Nothing of the engine is in the tree - the only `strix` paths are this product's own code and docs:

```
./bridge/strix
./server/strix_allowlist.go
./server/strix_preflight.go
./server/strix_registry.go
./server/strix_scan.go
./server/strix_view.go
...
```

`install.sh` installs Docker for the all-Docker install path and never installs, downloads or pins Strix; the engine binary is a path in configuration (`strix.strix_path`, default `strix`) that the bridge reads at spawn time.

Off by default, from the config defaults:

```
		Enabled:       false,
```

## What this holds

- **Apache-2.0 attribution is present and specific**: the upstream project, the revision, the licence URL, and exactly what was ported versus implemented natively.
- **Nothing is vendored or linked**: the bridge is this product's own python (standard library only), and the engine is an external process the operator supplies. The Go binary does not link it (FR-017).
- **The product installs and runs without the engine**: the capability is off by default, no scan can start, and `mcp__strix__*` does not exist until an operator enables it - so a user who never turns it on is unaffected.
- **The bridge's only runtime dependency is `python3`**, which the product already uses for the custom-script tool; a machine without it registers nothing and says why (see `G-auth.md`).

## What this does not prove

Distribution packaging of the bridge script itself (whether `bridge/strix/server.py` is included in every installer artefact) is not evidenced here; the script resolves beside the executable, and `strixBridgeScript` falls back to the working directory. A packaging check belongs with the release work in 023, not with this gate.

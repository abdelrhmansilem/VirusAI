# Publish target

Where VirusAI's artifacts are published, and why it is not the product repository
yet (T053).

## Current state

| Surface | Value |
|---|---|
| `desktop/package.json` → `build.publish.repo` | `abdelrhmansilem/Web-Landing-page-VirusAi` |
| Landing page download links | `github.com/abdelrhmansilem/Web-Landing-page-VirusAi/releases/download/v<version>/…` |
| Engine release workflow | publishes to the same repository |
| Product source repository | `abdelrhmansilem/VirusAI` |

Every artifact is served from one repository and every link points at that same
repository, so a download cannot resolve to two different places:

```
$ grep -rn "Web-Landing-page-VirusAi" desktop/package.json
desktop/package.json:34:      "repo": "Web-Landing-page-VirusAi"
```

## Why it is the landing repository

The first public beta was published before the product repository was renamed,
so the release assets, the landing page links and the updater's `latest.yml` all
live in `Web-Landing-page-VirusAi`. Moving them is not a config edit: the
updater resolves `latest.yml` from the publish repository, and every published
download URL is a permanent public link that older installs still follow.

## Pending rename

The publish target is **documented as pending**, not correct: releases belong in
the product repository. Switching is one change, made once, after the rename is
decided:

1. Rename or create the product release repository.
2. Change `build.publish.repo` in `desktop/package.json`.
3. Change every download URL in the landing page in the same commit.
4. Keep the old release assets reachable for existing installs, or leave the old
   tag in place and start the new repository at the next version.

Until all four happen together, the current target stays. Changing the publish
repo alone would split a release across two repositories and break the updater
for anyone on the previous version.

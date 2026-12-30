---
owner: 005B implementation
created: 2026-12-30
status: green
---

# G-auth

Gate question: what does the importer need in order to run, and what does it touch?

## Observed

The importer takes no credentials and makes no network call. It reads a directory tree and writes a
directory tree:

- `--source` is a path. The importer resolves the skills root from it and reads files. It never clones,
  fetches or contacts the source repository.
- `--dest` and `--manifest` are paths it writes.
- The only external process it runs is `git rev-parse HEAD` **inside** the given source directory, to read
  the commit for the NOTICE. That is a local read of `.git/HEAD`; it does not authenticate, and it does not
  reach a remote.

## Why this matters for provenance

Because the commit is read from the checkout rather than supplied, a source that is a git checkout yields a
commit that was measured. A source that is not a checkout - a tarball, a copied tree - falls back to
`--source-ref` and the NOTICE says so in those words: "not a git checkout, so this value was not verified".
`TestStrixSourceCommitReadsCheckout` covers both sides: a plain directory reports no commit, a real
repository reports its 40-character HEAD.

## What this gate does not show

Anything about the credentials the *runtime* uses. This is the importer's auth surface, not the server's.

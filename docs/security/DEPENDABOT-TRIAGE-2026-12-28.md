# Dependabot triage — 2026-12-28

Base commit: `296efa5` (main == release/0.2.0-beta at the time of triage).

GitHub reported **116 open Dependabot alerts** (103 distinct advisories) across 4 manifests:
3 critical / 53 high / 51 medium / 9 low.

| Manifest | Total | Critical | High | Medium | Low |
|---|---:|---:|---:|---:|---:|
| `web/package-lock.json` | 73 | 2 | 25 | 37 | 9 |
| `desktop/package-lock.json` | 25 | 1 | 20 | 4 | 0 |
| `skills/api-recon/scripts/package-lock.json` | 16 | 0 | 6 | 10 | 0 |
| `go.mod` | 2 | 0 | 2 | 0 | 0 |

## Remediated in this change

### 1. `go.mod` — `github.com/klauspost/compress` 1.18.6 → 1.21.0 (2 alerts)

- CVE-2026-116591 (GHSA-fpmh-frq8-7rj8): zstd panic on two-block frames.
- CVE-2026-63209 (GHSA-259r-337f-4rfw): compress/s2 integer overflow / OOB write.
- Reachability: `server/skill_zip.go` registers `zstd.ZipDecompressor` for uploaded skill
  archives (untrusted zip entries), and `server/task_archive_package.go` compresses task
  archives with zstd. The zstd decoder is on a user-controlled input path.
- `go mod tidy` also dropped two unused direct requirements (`fsnotify`, `zerolog` — no
  `.go` file imports them) and promoted `creack/pty` + `yaml.v3` to direct (they are
  imported directly).
- Verified: `go build ./...` OK, `go test ./server -run 'Test.*(Zip|Archive|Skill)'` OK.

### 2. `web/package-lock.json` — `npm audit fix` (73 alerts → 0)

`package.json` unchanged; the lockfile only. Result: `npm audit` reports 0 vulnerabilities
(662 packages, 91 packages removed, 29 changed).

Key bumps: `shadcn` 4.12.0→4.24.1 (dropped the old
`@modelcontextprotocol/sdk@1.29`/`express`/`hono`/`ajv`/`undici`/`cross-spawn`/`proxy-addr`
tree, now `@modelcontextprotocol/server|core@2.6.0`), `zod` 4.4.3→4.6.7,
`es-toolkit` 1.49.0→1.54.0, `source-map-js` 1.2.1→1.3.0, `undici` 7.28.0→7.30.5,
`ip-address` 10.2.0→10.7.8, `minimatch` 10.2.5→11.0.28, `semver` 7.8.6,
`browserslist` 4.30.0, `baseline-browser-mapping` 2.11.46, `brace-expansion` 5.1.6,
`systeminformation` 5.33.44, `postcss-selector-parser` 7.2.1.

Reachability notes:

- Almost the whole tree came in through the `shadcn` **devDependency** (CLI only,
  never shipped in `web/out`): `@modelcontextprotocol/sdk`, `express` (proxy-addr, qs),
  `hono`, `fast-uri`, `undici`, `systeminformation`, `cross-spawn`, `minimatch`,
  `js-yaml`, `postcss-selector-parser`, `brace-expansion`, `browserslist`.
- Actually shipped (browser bundle): `zod` (root runtime dependency) and `es-toolkit`
  (pulled by `recharts`). `source-map-js` and `baseline-browser-mapping` are build-time
  despite Dependabot's `runtime` scope tag.
- Verified: `npm run build` OK and `NEXT_EXPORT=1 npm run build:static` OK (static export
  synced to `server/webui/dist`).

### 3. `desktop` — `overrides` in `package.json` + lockfile (4 alerts → 0 for those)

Added:

```json
"overrides": {
  "semver": "7.8.6",
  "cross-spawn": "7.1.1"
}
```

- `semver` 7.7.4 → 7.8.6: the only **runtime** alert in desktop — `electron-updater`
  depends on `semver ~7.7.3` (ReDoS, CVE-2026-137201), upstream `6.8.11` is latest and
  not patched yet.
- `cross-spawn` 7.0.6 → 7.1.1: 3 alerts including the critical CVE-2026-137199
  (Windows batch-file command injection). Dev-only (`electron-builder` /
  `@malept/cross-spawn-promise` at package time).
- Verified: `npm run build` (tsc) OK, `npm test` OK (5 pass, 1 skipped).

### 4. `skills/api-recon/scripts` — `puppeteer-core` ^23.11.1 → ^26.3.0 (16 alerts → 0)

- Old tree pulled `extract-zip@2.0.1` (no fixed version exists for
  CVE-2026-19693 / CVE-2026-56876), `basic-ftp@5.3.1`, `ip-address@10.2.0`,
  `ws@8.21.0`, `zod@3.23.8`, `semver@7.8.5` via `@puppeteer/browsers@2.6.1` +
  `chromium-bidi@0.11.0`.
- `puppeteer-core@26.3.0` uses `@puppeteer/browsers@3.3.3` (modern-tar instead of
  extract-zip), `chromium-bidi@157` (`zod ^4.6.5`), `ws ^8.23.1`. `npm audit`: 0.
- Engine requirement rises to **Node >= 22.12.0** (was >= 18). `runtime_harvest.js`
  only uses stable APIs (`launch`, `newPage`, CDP session, `evaluateOnNewDocument`,
  `setRequestInterception`, `setCookie`, `goto`); `node --check` and a `require()`
  smoke test pass. No live browser run was done in this triage.

## Remaining open alerts after this change (21, all desktop build tooling)

All remaining alerts are `development` scope inside `electron-builder@26.18.0`
(latest) and its packaging helpers — none of it is bundled into the installer.

| Package | Alerts | Severity | Required by | Fix |
|---|---:|---|---|---|
| `tar` 7.5.23 | 19 | high / medium | `app-builder-lib ^7.5.7`, `node-gyp ^7.5.4` | patched only in `tar` 8.x (major); electron-builder has no release using it yet |
| `minimatch` 9.0.9 | 2 | medium | `@electron/universal ^9.0.3` | patched in 11.0.8 (major, out of `^9` range) |

Options if these must be zeroed before the next release: override `tar@8.2.3` /
`minimatch@11.0.8` in `desktop/package.json` and smoke-test `npm run dist` on Windows
(NSIS) and macOS (`--mac universal`). Not done here because the majors are unverified
against electron-builder's internals.

## Post-push check

Dependabot re-scans the default branch after the push. Expected remaining `is:open`
count: 21 (desktop `tar` + `minimatch` only).
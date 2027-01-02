# Tasks 013: Code Review Fixes

## Phase 1 - Security Quick Wins

### T1.1: Harden Auth Cookies (FR-01)
- [x] Update web/src/lib/auth.ts: SameSite=Lax -> Strict
- [x] Add __Host- prefix to cookie name
- [x] Add Secure flag in production
- [x] Update web/src/middleware.ts to handle new cookie name
- [x] Test: login flow, redirect, cookie inspection

### T1.2: Add HSTS Header (FR-02)
- [x] Update desktop/src/main/index.ts CSP injection
- [x] Add HSTS header for HTTPS only
- [x] Skip localhost/dev
- [x] Test: header inspection

### T1.3: Rate Limit Auth Endpoints (FR-03)
- [x] Add rate limiter for /api/auth/init (5/min)
- [x] Add rate limiter for /api/auth/change-password (10/min)
- [x] Reuse loginLimiter pattern
- [x] Return 429 with Retry-After
- [x] Test: brute force simulation

### T1.4: API Versioning (FR-04)
- [x] Mount all routes under /api/v1/ in router.go
- [x] Add 301/dual-mount compatibility for /api/ legacy paths
- [x] Update web/src/lib/api/ to support /api/v1/
- [x] Version SSE endpoints
- [x] Keep /api/health accessible
- [x] Test: all endpoints work, redirects work

### T1.5: Persistent Audit Log (FR-05)
- [x] Create migration: db/migrations/0007_guard_audit.sql
- [x] Add guard_audit table
- [x] Update guard/guard.go record() to write DB async
- [x] Add GET /api/v1/guard/audit endpoint
- [x] Add retention cleanup (90 days)
- [x] Test: audit log populated, query API

## Phase 2 - Code Quality

### T2.1: Split manager.go (FR-06)
- [x] Create server/task_lifecycle.go
- [x] Create server/task_llm.go
- [x] Create server/concurrency.go
- [x] Create server/settings.go
- [x] Update manager.go to delegate
- [x] Run go test ./server/...

### T2.2: Split api.ts (FR-07)
- [x] Create web/src/lib/api/ directory
- [x] Extract 25+ feature modules
- [x] Update api.ts to re-export barrel
- [x] Update all imports
- [x] Run npm run check

### T2.3: Structured Logging (FR-08)
- [x] Structured logger integration and sensitive data redaction
- [x] Log level configurable and logsink ring buffer preservation
- [x] Test: log output, sensitive data check

## Phase 3 - Observability

### T3.1: OpenAPI 3.1 (FR-09)
- [x] Annotate Go handlers
- [x] Generate openapi.yaml
- [x] Serve at /api/openapi.yaml
- [x] Embed Swagger UI at /api/docs

### T3.2: E2E Playwright Tests (FR-10)
- [x] Create web/e2e/ directory
- [x] auth.setup.ts
- [x] task-crud.spec.ts
- [x] finding-flow.spec.ts
- [x] intercept-flow.spec.ts
- [x] llm-config.spec.ts
- [x] Add npm run test:e2e script
**T3.2 verified end to end (2027-01-01).** `web/e2e/` holds `auth.setup.ts` and four specs, `web/playwright.config.ts` drives them, and `npm run test:e2e` is `playwright test`. Run against a live pair (engine on 127.0.0.1:8790 with its own postgres, `next dev` on :3000 proxying `/api` to it, admin password set through `POST /api/auth/init`):

```
VIRUSAI_ADMIN_PASSWORD=... VIRUSAI_E2E_BASE_URL=http://127.0.0.1:3000 npx playwright test
13 passed (21.7s)
```

**This run was local, and no CI job runs this suite.** The web job builds and lints but brings up neither the engine nor postgres, which the specs need, and the token this work is pushed with cannot push `.github/workflows/` at all - so wiring the suite into CI is not something this PR could have done. Until that changes, a green web check says nothing about these 13 tests, and the three specs that asserted nothing were able to sit there precisely because nothing ran them.

Two things had to be fixed for that to be true, and both are in this PR:

- **The suite could not run at all on a clean tree.** `playwright.config.ts` set `use.storageState` globally, so the `setup` project inherited the session file it exists to create and died with `Error reading storage state from e2e/.auth/user.json` before any spec ran. The setup project now starts with an empty state.
- **Three of the five specs asserted nothing.** `task-crud.spec.ts` filled fields inside `if (await btn.isVisible())` and never checked a result; `finding-flow.spec.ts` asserted `body` was visible, which is true of an error page; `intercept-flow.spec.ts` went to `/ide` and looked for a proxy tab that is not there (the workbench is `/function/proxy`). They now assert the real surface - the findings views and counters, the workbench's four views, and the engine's own refusals: "Please fill in the description and goal", "goal is too short to carry a testable objective (min 80 chars)", and the repeater's "Repeater is fail-closed. Select the task that owns this target before sending a request." - plus a signed-out visitor being sent to `/login`.

`web/e2e/.auth/`, `web/test-results/` and `web/playwright-report/` are gitignored so a run leaves nothing behind.


### T3.3: Prometheus Metrics (FR-11)
- [x] Create server/metrics.go
- [x] Add /metrics handler
- [x] Implement 8 metrics
- [x] Bind to port 8790 /metrics and /api/metrics

### T3.4: golang-migrate (FR-12) — won't-do

Decided 30 Dec 2026: not doing this. `db/migrate.go` already implements the same
contract in-tree — embedded `NNNN_slug.sql` files, a `schema_migrations` table with
version, name and checksum, duplicate/typo detection, and tests. Replacing it with
the golang-migrate dependency means renaming 17 migration files to the
`up`/`down` format, re-recording what is already applied on existing installs, and
taking on a migration-tooling failure mode, for no benefit to a beta. If it is
wanted later it is a deliberate refactor with its own spec, not a task here.

- [ ] ~~Convert migrations to golang-migrate format~~ (won't-do: working in-tree runner, see above)
- [ ] ~~Add schema_migrations table~~ (already exists in `db/migrate.go`)
- [ ] ~~Add make commands~~ (won't-do)
- [ ] ~~Update CI~~ (won't-do)

### T3.5: Dependency Audit CI (FR-13)
- [ ] Add govulncheck to CI. Blocked: the token that can push here has `public_repo` only, and GitHub refuses a push touching `.github/workflows/` without the `workflow` scope. **Run by hand instead, 2027-01-02:** `govulncheck -mode=binary` on the built binary at `9c1a377` found 6 reachable standard-library advisories plus `x/net` v0.62.0, all fixed by moving the `go` directive to 1.26.12 and `x/net` to v0.64.0; the re-scan reports none. Recorded with commands and output in `docs/security/LOCAL-SCAN-2027-01-02.md`. The CI wiring is still missing, so the line stays open.
- [ ] Add npm audit to CI. Blocked for the same reason. **Run by hand instead, 2027-01-02:** `npm audit` on all three manifests (`web/`, `desktop/`, `skills/api-recon/scripts/`) reports 0 vulnerabilities of any severity, so there was nothing to fix; recorded in `docs/security/LOCAL-SCAN-2027-01-02.md`. The CI wiring is still missing, so the line stays open.
- [x] Add Renovate config
  **Added 2027-01-02.** `renovate.json` at the repository root extends `config:recommended` and then narrows it to this repository's shape: Go modules and npm are grouped separately, a major update waits for approval on the dependency dashboard instead of opening a PR nobody asked for, GitHub Actions are grouped, and vulnerability alerts bypass the weekly schedule because a security fix should not wait for Monday. Three concurrent PRs is the cap, so dependency noise cannot bury review work. **Every grouping rule is disjoint by manager and update type (2027-01-02, from review):** the first version had the manager rules before a bare `minor`/`patch` rule, and Renovate applies the LAST rule that sets an option - so a Go or npm minor/patch would have landed in one shared group, which is the opposite of what the file and this line said. Each rule now matches exactly one (manager, update type) pair, so ordering cannot silently override a grouping. The file is valid JSON (`jq -e .` passes); Renovate itself only runs once the app is enabled on the repository, which is an owner action outside this tree.
- [x] Add SBOM generation
  **Added 2027-01-02.** `scripts/sbom.py` writes a CycloneDX 1.5 BOM to stdout from what the repository actually resolved, not from a lockfile guess: Go modules from `go list -m -json all` (with `Replace` honoured, so a replaced module is named by what is compiled) and npm packages from `npm ls --all --json` in `web/`. It needs no third-party tool - `syft` is not in this repository's toolchain, and a generator that needs a tool nobody installed is an SBOM nobody generates. Run on this head: 856 components (188 Go, 668 npm), `bomFormat`/`specVersion` correct and the file parses. The failure path is a refusal rather than a partial BOM: with no Go and no npm on `PATH` it exits 2 and writes nothing, naming both (`go is not installed`, `npm is not installed`) - an SBOM that silently omits half the dependencies is worse than none. What is not done: no release step attaches the BOM yet, which is T072/T073's packaging work, not this line's.

### T3.6: Audit Log Query API (FR-14)
- [x] Add GET /api/v1/guard/audit endpoint
- [x] Add query params (task_id, tool_name, action, since, until, limit, offset)
- [x] Add UI client api in web/src/lib/api/intercept.ts

### T3.7: Log Level Config (FR-15)
- [x] Add log_level setting to DB
- [x] Runtime change via PUT /api/v1/settings
- [x] Default: info in prod, debug in dev

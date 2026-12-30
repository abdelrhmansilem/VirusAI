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
- [ ] Create web/e2e/ directory
- [ ] auth.setup.ts
- [ ] task-crud.spec.ts
- [ ] finding-flow.spec.ts
- [ ] intercept-flow.spec.ts
- [ ] llm-config.spec.ts
- [ ] Add npm run test:e2e script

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
- [ ] Add govulncheck to CI
- [ ] Add npm audit to CI
- [ ] Add Renovate config
- [ ] Add SBOM generation

### T3.6: Audit Log Query API (FR-14)
- [x] Add GET /api/v1/guard/audit endpoint
- [x] Add query params (task_id, tool_name, action, since, until, limit, offset)
- [x] Add UI client api in web/src/lib/api/intercept.ts

### T3.7: Log Level Config (FR-15)
- [x] Add log_level setting to DB
- [x] Runtime change via PUT /api/v1/settings
- [x] Default: info in prod, debug in dev

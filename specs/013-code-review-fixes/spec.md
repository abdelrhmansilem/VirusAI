# Spec 013: Code Review Fixes - Security Hardening & Code Quality

## 1. Context & Motivation
A comprehensive code review identified 15 actionable items across security, architecture, code quality, and observability. This spec structures them into 3 phased deliveries with clear acceptance criteria.

## 2. Scope
| Phase | Theme | Items | Risk |
|-------|-------|-------|------|
| Phase 1 | Security Quick Wins | 5 | Low |
| Phase 2 | Code Quality & Maintainability | 3 | Medium |
| Phase 3 | Observability & Platform Maturity | 7 | Low |

Out of scope: RS256 JWT migration, gVisor skill sandbox, major architectural rewrites.

## 3. Phase 1 - Security Quick Wins

### FR-01: Harden Auth Cookies
- SameSite: Lax -> Strict
- Cookie prefix: __Host-
- Secure flag in production
- Middleware continues to work

### FR-02: Add HSTS Header
- Strict-Transport-Security: max-age=31536000; includeSubDomains; preload
- Only HTTPS, not localhost/dev

### FR-03: Rate Limit Auth Endpoints
- /api/auth/init: 5 req/min per IP
- /api/auth/change-password: 10 req/min per IP
- Reuse loginLimiter pattern
- 429 with Retry-After header

### FR-04: API Versioning (/api/v1/)
- All REST endpoints under /api/v1/
- Legacy /api/ returns 301 redirect for 1 release
- Frontend api.ts updated
- SSE endpoints versioned
- Health check unversioned

### FR-05: Persistent Audit Log
- New table: guard_audit_log (id, ts, task_id, tool_name, action, reason, command, input_hash, created_at)
- guard.Guard.record() writes to DB async
- Retention: 90 days
- API: GET /api/v1/guard/audit
- Known gap (30 Dec 2026): only task-scoped guards persist. The chat surface's guard
  (Server.chatGuard) writes no row, because guard_audit is scoped by task_id and the
  chat has no task. Closing it needs a nullable scope column with its own literal
  (chat) for the chat surface — a schema change, deliberately not part of the FR-05
  implementation. Chat tool calls stay in the in-memory ring only.

## 4. Phase 2 - Code Quality & Maintainability

### FR-06: Split manager.go
- task_lifecycle.go, task_llm.go, concurrency.go, settings.go
- manager.go imports and delegates
- All tests pass

### FR-07: Split api.ts
- 25+ feature files under web/src/lib/api/
- api.ts becomes re-export barrel
- TypeScript compiles, dev server starts

### FR-08: Structured Logging with slog
- Replace log.Printf with slog
- Common fields: task_id, request_id, worker, level
- JSON in production, text in dev
- Log level configurable via DB setting
- No sensitive data in logs

## 5. Phase 3 - Observability & Platform Maturity

### FR-09: OpenAPI 3.1 Specification
### FR-10: E2E Playwright Test Suite
### FR-11: Prometheus Metrics Endpoint
### FR-12: Database Migrations with golang-migrate
### FR-13: Dependency Audit in CI
### FR-14: Structured Audit Log Query API
### FR-15: Log Level Configuration

## 6. Non-Functional Requirements
- Backward compatibility: 301 redirects for 1 release
- Performance: slog < 5% CPU; audit write async
- Security: all new endpoints inherit JWT + intercept + target gate
- Testability: unit + integration + E2E

## 7. Acceptance Criteria
| Phase | Gate | Criteria |
|-------|------|----------|
| 1 | Security Review | All 5 FRs tested, no regression |
| 2 | Code Quality Review | Files split, slog adopted, no log.Printf |
| 3 | Platform Maturity Review | OpenAPI served, E2E green, metrics exposed |

## 8. Dependencies
FR01-05 (parallel) -> FR06/07 (parallel) -> FR08 -> FR09-15 (parallel)

## 9. Rollback Plan
- Phase 1: Revert commits; API v1 behind feature flag
- Phase 2: Revert split commits; slog behind env flag
- Phase 3: Disable /metrics; migration down scripts

## 10. Future Work (Post-Spec)
- RS256 JWT with JWKS endpoint (multi-instance)
- gVisor/Firecracker skill sandbox
- Distributed tracing (OpenTelemetry)
- Multi-region PostgreSQL replication
- Plugin marketplace with signature verification

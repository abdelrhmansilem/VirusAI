# Plan 013: Code Review Fixes - Implementation Plan

## Overview
This plan implements Spec 013 in 3 phases with 15 functional requirements.

## Phase 1 - Security Quick Wins (Week 1)

### FR-01: Harden Auth Cookies
Files: web/src/lib/auth.ts, web/src/middleware.ts
Changes: SameSite=Lax->Strict, add __Host- prefix, Secure flag in prod

### FR-02: Add HSTS Header
Files: desktop/src/main/index.ts
Changes: Add HSTS to CSP, only HTTPS, skip localhost

### FR-03: Rate Limit Auth Endpoints
Files: server/auth.go
Changes: Add loginLimiter for /api/auth/init (5/min) and /api/auth/change-password (10/min)

### FR-04: API Versioning
Files: server/server.go, web/src/lib/api.ts
Changes: Mount under /api/v1/, 301 redirects, update frontend

### FR-05: Persistent Audit Log
Files: db/migrations, guard/guard.go, server/server.go
Changes: New table, async DB write, API endpoint

## Phase 2 - Code Quality (Week 2-3)

### FR-06: Split manager.go
Files: server/manager.go -> task_lifecycle.go, task_llm.go, concurrency.go, settings.go

### FR-07: Split api.ts
Files: web/src/lib/api.ts -> web/src/lib/api/*.ts (25+ files)

### FR-08: Structured Logging with slog
Files: server/*.go, db/*.go, intercept/*.go, guard/*.go

## Phase 3 - Observability (Week 4-6)

### FR-09: OpenAPI 3.1
### FR-10: E2E Playwright Tests
### FR-11: Prometheus Metrics
### FR-12: golang-migrate
### FR-13: Dependency Audit CI
### FR-14: Audit Log Query API
### FR-15: Log Level Config

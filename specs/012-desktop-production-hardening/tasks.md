# Tasks: Phase 012 — Desktop Production Hardening & Core Distribution Fixes

- [x] **Task 1: D-1 PostgreSQL Durability Fix**
  - [x] Update `pgkit/pgkit.go` `ensureConfig` to write `fsync = on`, `synchronous_commit = on`, `full_page_writes = on`
  - [x] Add auto-migration logic to rewrite existing `postgresql.conf` containing legacy `fsync = off`
  - [x] Add unit test in `pgkit/pgkit_durability_test.go` verifying durability settings in generated config

- [x] **Task 2: D-8 Dynamic Free Port Detection**
  - [x] Implement `desktop/src/main/portfinder.ts` to probe free ports using Node `net`
  - [x] Wire dynamic port resolution into `desktop/src/main/index.ts` and `desktop/src/main/backend.ts` for backend (8790+), proxy (8791+), and PG (8792+)
  - [x] Update `pgkit/pgkit.go` loopback listener fallback if port is occupied

- [x] **Task 3: D-7 Zero-Token Desktop Onboarding Flow**
  - [x] Update `desktop/src/main/index.ts` to navigate to `/setup?token=...` directly when initial setup token is captured
  - [x] Update `web/src/app/(auth)/setup/page.tsx` to read `token` search parameter and auto-populate `setupToken`
  - [x] Show clean "Desktop Token Auto-Detected" badge in the UI instead of raw paste input

- [x] **Task 4: D-3 Users Table & Role Architecture**
  - [x] Add `users` table to `db/schema.sql` with `id`, `username`, `password_hash`, `role`, `created_at`, `updated_at`
  - [x] Implement user seeding and legacy migration in `db/db.go`
  - [x] Update `server/auth.go` to authenticate and issue JWT tokens linked to the user entity

- [x] **Task 5: D-2 Desktop Auto-Update Implementation**
  - [x] Add GitHub repository publish config in `desktop/package.json`
  - [x] Create `desktop/src/main/updater.ts` with auto-update check lifecycle and IPC handlers
  - [x] Wire updater initialization in `desktop/src/main/index.ts`

- [x] **Task 6: Open-Source AGPL-3.0 Attribution**
  - [x] Update `README.md` with explicit attribution notice for ARTEX foundation under AGPL-3.0
  - [x] Create/update `NOTICE` file specifying upstream copyrights and licenses

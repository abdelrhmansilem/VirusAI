# Implementation Plan: Phase 012 — Desktop Production Hardening & Core Distribution Fixes

## 1. Overview & Architecture

This plan operationalizes the architectural hardening across five subsystems:
1. **Database Durability Subsystem (`pgkit`)**: Replace unsafe performance hacks with safe WAL durability defaults while keeping startup fast.
2. **Network Port Manager (`desktop/src/main`, `pgkit`)**: Introduce dynamic loopback port discovery.
3. **Onboarding UX Subsystem (`desktop/src/main/index.ts`, `web/src/app/(auth)/setup`)**: Link setup token automatically.
4. **Identity & Auth Subsystem (`db/schema.sql`, `db/db.go`, `server/auth.go`)**: Create `users` table and bridge legacy single-user authentication.
5. **Desktop Lifecycle Subsystem (`desktop/package.json`, `desktop/src/main/updater.ts`)**: Wire `electron-updater` with GitHub releases.
6. **Licensing & Attribution (`README.md`, `NOTICE`)**: Credit ARTEX authors and preserve AGPL-3.0 compliance.

---

## 2. Technical Strategy by Task

### Task 1: PostgreSQL Durability Fix (`pgkit/pgkit.go`)
- Update `ensureConfig()`:
  - If `content` contains `fsync = off`, replace all occurrences of `fsync = off`, `synchronous_commit = off`, `full_page_writes = off` with `fsync = on`, `synchronous_commit = on`, `full_page_writes = on`.
  - Check for environment variable `VIRUSAI_PG_FAST_UNSAFE=1`: if set, use off, otherwise use on.
  - Set `wal_writer_delay = 200ms`, `checkpoint_timeout = 15min`.

### Task 2: Free Port Discovery (`desktop/src/main/portfinder.ts`, `backend.ts`, `settings.ts`)
- Implement port availability probing using Node's `net.createServer().listen(port)` in desktop main process.
- If `settings.backendPort` is unavailable, increment until a free loopback port is found.
- Pass resolved ports to Go engine via `-addr`, `-proxy`, and `-pg-port` arguments.
- In `pgkit/pgkit.go`, if configured port is busy by non-VirusAI process, auto-discover next port.

### Task 3: Zero-Friction Desktop Onboarding
- In `desktop/src/main/backend.ts`: When `state.setupToken` is captured from engine stdout, emit event or store in initial state.
- In `desktop/src/main/index.ts`: When loading `/setup` page, load with `?token=${state.setupToken}`.
- In `web/src/app/(auth)/setup/page.tsx`: Read `searchParams.get("token")` via Next.js `useSearchParams()`. If present, auto-fill `setupToken` and hide the raw token input field behind a subtle badge or collapsed accordion.

### Task 4: Users Table & Multi-User Architecture
- In `db/schema.sql`:
  ```sql
  CREATE TABLE IF NOT EXISTS users (
      id TEXT PRIMARY KEY,
      username TEXT UNIQUE NOT NULL,
      password_hash TEXT NOT NULL,
      role TEXT NOT NULL DEFAULT 'admin',
      created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
      updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
  );
  ```
- In `db/db.go`: Run migration on engine boot. If `users` is empty and `settings` has `auth.password_hash`, insert default user `VirusAI` with that hash.
- In `server/auth.go`: Support user authentication against `users` table with fallback to `settings` table.

### Task 5: Auto-Update in Electron
- Add `"electron-updater": "^6.3.9"` to `desktop/package.json`.
- Add `publish` configuration targeting GitHub repo `abdelrhmansilem/VirusAI`.
- Create `desktop/src/main/updater.ts` with `initAutoUpdater(mainWindow)`.
- Trigger background check for update 5 seconds after backend becomes healthy.

### Task 6: AGPL-3.0 License Attribution
- Update `README.md` and `NOTICE` to explicitly cite the ARTEX lineage, copyright holders, and license terms under GNU AGPL-3.0.

---

## 3. Verification & Safety Harness
- Build Go tests (`go test ./pgkit -v`, `go test ./server -v`, `go test ./db -v`).
- Rebuild Web UI (`npm run build:static`).
- Rebuild `virusai.exe -tags embedui`.
- Verify desktop TypeScript compilation (`npm run build` in `desktop/`).

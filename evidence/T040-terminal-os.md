# T040 — Terminal default profile from engine OS (not navigator)

Scope: web/src/stores/project-session-store.ts, web/src/lib/api/system.ts

## Change

- `defaultTerminalTab(os?)` now resolves the OS from a one-time read of
  `GET /api/health` (`os` = Go `runtime.GOOS`) cached in module-level
  `cachedEngineOS` and mirrored in store state `engineOS`. Navigator
  (`hostOS()`) is only a fallback while the engine OS is unavailable or on
  the server (SSR-safe: returns "unknown" when `window` is undefined).
- Added `ensureEngineOS()` store action that fetches `/api/health` once
  (guarded by `engineOSFetchStarted`) and stores the result. Auto-triggered
  on the client via `queueMicrotask` after store creation, plus callable from
  the IDE.
- Mapping: linux/darwin -> profile "shell"; windows/unknown -> "powershell".
- `web/src/lib/api/system.ts` health call kept as-is (returns `os`).

## Verification

```powershell
cd web; npx tsc --noEmit; echo EXIT=$?
```

```
EXIT=0
```

```powershell
cd web; npm run build; echo EXIT=$?
```

```
✓ Compiled successfully in 7.9min
  Running TypeScript ...
  Finished TypeScript in 6.8min ...
✓ Generating static pages using 7 workers (36/36) in 22.1s
BUILD_DONE_EXIT:0
```

## Not verified

- No packaged app / running engine was exercised, so the runtime value of
  `/api/health` `os` and the resulting default tab profile were not observed
  end-to-end. The fetch path is guarded and falls back to navigator.
- Persisted sessions created before this change keep their stored terminal
  tabs; only newly created default tabs use the engine OS.
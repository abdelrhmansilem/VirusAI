# C04 — "Keep me signed in" checkbox on login page (web side)

Scope: web/src/app/(auth)/login/page.tsx, web/src/lib/virusai.ts,
       desktop/src/preload/index.ts (checked, no change needed)

## Change

- Login page adds an unchecked "Keep me signed in" checkbox that is rendered
  only when `window.virusai?.app?.getAutoLogin` is available (desktop bridge).
  On mount it reads `getAutoLogin()` and sets the checked state; on change it
  calls `setAutoLogin(bool)`. No token is persisted in localStorage.
- `web/src/lib/virusai.ts` Bridge app interface gained optional
  `getAutoLogin?()` and `setAutoLogin?()` methods.
- `desktop/src/preload/index.ts` already exposes both methods (verified; no edit).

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
BUILD_DONE_EXIT:0
```

## Not verified

- No packaged desktop app run, so the checkbox visibility and the IPC
  round-trip against `app:getAutoLogin` / `app:setAutoLogin` were not exercised.
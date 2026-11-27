# T043 — Security Browser pane labelled as v0.3 (Coming soon)

Scope: web/src/components/ide/ide-shell.tsx

## Change

- Pane title renamed from "Browser (:8791)" to "Security Browser (v0.3)",
  consistent with browser-pane.tsx's "PLANNED FOR v0.3.0" disabled state.
- Toggling logic (showBrowser, addBrowserTab, closeBrowserTab, keyboard
  shortcut Ctrl+Shift+B) left untouched.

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

- Visual badge rendering was not checked in a browser; only type/build gates.
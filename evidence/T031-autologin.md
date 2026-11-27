# T031 — Desktop auto-login IPC + preload bridge

Scope: desktop/src/main/index.ts, desktop/src/preload/index.ts, web/src/lib/virusai.ts

Verified by tsc:

```
$ cd desktop; npx tsc --noEmit; echo EXIT=$?
EXIT=0
```

Main process handlers:

```
ipcMain.handle("app:getAutoLogin", (event) => { guard(event); return settings.autoLogin === true; });
ipcMain.handle("app:setAutoLogin", (event, enabled) => { guard(event); settings = saveSettings({...}); return settings.autoLogin === true; });
```

Preload bridge (desktop/src/preload/index.ts):

```
app: {
  getAutoLogin: () => ipcRenderer.invoke("app:getAutoLogin") as Promise<boolean>,
  setAutoLogin: (enabled) => ipcRenderer.invoke("app:setAutoLogin", enabled) as Promise<boolean>,
  ...
}
```

Web-side type (web/src/lib/virusai.ts):

```
getAutoLogin?(): Promise<boolean>;
setAutoLogin?(enabled: boolean): Promise<boolean>;
```

Bridge exposes names exactly as required: `app.getAutoLogin()` and
`app.setAutoLogin(bool)`. Value is read at boot (next launch takes effect).

Untested: end-to-end toggle from the web login page against a running engine
(not run; no dist).
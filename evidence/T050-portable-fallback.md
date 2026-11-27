# T050 — Portable read-only fallback (isWritableDir + notifyPortableFallback)

Scope: desktop/src/main/index.ts

Verified by tsc:

```
$ cd desktop; npx tsc --noEmit; echo EXIT=$?
EXIT=0
```

Relevant symbols:

```
19  // portable.flag block
37  let portableFallbackDir = "";
38  if (!isDev && fs.existsSync(portableFlag)) {
39    const portableData = path.join(path.dirname(process.execPath), "userdata");
40    if (isWritableDir(portableData)) { app.setPath("userData", portableData); }
41    else { portableFallbackDir = portableData; }
42  }
48  function isWritableDir(dir): boolean { ... probe write ... }
346 function notifyPortableFallback(dir): void { ... marker file ... dialog ... }
640 if (portableFallbackDir) {
641   console.warn(...);
642   backend.writeLog(line);
643   notifyPortableFallback(portableFallbackDir);   // called once per boot
644 }
```

Behaviour:
- portable.flag present but its folder not writable → userData stays at Electron
  default; a one-time warning dialog is shown (marker file
  `portable-fallback.notified` in userData prevents repeat modals).
- notifyPortableFallback is defined AND invoked (single call site, gated on
  portableFallbackDir being set).

Imports: `dialog` and `shell` are both imported from "electron" (lines 6, 11).

Untested: extraction to a read-only share / CD to trigger the fallback path
live. Logic verified by inspection only.
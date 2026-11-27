# B02 — Second instance dialog + focus

Scope: desktop/src/main/index.ts

Verified by code inspection + tsc:

```
$ cd desktop; npx tsc --noEmit; echo EXIT=$?
EXIT=0
```

Relevant symbols (line numbers):

```
71  const gotSingleInstanceLock = isDev ? true : app.requestSingleInstanceLock();
72  let focusRequested = false;
205 if (focusRequested && win === window) focusMainWindow();
290 function focusMainWindow(): void { ... }
301 async function offerFocusRunningInstance(): Promise<void> { ... dialog ... }
584 app.on("second-instance", () => { focusRequested = true; focusMainWindow(); });
592 if (!gotSingleInstanceLock) { await offerFocusRunningInstance(); return; }
```

Behaviour:
- A second launch that loses the single-instance lock no longer calls app.quit()
  before `ready`; instead it shows a dialog ("VirusAI is already running") with
  "Focus running instance" / "Quit", then quits.
- The primary records `focusRequested = true` and focuses its main window when it
  exists (or on ready-to-show), so a second launch before the first window is
  created is not lost.

Untested: live two-process repro (would require launching the packaged/running
app twice). Not performed per task scope (no electron-builder / dist).
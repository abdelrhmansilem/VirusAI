# T041 — Port-in-use dialog (promptPortInUse)

Scope: desktop/src/main/index.ts, desktop/src/main/portfinder.ts

Verified by tsc:

```
$ cd desktop; npx tsc --noEmit; echo EXIT=$?
EXIT=0
```

Relevant symbols:

```
326 async function promptPortInUse(port): Promise<"open" | "free" | "quit">
606 if (!engineAlreadyUp && !(await isPortAvailable(wantedPort))) {
607   const choice = await promptPortInUse(wantedPort);
608   if (choice === "open") { shell.openExternal(...); app.quit(); return; }
609   if (choice === "quit") { app.quit(); return; }
610   backendPort = await resolveBackendPort(wantedPort);
611 }
```

Behaviour: when the wanted backend port is busy and does not answer as a VirusAI
engine, the operator is offered "Open running instance" / "Use free ports" /
"Quit" instead of silently relocating or exiting. "Open" launches the existing
origin in the user's normal browser (never the privileged shell).

Untested: live collision with a foreign listener on 8790 (not reproduced).
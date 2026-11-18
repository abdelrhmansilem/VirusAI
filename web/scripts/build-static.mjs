import { spawnSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";
import process from "node:process";

// `NAME=value command` only works in POSIX shells. Launching Next through Node
// keeps the static export command identical on Windows, macOS, and Linux.
const nextBin = path.join(process.cwd(), "node_modules", "next", "dist", "bin", "next");
// Next 16 defaults to Turbopack. In this Windows environment its native
// compiler aborts during production compilation (0xC0000409), while Webpack
// produces the same static output reliably.
const logFile = process.env.VIRUSAI_BUILD_LOG;
const stdout = logFile ? fs.openSync(logFile, "w") : "inherit";
const stderr = logFile ? fs.openSync(logFile, "a") : "inherit";
const result = spawnSync(process.execPath, [nextBin, "build", "--webpack"], {
  env: {
    ...process.env,
    NEXT_EXPORT: "1",
    NEXT_TELEMETRY_DISABLED: "1",
    NODE_OPTIONS: `${process.env.NODE_OPTIONS || ""} --max-old-space-size=4096`.trim(),
  },
  stdio: logFile ? ["ignore", stdout, stderr] : "inherit",
});

if (typeof stdout === "number") fs.closeSync(stdout);
if (typeof stderr === "number") fs.closeSync(stderr);

if ((result.status ?? 1) === 0) {
  const outDir = path.join(process.cwd(), "out");
  const targetDir = path.join(process.cwd(), "..", "server", "webui", "dist");
  if (fs.existsSync(outDir)) {
    console.log(`Syncing static export from ${outDir} to ${targetDir}...`);
    fs.cpSync(outDir, targetDir, { recursive: true, force: true });
    console.log("Static export synced to server/webui/dist!");
  }
}

process.exit(result.status ?? 1);

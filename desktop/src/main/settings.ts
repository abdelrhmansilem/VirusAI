import { app } from "electron";
import fs from "node:fs";
import path from "node:path";

export interface Settings {
  /** Folder the Files pane and all relative paths are anchored to. */
  workspaceRoot: string;
  /** Port the VirusAI engine listens on. */
  backendPort: number;
  /** Port of the recording proxy inside the engine. */
  proxyPort: number;
  /** Port of the embedded Postgres cluster. */
  pgPort: number;
  /** Postgres DSN. Empty means the engine falls back to its own env/default. */
  pgDsn: string;
  /** Shell profile id used when a terminal tab opens. */
  defaultProfile: string;
  /** Route browser tabs through the recording proxy. */
  browserViaProxy: boolean;
  /** Consume the one-time local desktop session token on startup. */
  autoLogin: boolean;
}

const DEFAULTS: Settings = {
  workspaceRoot: "",
  backendPort: 8790,
  proxyPort: 8791,
  pgPort: 8792,
  pgDsn: "",
  defaultProfile: "powershell",
  // A browser proxy requires a selected task marker. It is enabled explicitly
  // from Proxy Workbench instead of being restored globally on startup.
  browserViaProxy: false,
  autoLogin: false,
};

function settingsPath(): string {
  return path.join(app.getPath("userData"), "settings.json");
}

export function loadSettings(): Settings {
  const file = settingsPath();
  let stored: Partial<Settings> = {};
  try {
    stored = JSON.parse(fs.readFileSync(file, "utf8")) as Partial<Settings>;
  } catch {
    // first run, or a corrupted file: defaults are the answer either way
  }
  const merged: Settings = { ...DEFAULTS, ...stored };
  if (!merged.workspaceRoot) {
    merged.workspaceRoot = path.join(app.getPath("documents"), "VirusAI");
    try {
      fs.mkdirSync(merged.workspaceRoot, { recursive: true });
    } catch {
      merged.workspaceRoot = app.getPath("userData");
    }
  }
  if (!stored.workspaceRoot) saveSettings(merged);
  return merged;
}

export function saveSettings(settings: Settings): Settings {
  fs.mkdirSync(path.dirname(settingsPath()), { recursive: true });
  fs.writeFileSync(settingsPath(), JSON.stringify(settings, null, 2), "utf8");
  return settings;
}

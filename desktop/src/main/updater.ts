import { app, BrowserWindow, ipcMain, net } from "electron";
import { autoUpdater, type UpdateInfo as ElectronUpdateInfo } from "electron-updater";

export interface UpdateInfo {
  available: boolean;
  currentVersion: string;
  latestVersion?: string;
  releaseUrl?: string;
  releaseNotes?: string;
  downloading?: boolean;
  downloaded?: boolean;
}

let cachedState: UpdateInfo = {
  available: false,
  currentVersion: app.getVersion(),
};

function broadcastUpdateState(): void {
  for (const win of BrowserWindow.getAllWindows()) {
    win.webContents.send("app:updateStatus", cachedState);
  }
}

/**
 * Checks GitHub releases API for the latest VirusAI version.
 */
export async function checkForUpdates(): Promise<UpdateInfo> {
  const currentVersion = app.getVersion();
  const repo = "abdelrhmansilem/VirusAI";
  const url = `https://api.github.com/repos/${repo}/releases/latest`;

  return new Promise((resolve) => {
    try {
      const req = net.request({
        url,
        method: "GET",
        headers: {
          "User-Agent": `VirusAI-Desktop/${currentVersion}`,
          Accept: "application/vnd.github.v3+json",
        },
      });

      let data = "";
      req.on("response", (res) => {
        if (res.statusCode !== 200) {
          resolve({ available: false, currentVersion });
          return;
        }

        res.on("data", (chunk) => {
          data += chunk.toString();
        });

        res.on("end", () => {
          try {
            const release = JSON.parse(data);
            const latestTag = (release.tag_name || "").replace(/^v/, "");
            const available = isNewerVersion(currentVersion, latestTag);
            cachedState = {
              available,
              currentVersion,
              latestVersion: release.tag_name,
              releaseUrl: release.html_url,
              releaseNotes: release.body,
            };
            broadcastUpdateState();
            resolve(cachedState);
          } catch {
            resolve({ available: false, currentVersion });
          }
        });
      });

      req.on("error", () => {
        resolve({ available: false, currentVersion });
      });

      req.end();
    } catch {
      resolve({ available: false, currentVersion });
    }
  });
}

function isNewerVersion(current: string, latest: string): boolean {
  if (!latest) return false;
  const parse = (v: string) => v.split(".").map((n) => parseInt(n, 10) || 0);
  const [cMaj, cMin, cPat] = parse(current);
  const [lMaj, lMin, lPat] = parse(latest);

  if (lMaj > cMaj) return true;
  if (lMaj === cMaj && lMin > cMin) return true;
  if (lMaj === cMaj && lMin === cMin && lPat > cPat) return true;
  return false;
}

/**
 * Initializes automatic background updates via electron-updater in packaged desktop releases.
 */
export function initAutoUpdater(): void {
  if (app.isPackaged) {
    autoUpdater.autoDownload = false;
    autoUpdater.autoInstallOnAppQuit = true;

    autoUpdater.on("update-available", (info: ElectronUpdateInfo) => {
      cachedState.available = true;
      cachedState.latestVersion = info.version;
      broadcastUpdateState();
    });

    autoUpdater.on("download-progress", () => {
      cachedState.downloading = true;
      broadcastUpdateState();
    });

    autoUpdater.on("update-downloaded", (info: ElectronUpdateInfo) => {
      cachedState.downloading = false;
      cachedState.downloaded = true;
      cachedState.latestVersion = info.version;
      broadcastUpdateState();
    });

    autoUpdater.on("error", (err: Error) => {
      console.warn("[updater] electron-updater error:", err.message);
    });

    setTimeout(() => {
      autoUpdater.checkForUpdates().catch(() => undefined);
    }, 12_000);
  }
}

export function registerUpdaterIpc(): void {
  ipcMain.handle("app:checkUpdate", async () => {
    return checkForUpdates();
  });

  ipcMain.handle("app:downloadUpdate", async () => {
    if (!app.isPackaged) return false;
    try {
      await autoUpdater.downloadUpdate();
      return true;
    } catch {
      return false;
    }
  });

  ipcMain.handle("app:installUpdate", () => {
    if (app.isPackaged) {
      autoUpdater.quitAndInstall();
    }
  });
}

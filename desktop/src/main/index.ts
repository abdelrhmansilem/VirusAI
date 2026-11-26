import {
  BrowserWindow,
  Menu,
  app,
  clipboard,
  dialog,
  ipcMain,
  net,
  protocol,
  session,
  shell,
} from "electron";
import fs from "node:fs";
import path from "node:path";
import { pathToFileURL } from "node:url";
import { BROWSER_PARTITION, installCertPinning } from "./certpin";
import { Backend } from "./backend";
import { BrowserTabs, type Bounds } from "./browser";
import { FsBridge } from "./fsbridge";
import { registerBrowserOps } from "./browser-bridge";
import { loadSettings, saveSettings, type Settings } from "./settings";
import { isEnginePort, resolveBackendPort, resolvePort } from "./portfinder";
import { initAutoUpdater, registerUpdaterIpc } from "./updater";

const isDev = process.argv.includes("--dev");
const devUi = process.env.VIRUSAI_DEV_UI ?? "";

// A portable archive opts in by placing portable.flag next to VirusAI.exe.
// This runs before any app paths are requested, which is the Electron-required
// point to redirect userData away from the installed user profile.
const portableFlag = path.join(path.dirname(process.execPath), "portable.flag");
if (!isDev && fs.existsSync(portableFlag)) {
  app.setPath("userData", path.join(path.dirname(process.execPath), "userdata"));
}

let win: BrowserWindow | null = null;
let backend: Backend | null = null;
let files: FsBridge | null = null;
let settings: Settings;
let quitting = false;

const tabsByWindow = new Map<number, BrowserTabs>();

if (!isDev && !app.requestSingleInstanceLock()) {
  app.quit();
}

// Must run before app is ready: markdown notes reference images by a relative
// path, and a plain http page cannot load file:// — a custom scheme is the only
// way to show them in the preview.
protocol.registerSchemesAsPrivileged([
  { scheme: "virusai-file", privileges: { standard: true, secure: true, supportFetchAPI: true, stream: true } },
]);

// The embedded UI is served by the backend itself, so it is same-origin with
// /api/*. Login/init/change-password set an HttpOnly virusai_token cookie that
// authenticates API calls directly — no IPC or JS token injection is needed.
function appUrl(pathname: string): string {
  const base = devUi || backend?.baseUrl || "http://127.0.0.1:8790";
  return `${base.replace(/\/$/, "")}${pathname}`;
}

// The Next dev server can take several seconds to answer its first request.
// A single loadURL at boot loses that race and strands the window on the error
// splash. Poll the base URL until it answers before loading the app.
async function waitForUi(url: string, timeoutMs = 45_000): Promise<boolean> {
  const deadline = Date.now() + timeoutMs;
  while (Date.now() < deadline) {
    const up = await new Promise<boolean>((resolve) => {
      let done = false;
      let timer: NodeJS.Timeout | undefined;
      const finish = (value: boolean) => {
        if (!done) { done = true; if (timer) clearTimeout(timer); resolve(value); }
      };
      timer = setTimeout(() => finish(false), 4000);
      try {
        const req = net.request({ url, method: "GET" });
        req.on("response", (res) => finish(res.statusCode != null));
        req.on("error", () => finish(false));
        req.end();
      } catch {
        finish(false);
      }
    });
    if (up) return true;
    await new Promise((resolve) => setTimeout(resolve, 500));
  }
  return false;
}
function splashHtml(message: string): string {
  const escaped = message.replace(/[<>&]/g, (c) => ({ "<": "&lt;", ">": "&gt;", "&": "&amp;" })[c] ?? c);
  return `<!doctype html><html><head><meta charset="utf-8"><style>
    :root { color-scheme: dark; }
    body { margin:0; height:100vh; display:grid; place-items:center;
      background:#0B0B0C; color:#F2F3F5;
      font-family:ui-sans-serif,system-ui,"Segoe UI",sans-serif; }
    .box { text-align:center; }
    .mark { font-size:30px; letter-spacing:.14em; font-weight:600; }
    .mark span { color:#C8102E; }
    .msg { margin-top:14px; font-size:13px; color:#8A8D93; white-space:pre-wrap; max-width:52ch; }
    .bar { margin:22px auto 0; width:220px; height:2px; background:#1A1A1C; overflow:hidden; }
    .bar i { display:block; height:100%; width:40%; background:#C8102E;
      animation:slide 1.1s ease-in-out infinite; }
    @keyframes slide { 0%{transform:translateX(-100%)} 100%{transform:translateX(350%)} }
  </style></head><body><div class="box">
    <div class="mark">VIRUS<span>AI</span></div>
    <div class="msg">${escaped}</div>
    <div class="bar"><i></i></div>
  </div></body></html>`;
}

const PRELOAD = path.join(__dirname, "..", "preload", "index.js");

function webPreferences(): Electron.WebPreferences {
  return {
    preload: PRELOAD,
    contextIsolation: true,
    nodeIntegration: false,
    sandbox: true,
    spellcheck: false,
    webviewTag: false,
    devTools: isDev,
  };
}

function isInternalOrigin(targetUrl: string): boolean {
  if (devUi && targetUrl.startsWith(devUi)) return true;
  try {
    const parsed = new URL(targetUrl);
    const isLoopback = parsed.hostname === "127.0.0.1" || parsed.hostname === "localhost";
    const port = parsed.port || (parsed.protocol === "https:" ? "443" : "80");
    return isLoopback && port === String(settings.backendPort);
  } catch {
    return false;
  }
}

function createWindow(url?: string): BrowserWindow {
  const iconPath = path.join(__dirname, "..", "..", "assets", "icon.ico");
  const window = new BrowserWindow({
    width: 1480,
    height: 940,
    minWidth: 1024,
    minHeight: 640,
    backgroundColor: "#0B0B0C",
    show: true,
    title: "VirusAI",
    icon: iconPath,
    autoHideMenuBar: true,
    webPreferences: webPreferences(),
  });

  // Detached panes open as real windows with the same bridge, but external URLs
  // must open in the user's default browser and never receive the privileged bridge.
  window.webContents.setWindowOpenHandler(({ url: target }) => {
    if (!/^https?:\/\//i.test(target)) return { action: "deny" };
    if (!isInternalOrigin(target)) {
      void shell.openExternal(target);
      return { action: "deny" };
    }
    return {
      action: "allow",
      overrideBrowserWindowOptions: {
        width: 1100,
        height: 820,
        backgroundColor: "#0B0B0C",
        autoHideMenuBar: true,
        webPreferences: webPreferences(),
      },
    };
  });

  if (url) {
    void window.loadURL(url).catch(() => undefined);
  }

  window.once("ready-to-show", () => {
    window.show();
  });
  window.on("closed", () => {
    const id = window.id;
    tabsByWindow.get(id)?.destroyAll();
    tabsByWindow.delete(id);
    if (win === window) win = null;
  });

  Menu.setApplicationMenu(null);
  return window;
}

function tabsFor(window: BrowserWindow | null): BrowserTabs | null {
  if (!window) return null;
  let tabs = tabsByWindow.get(window.id);
  if (!tabs) {
    tabs = new BrowserTabs(window);
    tabsByWindow.set(window.id, tabs);
  }
  return tabs;
}

function tabsForSender(event: Electron.IpcMainInvokeEvent): BrowserTabs {
  const window = BrowserWindow.fromWebContents(event.sender);
  const tabs = tabsFor(window);
  if (!tabs) throw new Error("ipc: no window for browser call");
  return tabs;
}

async function boot(window: BrowserWindow): Promise<void> {
  await backend?.start();

  const state = backend?.getState();
  if (!state?.running) {
    const detail = state?.lastError || "engine failed to start";
    const logs = (backend?.getLogs() ?? []).slice(-6).join("\n");
    await window.loadURL(`data:text/html;charset=utf-8,${encodeURIComponent(splashHtml(`${detail}\n\n${logs}`))}`);
    return;
  }

  // The setup token only exists until an admin password is set. Copy it to clipboard
  // and navigate directly to /setup?token=... for zero-friction desktop onboarding.
  if (state.setupToken) {
    clipboard.writeText(state.setupToken);
    try {
      await window.loadURL(appUrl(`/setup?token=${encodeURIComponent(state.setupToken)}`));
      return;
    } catch (err) {
      console.warn("[desktop] direct setup navigation failed, falling back to /ide", err);
    }
  }

  // Subsequent launches: with the admin password already set the engine prints
  // a one-time desktop session token. Consuming it sets the session cookie and
  // redirects to /ide, so the operator never sees a login form on their own
  // machine (web mode in a normal browser keeps the login page).
  if (settings.autoLogin && state.desktopToken) {
    try {
      await window.loadURL(appUrl(`/api/auth/desktop-session?token=${encodeURIComponent(state.desktopToken)}`));
      return;
    } catch (err) {
      console.warn("[desktop] auto-session navigation failed, falling back to /ide", err);
    }
  }

  try {
    await window.loadURL(appUrl("/ide"));
  } catch {
    try {
      await window.loadURL(appUrl("/login"));
    } catch (err) {
      // A rejected loadURL that escapes boot() becomes an unhandled rejection:
      // the window stays blank with no explanation. Say what failed instead.
      const msg = `could not load the UI at ${appUrl("/")}\n\n${String(err)}`;
      await window
        .loadURL(`data:text/html;charset=utf-8,${encodeURIComponent(splashHtml(msg))}`)
        .catch(() => undefined);
    }
  }
  window.show(); window.focus(); if (isDev) window.webContents.openDevTools({ mode: "detach" });
}

function guard(event: Electron.IpcMainInvokeEvent): void {
  // Prevent untrusted child frames or iframes from invoking privileged IPC
  if (event.senderFrame && event.senderFrame.parent !== null) {
    throw new Error("ipc: frames forbidden");
  }

  const rawUrl = event.senderFrame?.url ?? "";
  if (!rawUrl || !isInternalOrigin(rawUrl)) {
    throw new Error("ipc: unexpected sender");
  }
}

function registerIpc(): void {
  registerUpdaterIpc();
  ipcMain.handle("app:info", (event) => {
    guard(event);
    return {
      version: app.getVersion(),
      platform: process.platform,
      baseUrl: backend?.baseUrl ?? "",
      setupToken: backend?.getState().setupToken ?? "",
      workspaceRoot: settings.workspaceRoot,
      proxyPort: settings.proxyPort,
      backendPort: settings.backendPort,
      dev: isDev,
    };
  });

  ipcMain.handle("app:chooseFolder", async (event) => {
    guard(event);
    const parentWin = BrowserWindow.fromWebContents(event.sender) ?? win ?? undefined;
    const result = parentWin
      ? await dialog.showOpenDialog(parentWin, { properties: ["openDirectory", "createDirectory"] })
      : await dialog.showOpenDialog({ properties: ["openDirectory", "createDirectory"] });
    if (result.canceled || !result.filePaths[0]) return null;
    return result.filePaths[0];
  });

  ipcMain.handle("app:reveal", (event, target: string) => {
    guard(event);
    shell.showItemInFolder(target);
    return true;
  });

  ipcMain.handle("app:openExternal", async (event, url: string) => {
    guard(event);
    if (!/^https?:\/\//i.test(url)) throw new Error("only http(s) urls");
    await shell.openExternal(url);
    return true;
  });

  ipcMain.handle("settings:get", (event) => {
    guard(event);
    return settings;
  });

  ipcMain.handle("settings:set", (event, patch: Partial<Settings>) => {
    guard(event);
    settings = saveSettings({ ...settings, ...patch });
    files?.setRoot(settings.workspaceRoot);
    return settings;
  });

  ipcMain.handle("backend:state", (event) => {
    guard(event);
    return backend?.getState() ?? null;
  });

  ipcMain.handle("backend:logs", (event) => {
    guard(event);
    return backend?.getLogs() ?? [];
  });

  ipcMain.handle("backend:restart", async (event) => {
    guard(event);
    await backend?.restart();
    return backend?.getState() ?? null;
  });

  ipcMain.handle("fs:root", (event) => {
    guard(event);
    return files?.getRoot() ?? "";
  });
  ipcMain.handle("fs:setRoot", async (event, newRoot: string) => {
    guard(event);
    if (!newRoot || typeof newRoot !== "string") return files?.getRoot() ?? "";
    files?.setRoot(newRoot);
    settings.workspaceRoot = files?.getRoot() ?? newRoot;
    return files?.getRoot() ?? "";
  });
  ipcMain.handle("fs:list", async (event, rel: string, showHidden: boolean) => {
    guard(event);
    return files!.list(rel, showHidden);
  });
  ipcMain.handle("fs:read", async (event, rel: string) => {
    guard(event);
    return files!.read(rel);
  });
  ipcMain.handle("fs:write", async (event, rel: string, content: string) => {
    guard(event);
    await files!.write(rel, content);
    return true;
  });
  ipcMain.handle("fs:mkdir", async (event, rel: string) => {
    guard(event);
    await files!.mkdir(rel);
    return true;
  });
  ipcMain.handle("fs:rename", async (event, from: string, to: string) => {
    guard(event);
    await files!.rename(from, to);
    return true;
  });
  ipcMain.handle("fs:remove", async (event, rel: string) => {
    guard(event);
    await files!.remove(rel);
    return true;
  });

  ipcMain.handle("browser:create", (event, tabId: string, bounds: Bounds, url: string) => {
    guard(event);
    tabsForSender(event).create(tabId, bounds, url);
    return true;
  });
  ipcMain.handle("browser:bounds", (event, tabId: string, bounds: Bounds) => {
    guard(event);
    tabsForSender(event).setBounds(tabId, bounds);
    return true;
  });
  ipcMain.handle("browser:visible", (event, tabId: string, visible: boolean) => {
    guard(event);
    tabsForSender(event).setVisible(tabId, visible);
    return true;
  });
  ipcMain.handle("browser:navigate", (event, tabId: string, url: string) => {
    guard(event);
    tabsForSender(event).navigate(tabId, url);
    return true;
  });
  ipcMain.handle("browser:back", (event, tabId: string) => {
    guard(event);
    tabsForSender(event).back(tabId);
    return true;
  });
  ipcMain.handle("browser:forward", (event, tabId: string) => {
    guard(event);
    tabsForSender(event).forward(tabId);
    return true;
  });
  ipcMain.handle("browser:reload", (event, tabId: string) => {
    guard(event);
    tabsForSender(event).reload(tabId);
    return true;
  });
  ipcMain.handle("browser:devtools", (event, tabId: string) => {
    guard(event);
    tabsForSender(event).openDevTools(tabId);
    return true;
  });
  ipcMain.handle("browser:screenshot", async (event, tabId: string) => {
    guard(event);
    const out = path.join(app.getPath("userData"), "evidence", "screenshots");
    return tabsForSender(event).screenshot(tabId, out);
  });
  ipcMain.handle("browser:destroy", (event, tabId: string) => {
    guard(event);
    tabsForSender(event).destroy(tabId);
    return true;
  });
  ipcMain.handle("browser:proxy", async (event, enabled: boolean, port: number, taskId?: string) => {
    guard(event);
    await tabsForSender(event).setProxy(enabled, port, taskId);
    return true;
  });
  ipcMain.handle("browser:proxied", (event) => {
    guard(event);
    return tabsForSender(event).isProxied();
  });
}

function registerFileProtocol(): void {
  protocol.handle("virusai-file", async (request) => {
    try {
      const url = new URL(request.url);
      const rel = decodeURIComponent(url.pathname.replace(/^\/+/, ""));
      const root = files?.getRoot();
      if (!root) return new Response("no workspace", { status: 404 });
      const target = path.resolve(root, rel);
      const relative = path.relative(root, target);
      if (relative.startsWith("..") || path.isAbsolute(relative)) {
        return new Response("forbidden", { status: 403 });
      }
      return await net.fetch(pathToFileURL(target).toString());
    } catch {
      return new Response("not found", { status: 404 });
    }
  });
}

app.on("second-instance", () => {
  if (win) {
    if (win.isMinimized()) win.restore();
    win.focus();
  }
});

app.whenReady().then(async () => {
  settings = loadSettings();

  // Dynamic Free Port Discovery: avoid conflicts with existing services
  const engineAlreadyUp = await isEnginePort(settings.backendPort || 8790);
  const backendPort = await resolveBackendPort(settings.backendPort || 8790);
  let proxyPort = settings.proxyPort || 8791;
  let pgPort = settings.pgPort || 8792;

  // If the engine is already running, its proxy and pg ports are already occupied by that engine,
  // so do not treat them as conflicts. Only resolve new ports if starting a new engine.
  if (!engineAlreadyUp) {
    proxyPort = await resolvePort(proxyPort, [backendPort]);
    pgPort = await resolvePort(pgPort, [backendPort, proxyPort]);
  }

  if (backendPort !== settings.backendPort || proxyPort !== settings.proxyPort || pgPort !== settings.pgPort) {
    settings = saveSettings({ ...settings, backendPort, proxyPort, pgPort });
  }

  backend = new Backend(settings);
  files = new FsBridge(settings.workspaceRoot);
  const splash = `data:text/html;charset=utf-8,${encodeURIComponent(splashHtml("starting the engine…"))}`;
  win = createWindow(splash);
  tabsFor(win);

  // The browser pane pins the local recording-proxy CA (specs/002 FR-012..FR-014).
  // certpin.ts owns the verify proc: DER-identity against the pinned CA,
  // Chromium-OK passthrough, retrying CA reads, and logged reason codes.
  // FR-014: every [certpin] line must survive in a packaged build, where there
  // is no console. Route the injected logger through Backend.writeLog() so the
  // lines land in <userData>/engine.log; keep console visibility in dev only.
  const certLog = backend.writeLog.bind(backend);
  installCertPinning(session.fromPartition(BROWSER_PARTITION), (line) => {
    if (isDev) console.warn(line);
    certLog(line);
  });

  // Strict CSP for the main application shell to defend against renderer exploitation
  session.defaultSession.webRequest.onHeadersReceived((details, callback) => {
    const responseHeaders: Record<string, string[]> = {
      ...details.responseHeaders,
      "Content-Security-Policy": [
        "default-src 'self' http://127.0.0.1:* http://localhost:* ws://127.0.0.1:* ws://localhost:* virusai-file:; " +
        "script-src 'self' 'unsafe-inline'" + (isDev ? " 'unsafe-eval'" : "") + " http://127.0.0.1:* http://localhost:*; " +
        "style-src 'self' 'unsafe-inline' http://127.0.0.1:* http://localhost:*; " +
        "img-src 'self' data: blob: virusai-file: http://127.0.0.1:* http://localhost:*; " +
        "font-src 'self' data: http://127.0.0.1:* http://localhost:*; " +
        "connect-src 'self' http://127.0.0.1:* http://localhost:* ws://127.0.0.1:* ws://localhost:*; " +
        "frame-ancestors 'none';"
      ],
    };

    // HSTS only for production HTTPS responses to non-loopback hosts. Skip dev
    // builds and local hosts, and tolerate special schemes (virusai-file:, file:)
    // that do not parse as URLs.
    if (!isDev) {
      try {
        const url = new URL(details.url);
        const host = url.hostname.toLowerCase();
        const isLocal =
          host === "localhost" ||
          host.endsWith(".localhost") ||
          host === "127.0.0.1" ||
          host === "0.0.0.0" ||
          host === "::1" ||
          host === "[::1]";
        if (url.protocol === "https:" && !isLocal) {
          responseHeaders["Strict-Transport-Security"] = ["max-age=31536000; includeSubDomains; preload"];
        }
      } catch {
        // malformed / special-scheme URL: skip HSTS
      }
    }

    callback({ responseHeaders });
  });

  registerFileProtocol();

  backend.on("log", (line: string) => {
    for (const window of BrowserWindow.getAllWindows()) {
      window.webContents.send("backend:log", line);
    }
  });
  backend.on("state", (state: unknown) => {
    for (const window of BrowserWindow.getAllWindows()) {
      window.webContents.send("backend:state", state);
    }
  });

  registerIpc();
  initAutoUpdater();
  try {
    await boot(win);
    const dataDir = path.join(app.getPath("userData"), "data");
    var desktopBridge: import("./bridge").DesktopBridge | undefined;
    var stopBrowserOps: (() => void) | undefined;
    void import("./bridge").then(async ({ connectDesktopBridge }) => {
      const bridge = await connectDesktopBridge({ dataDir, enginePort: backendPort });
      desktopBridge = bridge;
      const tabs = tabsFor(win);
      if (tabs) {
        stopBrowserOps = registerBrowserOps(bridge, tabs, { screenshotDir: path.join(dataDir, "browser-shots") });
      }
    }).catch((e) => console.warn("[bridge] unavailable:", e instanceof Error ? e.message : e));
  } catch (err) {
    // boot() already degrades to a splash for expected failures; this catches
    // the surprise ones so startup never dies as an unhandled rejection.
    console.error("[desktop] boot failed", err);
    dialog.showErrorBox("VirusAI", `Startup failed:\n\n${String(err)}`);
  }

  // Browser proxy attribution is task-specific. Do not restore the old global
  // on-start proxy setting: it had no task marker and could only fail closed.
});

app.on("window-all-closed", () => {
  app.quit();
});

app.on("before-quit", async (event) => {
  if (quitting) return;
  event.preventDefault();
  quitting = true;
  for (const tabs of tabsByWindow.values()) tabs.destroyAll();
  tabsByWindow.clear();
  await backend?.stop();
  app.quit();
});

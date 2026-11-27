import { contextBridge, ipcRenderer } from "electron";

/**
 * The only bridge between the sandboxed renderer and the host.
 *
 * Nothing here takes a command line, a shell name, or an absolute path: the
 * renderer can list/read/write inside the active workspace, and it can drive
 * the browser views it created. If a target's page ever manages to run script
 * in our renderer, this surface is what it gets — keep it boring.
 */
const api = {
  isDesktop: true as const,

  app: {
    info: () => ipcRenderer.invoke("app:info"),
    chooseFolder: () => ipcRenderer.invoke("app:chooseFolder"),
    reveal: (target: string) => ipcRenderer.invoke("app:reveal", target),
    openExternal: (url: string) => ipcRenderer.invoke("app:openExternal", url),
    checkUpdate: () => ipcRenderer.invoke("app:checkUpdate"),
    downloadUpdate: () => ipcRenderer.invoke("app:downloadUpdate"),
    installUpdate: () => ipcRenderer.invoke("app:installUpdate"),
    // T031: auto-login opt-in from the web login page. Takes effect on the next
    // launch, because the engine's one-time desktop token is consumed at boot.
    getAutoLogin: () => ipcRenderer.invoke("app:getAutoLogin") as Promise<boolean>,
    setAutoLogin: (enabled: boolean) => ipcRenderer.invoke("app:setAutoLogin", enabled) as Promise<boolean>,
    onUpdateStatus: (cb: (status: unknown) => void) => {
      const handler = (_e: unknown, status: unknown) => cb(status);
      ipcRenderer.on("app:updateStatus", handler);
      return () => ipcRenderer.removeListener("app:updateStatus", handler);
    },
  },

  settings: {
    get: () => ipcRenderer.invoke("settings:get"),
    set: (patch: Record<string, unknown>) => ipcRenderer.invoke("settings:set", patch),
  },

  backend: {
    state: () => ipcRenderer.invoke("backend:state"),
    logs: () => ipcRenderer.invoke("backend:logs"),
    restart: () => ipcRenderer.invoke("backend:restart"),
    onLog: (cb: (line: string) => void) => {
      const handler = (_e: unknown, line: string) => cb(line);
      ipcRenderer.on("backend:log", handler);
      return () => ipcRenderer.removeListener("backend:log", handler);
    },
    onState: (cb: (state: unknown) => void) => {
      const handler = (_e: unknown, state: unknown) => cb(state);
      ipcRenderer.on("backend:state", handler);
      return () => ipcRenderer.removeListener("backend:state", handler);
    },
  },

  fs: {
    root: () => ipcRenderer.invoke("fs:root"),
    setRoot: (path: string) => ipcRenderer.invoke("fs:setRoot", path),
    list: (path: string, showHidden = false) => ipcRenderer.invoke("fs:list", path, showHidden),
    read: (path: string) => ipcRenderer.invoke("fs:read", path),
    write: (path: string, content: string) => ipcRenderer.invoke("fs:write", path, content),
    mkdir: (path: string) => ipcRenderer.invoke("fs:mkdir", path),
    rename: (from: string, to: string) => ipcRenderer.invoke("fs:rename", from, to),
    remove: (path: string) => ipcRenderer.invoke("fs:remove", path),
  },

  browser: {
    create: (tabId: string, bounds: unknown, url: string) =>
      ipcRenderer.invoke("browser:create", tabId, bounds, url),
    setBounds: (tabId: string, bounds: unknown) => ipcRenderer.invoke("browser:bounds", tabId, bounds),
    setVisible: (tabId: string, visible: boolean) => ipcRenderer.invoke("browser:visible", tabId, visible),
    navigate: (tabId: string, url: string) => ipcRenderer.invoke("browser:navigate", tabId, url),
    back: (tabId: string) => ipcRenderer.invoke("browser:back", tabId),
    forward: (tabId: string) => ipcRenderer.invoke("browser:forward", tabId),
    reload: (tabId: string) => ipcRenderer.invoke("browser:reload", tabId),
    devtools: (tabId: string) => ipcRenderer.invoke("browser:devtools", tabId),
    screenshot: (tabId: string) => ipcRenderer.invoke("browser:screenshot", tabId),
    destroy: (tabId: string) => ipcRenderer.invoke("browser:destroy", tabId),
    setProxy: (enabled: boolean, port: number, taskId?: string) => ipcRenderer.invoke("browser:proxy", enabled, port, taskId),
    isProxied: () => ipcRenderer.invoke("browser:proxied"),
    onEvent: (cb: (event: unknown) => void) => {
      const handler = (_e: unknown, payload: unknown) => cb(payload);
      ipcRenderer.on("browser:event", handler);
      return () => ipcRenderer.removeListener("browser:event", handler);
    },
  },
};

contextBridge.exposeInMainWorld("virusai", api);

export type VirusAIApi = typeof api;

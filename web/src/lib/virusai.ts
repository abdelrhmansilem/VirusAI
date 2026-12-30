"use client";

/**
 * Typed access to the Electron preload bridge.
 *
 * The same UI runs in a normal browser (where the bridge is absent) so every
 * caller must handle `bridge() === null`: in web mode the Files pane falls back
 * to a notice and the Browser pane opens the URL in a new tab instead of an
 * embedded view.
 */

import { auth } from "@/lib/auth";
import type { WorkspaceRootInfo } from "@/lib/types";

export interface DirEntry {
  name: string;
  path: string;
  dir: boolean;
  size: number;
  mtime: number;
}

export interface BrowserEvent {
  tabId: string;
  type: "loading" | "navigate" | "title" | "error" | "gone";
  url?: string;
  title?: string;
  loading?: boolean;
  canGoBack?: boolean;
  code?: number;
  desc?: string;
  reason?: string;
}

export interface AppInfo {
  version: string;
  platform: string;
  baseUrl: string;
  setupToken: string;
  workspaceRoot: string;
  proxyPort: number;
  backendPort: number;
  dev: boolean;
}

export interface UpdateStatus {
  available: boolean;
  currentVersion: string;
  latestVersion?: string;
  releaseUrl?: string;
  releaseNotes?: string;
  downloading?: boolean;
  downloaded?: boolean;
}

export interface Rect {
  x: number;
  y: number;
  width: number;
  height: number;
}

interface Bridge {
  isDesktop: boolean;
  app: {
    info(): Promise<AppInfo>;
    chooseFolder(): Promise<string | null>;
    reveal(target: string): Promise<void>;
    openExternal(url: string): Promise<void>;
    checkUpdate(): Promise<UpdateStatus>;
    downloadUpdate(): Promise<boolean>;
    installUpdate(): Promise<void>;
    // T031/C04: auto-login opt-in from the web login page (desktop only).
    getAutoLogin?(): Promise<boolean>;
    setAutoLogin?(enabled: boolean): Promise<boolean>;
    onUpdateStatus(cb: (status: UpdateStatus) => void): () => void;
  };
  settings: {
    get(): Promise<Record<string, unknown>>;
    set(patch: Record<string, unknown>): Promise<Record<string, unknown>>;
  };
  backend: {
    state(): Promise<unknown>;
    logs(): Promise<string[]>;
    restart(): Promise<unknown>;
    onLog(cb: (line: string) => void): () => void;
    onState(cb: (state: unknown) => void): () => void;
  };
  fs: {
    root(): Promise<string>;
    setRoot(path: string): Promise<string>;
    list(path: string, showHidden?: boolean): Promise<DirEntry[]>;
    read(path: string): Promise<string>;
    write(path: string, content: string): Promise<boolean>;
    mkdir(path: string): Promise<boolean>;
    rename(from: string, to: string): Promise<boolean>;
    remove(path: string): Promise<boolean>;
  };
  browser: {
    create(tabId: string, bounds: Rect, url: string): Promise<boolean>;
    setBounds(tabId: string, bounds: Rect): Promise<boolean>;
    setVisible(tabId: string, visible: boolean): Promise<boolean>;
    navigate(tabId: string, url: string): Promise<boolean>;
    back(tabId: string): Promise<boolean>;
    forward(tabId: string): Promise<boolean>;
    reload(tabId: string): Promise<boolean>;
    devtools(tabId: string): Promise<boolean>;
    screenshot(tabId: string): Promise<string>;
    destroy(tabId: string): Promise<boolean>;
    setProxy(enabled: boolean, port: number, taskId?: string): Promise<boolean>;
    isProxied(): Promise<boolean>;
    onEvent(cb: (event: BrowserEvent) => void): () => void;
  };
}

declare global {
  interface Window {
    virusai?: Bridge;
  }
}

function createWebBridge(): Bridge {
  const getAuthHeader = (): Record<string, string> => {
    const token = typeof window !== "undefined" ? auth.getToken() : null;
    const headers: Record<string, string> = {};
    if (token) {
      headers.Authorization = `Bearer ${token}`;
    }
    return headers;
  };

  // requestJson + responseError keep the backend's JSON error body (e.g. the
  // shared 015 refusal "access denied: path escapes workspace root") instead of
  // flattening failures to a bare HTTP status text.
  const responseError = async (res: Response, fallback: string): Promise<string> => {
    try {
      const body = (await res.json()) as { error?: unknown };
      if (typeof body.error === "string" && body.error.trim()) return body.error.trim();
    } catch {
      // Non-JSON body: keep the status-based fallback.
    }
    return `${fallback}: ${res.statusText}`;
  };
  const requestJson = async <T>(url: string, init?: RequestInit): Promise<T> => {
    const res = await fetch(url, {
      ...init,
      headers: { ...getAuthHeader(), ...((init?.headers as Record<string, string> | undefined) ?? {}) },
    });
    if (!res.ok) throw new Error(await responseError(res, `${init?.method ?? "GET"} failed`));
    if (res.status === 204) return undefined as T;
    return res.json() as Promise<T>;
  };

  return {
    isDesktop: false,
    app: {
      async info() {
        return {
          version: "0.2.0-beta.1",
          platform: "web",
          baseUrl: typeof window !== "undefined" ? window.location.origin : "",
          setupToken: "",
          workspaceRoot: "workspace",
          proxyPort: 8791,
          backendPort: 8790,
          dev: false,
        };
      },
      async chooseFolder() {
        if (typeof window === "undefined") return null;
        return window.prompt("Enter workspace folder path or relative subfolder:") || null;
      },
      async reveal() {},
      async openExternal(url: string) {
        if (typeof window !== "undefined") window.open(url, "_blank");
      },
      // Updates are a desktop capability: the web app is served by the engine
      // the user is already running, so there is nothing to update from here.
      async checkUpdate() {
        const info = await this.info();
        return { available: false, currentVersion: info.version };
      },
      async downloadUpdate() {
        return false;
      },
      async installUpdate() {},
      onUpdateStatus() {
        return () => undefined;
      },
    },
    settings: {
      async get() {
        return {};
      },
      async set(patch) {
        return patch;
      },
    },
    backend: {
      async state() {
        return { ok: true };
      },
      async logs() {
        return [];
      },
      async restart() {
        return {};
      },
      onLog() {
        return () => {};
      },
      onState() {
        return () => {};
      },
    },
    fs: {
      // 015 FR-006: the resolver (GET /api/workspace/root) owns the root. Report
      // its path unless the resolver says the project root is missing, in which
      // case keep the legacy default instead of silently re-rooting elsewhere.
      async root() {
        try {
          const info = await requestJson<WorkspaceRootInfo>("/api/workspace/root");
          if (info.path && info.source !== "project-missing") return info.path;
        } catch {
          // Engine unreachable: keep the legacy default below.
        }
        return "workspace";
      },
      async setRoot(path: string) {
        return path;
      },
      async list(relPath: string): Promise<DirEntry[]> {
        const query = relPath ? `?path=${encodeURIComponent(relPath)}` : "";
        const data = await requestJson<{ entries?: DirEntry[] }>(`/api/workspace/list${query}`);
        return (data.entries || []).map(
          (e: { name: string; path: string; dir: boolean; size: number; mtime: number }) => ({
            name: e.name,
            path: e.path,
            dir: e.dir,
            size: e.size,
            mtime: e.mtime,
          }),
        );
      },
      async read(relPath: string): Promise<string> {
        const data = await requestJson<{ binary?: boolean; content?: string }>(
          `/api/workspace/read?path=${encodeURIComponent(relPath)}`,
        );
        if (data.binary) throw new Error("Binary file cannot be viewed in text editor");
        return data.content ?? "";
      },
      async write(relPath: string, content: string): Promise<boolean> {
        await requestJson<{ ok: boolean }>("/api/workspace/write", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ path: relPath, content }),
        });
        return true;
      },
      async mkdir(relPath: string): Promise<boolean> {
        await requestJson<{ ok: boolean }>("/api/workspace/mkdir", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ path: relPath }),
        });
        return true;
      },
      async rename(from: string, to: string): Promise<boolean> {
        const content = await this.read(from);
        await this.write(to, content);
        await this.remove(from);
        return true;
      },
      async remove(relPath: string): Promise<boolean> {
        await requestJson<{ ok: boolean }>(`/api/workspace/delete?path=${encodeURIComponent(relPath)}`, {
          method: "DELETE",
        });
        return true;
      },
    },
    browser: {
      async create() {
        return true;
      },
      async setBounds() {
        return true;
      },
      async setVisible() {
        return true;
      },
      async navigate() {
        return true;
      },
      async back() {
        return true;
      },
      async forward() {
        return true;
      },
      async reload() {
        return true;
      },
      async devtools() {
        return true;
      },
      async screenshot() {
        return "";
      },
      async destroy() {
        return true;
      },
      async setProxy() {
        return true;
      },
      async isProxied() {
        return true;
      },
      onEvent() {
        return () => {};
      },
    },
  };
}

let cachedWebBridge: Bridge | null = null;

export function bridge(): Bridge | null {
  if (typeof window === "undefined") return null;
  if (window.virusai) return window.virusai;
  if (!cachedWebBridge) {
    cachedWebBridge = createWebBridge();
  }
  return cachedWebBridge;
}

export function isDesktop(): boolean {
  return typeof window !== "undefined" && !!window.virusai;
}

/** Absolute URL for a file inside the workspace, usable in <img src>. */
export function workspaceFileUrl(rel: string): string {
  if (typeof window !== "undefined" && window.virusai) {
    return `virusai-file://local/${rel.split("/").map(encodeURIComponent).join("/")}`;
  }
  return `/api/workspace/download?path=${encodeURIComponent(rel)}`;
}

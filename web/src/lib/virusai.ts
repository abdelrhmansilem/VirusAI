"use client";

/**
 * Typed access to the Electron preload bridge.
 *
 * The same UI runs in a normal browser (where the bridge is absent) so every
 * caller must handle `bridge() === null`: in web mode the Files pane falls back
 * to a notice and the Browser pane opens the URL in a new tab instead of an
 * embedded view.
 */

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

export interface Rect {
  x: number;
  y: number;
  width: number;
  height: number;
}

interface Bridge {
  isDesktop: true;
  app: {
    info(): Promise<AppInfo>;
    chooseFolder(): Promise<string | null>;
    reveal(target: string): Promise<void>;
    openExternal(url: string): Promise<void>;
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
    setProxy(enabled: boolean, port: number): Promise<boolean>;
    isProxied(): Promise<boolean>;
    onEvent(cb: (event: BrowserEvent) => void): () => void;
  };
}

declare global {
  interface Window {
    virusai?: Bridge;
  }
}

export function bridge(): Bridge | null {
  if (typeof window === "undefined") return null;
  return window.virusai ?? null;
}

export function isDesktop(): boolean {
  return bridge() !== null;
}

/** Absolute URL for a file inside the workspace, usable in <img src>. */
export function workspaceFileUrl(rel: string): string {
  return `virusai-file://local/${rel.split("/").map(encodeURIComponent).join("/")}`;
}

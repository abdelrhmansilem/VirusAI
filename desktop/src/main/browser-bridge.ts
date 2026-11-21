/**
 * Phase 014 T-05 — CDP op layer for the operator-visible browser pane.
 *
 * This module drives the live WebContentsViews owned by BrowserTabs through
 * Electron's `webContents.debugger.attach("1.3")`. It never opens a second
 * browser and never emulates one in web mode (FR-004). BrowserTabs is used
 * READ-ONLY: tab lifecycle changes go through its public methods (create,
 * destroy, setVisible); its private views/visible collections are only READ
 * to find the active WebContents for the debugger. browser.ts is not edited.
 *
 * Each op returns a typed BridgeResponse ({ok:true,result} |
 * {ok:false,error:{code,message}}). Nothing throws through the tool layer.
 * Failure codes: no_active_tab, debugger_detached, navigation_blocked,
 * page_crashed, bad_request, unknown_tab, op_failed. The engine-side
 * desktop_unavailable is produced by the bridge when the socket is gone.
 *
 * Safe protocol barrier: only http:, https: and about:blank are navigable.
 * file:, javascript:, vbscript:, data:, chrome: and bare hosts are refused
 * with navigation_blocked before any CDP command is sent.
 */

import crypto from "node:crypto";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import type { WebContents, WebContentsView } from "electron";
import type { Bounds, BrowserTabs } from "./browser";
import type { BridgeRequest, BridgeResponse, DesktopBridge, OpHandler } from "./bridge";

/** Exact op names. They map 1:1 to the browser_* tool seeds in agent/toolcatalog.go. */
export const BROWSER_OPS = [
  "navigate", "click", "type", "key", "scroll", "wait",
  "dom", "text", "console", "network", "screenshot", "tabs",
] as const;

export type BrowserOpCode =
  | "no_active_tab"
  | "debugger_detached"
  | "navigation_blocked"
  | "page_crashed"
  | "desktop_unavailable"
  | "bad_request"
  | "unknown_tab"
  | "op_failed";

export class BrowserOpError extends Error {
  readonly code: string;
  constructor(code: string, message: string) {
    super(message);
    this.name = "BrowserOpError";
    this.code = code;
  }
}

const ok = (id: string, result: unknown): BridgeResponse => ({ id, ok: true, result });
const fail = (id: string, code: string, message: string): BridgeResponse => ({
  id, ok: false, error: { code, message },
});

function clamp(n: number, lo: number, hi: number): number {
  return Math.max(lo, Math.min(hi, Number.isFinite(n) ? n : lo));
}
const delay = (ms: number): Promise<void> =>
  new Promise((resolve) => setTimeout(resolve, Math.max(0, ms)));

// --- bounded buffers (FR: console/network ring buffer 500) ------------------

interface SeqEntry { seq: number }

class Ring<T extends SeqEntry> {
  private items: T[] = [];
  private next = 1;
  constructor(private readonly cap: number) {}
  push(value: Omit<T, "seq">): T {
    const entry = { ...value, seq: this.next++ } as T;
    this.items.push(entry);
    if (this.items.length > this.cap) this.items.splice(0, this.items.length - this.cap);
    return entry;
  }
  since(n: number): T[] {
    const from = Number.isFinite(n) ? Math.max(0, n) : 0;
    return this.items.filter((e) => e.seq > from);
  }
  clear(): void { this.items = []; }
  get lastSeq(): number { return this.items.length ? this.items[this.items.length - 1].seq : 0; }
}

interface ConsoleEntry extends SeqEntry {
  seq: number; type: string; text: string; url: string; line: number; column: number; timestamp: number;
}
interface NetworkEntry extends SeqEntry {
  seq: number; requestId: string; phase: "request" | "response"; method: string; url: string;
  status: number; statusText: string; mimeType: string; resourceType: string; timestamp: number;
}

interface TabState {
  wc: WebContents;
  attached: boolean;
  crashed: boolean;
  console: Ring<ConsoleEntry>;
  network: Ring<NetworkEntry>;
  messageHandler?: (...args: any[]) => void;
  crashHandler?: (...args: any[]) => void;
}

// --- read-only view of BrowserTabs -----------------------------------------

interface TabsReadView {
  views: Map<string, WebContentsView>;
  visible: Set<string>;
}
/**
 * Read BrowserTabs' private collections without editing or mutating them.
 * TypeScript `private` is compile-time only; at runtime these fields exist.
 * We only read them; every mutation goes through BrowserTabs' public methods.
 */
function readView(tabs: BrowserTabs): TabsReadView {
  return tabs as unknown as TabsReadView;
}

// --- URL barrier ------------------------------------------------------------

/** Only http:, https: and about:blank may reach CDP. */
export function assertSafeURL(raw: string): string {
  const trimmed = (raw ?? "").trim();
  const lower = trimmed.toLowerCase();
  if (lower === "about:blank") return trimmed;
  if (lower.startsWith("http://") || lower.startsWith("https://")) {
    try {
      const u = new URL(trimmed);
      if ((u.protocol === "http:" || u.protocol === "https:") && u.hostname) return trimmed;
    } catch {
      // malformed absolute URL: fall through to the refusal
    }
  }
  throw new BrowserOpError(
    "navigation_blocked",
    "refusing unsafe or invalid URL; only http:, https: and about:blank are allowed",
  );
}

// --- registration -----------------------------------------------------------

export interface BrowserBridgeOptions {
  /** Directory for local screenshots. Defaults to a temp dir under os.tmpdir(). */
  screenshotDir?: string;
  /** Notified when a tab's renderer crashes. */
  onCrash?: (tabId: string) => void;
}

/**
 * Register all 12 browser ops on the T-04 bridge. Returns a disposer that
 * unregisters handlers and detaches every debugger this layer attached.
 *
 * Integration (in desktop main, after connectDesktopBridge and BrowserTabs):
 *
 *   registerBrowserOps(bridge, tabs, { screenshotDir: path.join(dataDir, "browser-shots") });
 */
export function registerBrowserOps(
  bridge: DesktopBridge,
  tabs: BrowserTabs,
  opts: BrowserBridgeOptions = {},
): () => void {
  const tabsState = new Map<string, TabState>();
  let activeTabId: string | null = null;
  const defaultShotDir = opts.screenshotDir || path.join(os.tmpdir(), "virusai-browser-shots");

  function stateFor(id: string, wc: WebContents): TabState {
    let st = tabsState.get(id);
    if (!st) {
      st = {
        wc, attached: false, crashed: false,
        console: new Ring<ConsoleEntry>(500),
        network: new Ring<NetworkEntry>(500),
      };
      tabsState.set(id, st);
    }
    return st;
  }

  function detachState(id: string): void {
    const st = tabsState.get(id);
    if (!st) return;
    try {
      const wc = st.wc;
      if (wc && !wc.isDestroyed()) {
        const dbg = wc.debugger;
        if (st.messageHandler) dbg.removeListener("message", st.messageHandler);
        if (st.crashHandler) wc.removeListener("render-process-gone", st.crashHandler);
        if (st.attached) dbg.detach();
      }
    } catch {
      // best effort: the tab may already be gone
    }
    tabsState.delete(id);
  }

  function resolveTab(requested?: string): { id: string; wc: WebContents } {
    const view = readView(tabs);
    let id = requested || activeTabId;
    if (!id || !view.views.has(id)) {
      const vis = [...view.visible];
      id = vis.length ? vis[vis.length - 1] : [...view.views.keys()][0];
    }
    if (!id || !view.views.has(id)) {
      throw new BrowserOpError("no_active_tab", "no active browser tab");
    }
    const wc = view.views.get(id)!.webContents;
    if (!wc || wc.isDestroyed()) {
      throw new BrowserOpError("no_active_tab", "the active browser tab was closed");
    }
    return { id, wc };
  }

  function attach(id: string, wc: WebContents): { dbg: Electron.Debugger; st: TabState } {
    const st = stateFor(id, wc);
    if (st.crashed) throw new BrowserOpError("page_crashed", "the tab's renderer has crashed");
    const dbg = wc.debugger;
    if (!st.attached) {
      try {
        dbg.attach("1.3");
      } catch (e) {
        const msg = e instanceof Error ? e.message : String(e);
        // Another party (e.g. devtools) may already own the attach with a
        // compatible protocol; CDP events still reach our message listener.
        if (!/already attached/i.test(msg)) {
          throw new BrowserOpError("debugger_detached", "debugger attach failed: " + msg);
        }
      }
      st.attached = true;

      st.messageHandler = (...args: any[]) => {
        const method: string = args[1];
        const params: any = args[2];
        if (method === "Runtime.consoleAPICalled") {
          const frame = params?.stackTrace?.callFrames?.[0] ?? {};
          const parts = Array.isArray(params?.args)
            ? params.args.map((a: any) => (a && (a.value ?? a.description)) ?? a).map(String)
            : [];
          st.console.push({
            type: String(params?.type ?? "log"),
            text: parts.join(" "),
            url: String(frame.url ?? ""),
            line: Number(frame.lineNumber ?? 0) + 1,
            column: Number(frame.columnNumber ?? 0) + 1,
            timestamp: Number(params?.timestamp ?? Date.now()),
          });
        } else if (method === "Network.requestWillBeSent") {
          st.network.push({
            requestId: String(params?.requestId ?? ""),
            phase: "request",
            method: String(params?.request?.method ?? ""),
            url: String(params?.request?.url ?? ""),
            status: 0, statusText: "", mimeType: "", resourceType: String(params?.type ?? ""),
            timestamp: Number(params?.timestamp ?? Date.now()),
          });
        } else if (method === "Network.responseReceived") {
          const r = params?.response ?? {};
          st.network.push({
            requestId: String(params?.requestId ?? ""),
            phase: "response",
            method: "", url: String(r.url ?? ""),
            status: Number(r.status ?? 0), statusText: String(r.statusText ?? ""),
            mimeType: String(r.mimeType ?? ""), resourceType: String(params?.type ?? ""),
            timestamp: Number(params?.timestamp ?? Date.now()),
          });
        }
      };
      dbg.on("message", st.messageHandler);

      st.crashHandler = () => {
        st.crashed = true;
        opts.onCrash?.(id);
      };
      wc.on("render-process-gone", st.crashHandler);

      // Enable the domains we consume. Failures are non-fatal: the op that
      // needs a domain reports debugger_detached if it is truly unavailable.
      void dbg.sendCommand("Runtime.enable").catch(() => undefined);
      void dbg.sendCommand("Network.enable").catch(() => undefined);
      void dbg.sendCommand("Page.enable").catch(() => undefined);
    }
    return { dbg, st };
  }

  async function send<T = any>(dbg: Electron.Debugger, st: TabState, method: string, params?: any): Promise<T> {
    if (st.crashed) throw new BrowserOpError("page_crashed", "the tab's renderer has crashed");
    try {
      return (await dbg.sendCommand(method, params ?? {})) as T;
    } catch (e) {
      const msg = e instanceof Error ? e.message : String(e);
      if (/crash|target closed|destroyed/i.test(msg)) {
        st.crashed = true;
        throw new BrowserOpError("page_crashed", msg);
      }
      st.attached = false;
      throw new BrowserOpError("debugger_detached", `${method}: ${msg}`);
    }
  }

  // --- op implementations ---------------------------------------------------

  async function navigateOp(a: any): Promise<unknown> {
    const { id, wc } = resolveTab(typeof a.tab_id === "string" ? a.tab_id : undefined);
    const url = assertSafeURL(String(a.url ?? ""));
    const { dbg, st } = attach(id, wc);

    let mainFrameId = "";
    const loaded = new Promise<string>((resolve, reject) => {
      const timer = setTimeout(() => {
        cleanup();
        reject(new BrowserOpError("navigation_blocked", "timed out waiting for page load"));
      }, clamp(Number(a.timeout ?? 15000), 1000, 60000));
      const onMsg = (...args: any[]) => {
        const method: string = args[1];
        const params: any = args[2];
        if (method === "Page.frameNavigated" && params?.frame?.isMainFrame) {
          mainFrameId = String(params.frame.id ?? "");
          if (params.frame.url) final = String(params.frame.url);
        }
        if (method === "Page.frameStoppedLoading" &&
            (!mainFrameId || !params?.frameId || params.frameId === mainFrameId)) {
          cleanup();
          resolve(final);
        }
        if (method === "Inspector.targetCrashed") {
          st.crashed = true;
          cleanup();
          reject(new BrowserOpError("page_crashed", "renderer crashed during navigation"));
        }
      };
      let final = url;
      const cleanup = () => {
        clearTimeout(timer);
        dbg.removeListener("message", onMsg);
      };
      dbg.on("message", onMsg);
    });

    const nav = await send<any>(dbg, st, "Page.navigate", { url });
    if (nav && nav.errorText) {
      throw new BrowserOpError("navigation_blocked", String(nav.errorText));
    }
    const finalUrl = (await loaded) || wc.getURL() || url;
    const titleRes = await send<any>(dbg, st, "Runtime.evaluate", {
      expression: "document.title", returnByValue: true,
    });
    const title = titleRes?.result?.value != null ? String(titleRes.result.value) : wc.getTitle();
    activeTabId = id;
    return { url: finalUrl, title, tab_id: id };
  }

  async function clickOp(a: any): Promise<unknown> {
    const { id, wc } = resolveTab(typeof a.tab_id === "string" ? a.tab_id : undefined);
    const { dbg, st } = attach(id, wc);
    const selector = typeof a.selector === "string" ? a.selector : "";
    let x = Number(a.x ?? 0);
    let y = Number(a.y ?? 0);
    if (selector) {
      const expr = `(()=>{const e=document.querySelector(${JSON.stringify(selector)});` +
        `if(!e)return null;const r=e.getBoundingClientRect();` +
        `return {x:r.left+r.width/2,y:r.top+r.height/2};})()`;
      const r = await send<any>(dbg, st, "Runtime.evaluate", { expression: expr, returnByValue: true });
      const v = r?.result?.value;
      if (!v || typeof v.x !== "number" || typeof v.y !== "number") {
        throw new BrowserOpError("bad_request", "selector matched no element: " + selector);
      }
      x = v.x; y = v.y;
    }
    const button = ["left", "right", "middle"].includes(String(a.button)) ? String(a.button) : "left";
    const buttons = button === "left" ? 1 : button === "right" ? 2 : 4;
    const clickCount = clamp(Number(a.click_count ?? 1), 1, 5);
    const base = { x, y, button, buttons, clickCount };
    await send(dbg, st, "Input.dispatchMouseEvent", { type: "mouseMoved", x, y, button: "none", buttons: 0 });
    await send(dbg, st, "Input.dispatchMouseEvent", { type: "mousePressed", ...base });
    await send(dbg, st, "Input.dispatchMouseEvent", { type: "mouseReleased", ...base });
    activeTabId = id;
    return { clicked: true, x, y, selector: selector || undefined, tab_id: id };
  }

  async function typeOp(a: any): Promise<unknown> {
    const text = typeof a.text === "string" ? a.text : "";
    if (!text) throw new BrowserOpError("bad_request", "text is required");
    const { id, wc } = resolveTab(typeof a.tab_id === "string" ? a.tab_id : undefined);
    const { dbg, st } = attach(id, wc);
    if (a.clear) {
      const ctrlA = {
        key: "a", code: "KeyA", modifiers: 2,
        windowsVirtualKeyCode: 65, nativeVirtualKeyCode: 65,
      };
      await send(dbg, st, "Input.dispatchKeyEvent", { type: "keyDown", ...ctrlA });
      await send(dbg, st, "Input.dispatchKeyEvent", { type: "keyUp", ...ctrlA });
    }
    // Input.insertText is one CDP call, not a per-key simulation.
    await send(dbg, st, "Input.insertText", { text });
    activeTabId = id;
    return { inserted: text.length, tab_id: id };
  }

  async function keyOp(a: any): Promise<unknown> {
    const raw = String(a.key ?? "");
    if (!raw) throw new BrowserOpError("bad_request", "key is required");
    const { id, wc } = resolveTab(typeof a.tab_id === "string" ? a.tab_id : undefined);
    const { dbg, st } = attach(id, wc);

    let modifiers = clamp(Number(a.modifiers ?? 0), 0, 15);
    let name = raw;
    if (raw.includes("+")) {
      const parts = raw.split("+").filter(Boolean);
      name = parts[parts.length - 1];
      for (const p of parts.slice(0, -1)) {
        const l = p.toLowerCase();
        if (l === "ctrl" || l === "control") modifiers |= 2;
        else if (l === "alt") modifiers |= 1;
        else if (l === "shift") modifiers |= 8;
        else if (l === "meta" || l === "cmd") modifiers |= 4;
      }
    }
    const special: Record<string, { code: string; vk: number; text?: string }> = {
      Enter: { code: "Enter", vk: 13, text: "\r" },
      Tab: { code: "Tab", vk: 9 },
      Escape: { code: "Escape", vk: 27 },
      Esc: { code: "Escape", vk: 27 },
      Backspace: { code: "Backspace", vk: 8 },
      Delete: { code: "Delete", vk: 46 },
      ArrowDown: { code: "ArrowDown", vk: 40 },
      ArrowUp: { code: "ArrowUp", vk: 38 },
      ArrowLeft: { code: "ArrowLeft", vk: 37 },
      ArrowRight: { code: "ArrowRight", vk: 39 },
      Home: { code: "Home", vk: 36 },
      End: { code: "End", vk: 35 },
    };
    const def = special[name] ?? {
      code: String(a.code ?? (name.length === 1 ? "Key" + name.toUpperCase() : name)),
      vk: name.length === 1 ? name.toUpperCase().charCodeAt(0) : clamp(Number(a.key_code ?? 0), 0, 255),
    };
    const vk = clamp(Number(a.key_code ?? def.vk), 0, 255);
    const text = typeof a.text === "string" ? a.text : def.text;
    const base: Record<string, unknown> = {
      key: name, code: def.code, modifiers,
      windowsVirtualKeyCode: vk, nativeVirtualKeyCode: vk,
    };
    if (text != null) base.text = text;
    await send(dbg, st, "Input.dispatchKeyEvent", { type: "keyDown", ...base });
    await send(dbg, st, "Input.dispatchKeyEvent", { type: "keyUp", key: name, code: def.code, modifiers, windowsVirtualKeyCode: vk, nativeVirtualKeyCode: vk });
    activeTabId = id;
    return { key: name, tab_id: id };
  }

  async function scrollOp(a: any): Promise<unknown> {
    const { id, wc } = resolveTab(typeof a.tab_id === "string" ? a.tab_id : undefined);
    const { dbg, st } = attach(id, wc);
    const x = Number(a.x ?? 0);
    const y = Number(a.y ?? 0);
    await send(dbg, st, "Input.dispatchMouseEvent", {
      type: "mouseWheel", x, y,
      deltaX: Number(a.delta_x ?? 0), deltaY: Number(a.delta_y ?? 0),
      button: "none", buttons: 0, pointerType: "mouse",
    });
    return { scrolled: true, tab_id: id };
  }

  async function waitOp(a: any): Promise<unknown> {
    const { id, wc } = resolveTab(typeof a.tab_id === "string" ? a.tab_id : undefined);
    const { dbg, st } = attach(id, wc);
    const timeout = clamp(Number(a.timeout ?? 10000), 0, 30000);
    const selector = typeof a.selector === "string" ? a.selector : "";
    if (!selector) {
      const ms = clamp(Number(a.ms ?? 500), 0, 30000);
      await delay(Math.min(ms, timeout > 0 ? timeout : ms));
      return { waited_ms: ms, tab_id: id };
    }
    const start = Date.now();
    for (;;) {
      const r = await send<any>(dbg, st, "Runtime.evaluate", {
        expression: `!!document.querySelector(${JSON.stringify(selector)})`, returnByValue: true,
      });
      if (r?.result?.value === true) {
        return { selector, found: true, waited_ms: Date.now() - start, tab_id: id };
      }
      if (Date.now() - start >= timeout) {
        throw new BrowserOpError("bad_request", "timed out waiting for selector: " + selector);
      }
      await delay(Math.min(100, Math.max(1, timeout - (Date.now() - start))));
    }
  }

  async function domOp(a: any): Promise<unknown> {
    const { id, wc } = resolveTab(typeof a.tab_id === "string" ? a.tab_id : undefined);
    const { dbg, st } = attach(id, wc);
    const max = clamp(Number(a.max_chars ?? 65536), 1, 200000);
    const selector = typeof a.selector === "string" ? a.selector : "";
    const target = selector
      ? `document.querySelector(${JSON.stringify(selector)})`
      : "document.body";
    const expr = `(()=>{const e=${target};if(!e)return null;const s=e.outerHTML||"";` +
      `return {html:s.length>${max}?s.slice(0,${max}):s,truncated:s.length>${max},total:s.length};})()`;
    const r = await send<any>(dbg, st, "Runtime.evaluate", { expression: expr, returnByValue: true });
    const value = r?.result?.value;
    if (!value) throw new BrowserOpError("bad_request", "selector matched no element: " + selector);
    return { ...value, tab_id: id };
  }

  async function textOp(a: any): Promise<unknown> {
    const { id, wc } = resolveTab(typeof a.tab_id === "string" ? a.tab_id : undefined);
    const { dbg, st } = attach(id, wc);
    const max = clamp(Number(a.max_chars ?? 65536), 1, 200000);
    const expr = `(()=>{const s=document.body?document.body.innerText:"";` +
      `return {text:s.length>${max}?s.slice(0,${max}):s,truncated:s.length>${max},total:s.length};})()`;
    const r = await send<any>(dbg, st, "Runtime.evaluate", { expression: expr, returnByValue: true });
    return { ...(r?.result?.value ?? { text: "", truncated: false, total: 0 }), tab_id: id };
  }

  async function consoleOp(a: any): Promise<unknown> {
    const { id, wc } = resolveTab(typeof a.tab_id === "string" ? a.tab_id : undefined);
    const { st } = attach(id, wc); // enables Runtime so the buffer starts filling
    const entries = st.console.since(Number(a.since ?? 0));
    const next = st.console.lastSeq;
    if (a.clear) st.console.clear();
    return { entries, next_seq: next, buffered: entries.length, tab_id: id };
  }

  async function networkOp(a: any): Promise<unknown> {
    const { id, wc } = resolveTab(typeof a.tab_id === "string" ? a.tab_id : undefined);
    const { st } = attach(id, wc); // enables Network so the buffer starts filling
    const entries = st.network.since(Number(a.since ?? 0));
    const next = st.network.lastSeq;
    if (a.clear) st.network.clear();
    return { entries, next_seq: next, buffered: entries.length, tab_id: id };
  }

  async function screenshotOp(a: any): Promise<unknown> {
    const { id, wc } = resolveTab(typeof a.tab_id === "string" ? a.tab_id : undefined);
    const { dbg, st } = attach(id, wc);
    const maxEdge = clamp(Number(a.max_edge ?? 1568), 320, 4000);
    let quality = clamp(Number(a.quality ?? 80), 1, 100);

    const metrics = await send<any>(dbg, st, "Page.getLayoutMetrics");
    const css = metrics?.cssContentSize ?? metrics?.contentSize ?? {};
    const w = Math.max(1, Math.floor(Number(css.width ?? 1280)));
    const h = Math.max(1, Math.floor(Number(css.height ?? 720)));
    const scale = Math.min(1, maxEdge / Math.max(w, h)); // downscale long edge
    const clip = { x: 0, y: 0, width: w, height: h, scale };

    let shot = await send<any>(dbg, st, "Page.captureScreenshot", {
      format: "jpeg", quality, captureBeyondViewport: false, fromSurface: true, clip,
    });
    let data = String(shot?.data ?? "");
    // Hard byte cap: if the base64 payload is too large, re-encode at lower
    // quality. The geometry is already downscaled above.
    const maxBytes = 1 << 20;
    if (Buffer.byteLength(data, "utf8") > maxBytes && quality > 40) {
      quality = Math.max(40, quality - 25);
      shot = await send<any>(dbg, st, "Page.captureScreenshot", {
        format: "jpeg", quality, captureBeyondViewport: false, fromSurface: true, clip,
      });
      data = String(shot?.data ?? "");
    }

    let filePath = "";
    if (data) {
      const dir = typeof a.screenshot_dir === "string" && a.screenshot_dir ? a.screenshot_dir : defaultShotDir;
      fs.mkdirSync(dir, { recursive: true });
      const safeId = id.replace(/[^a-zA-Z0-9_-]/g, "_");
      filePath = path.join(dir, `shot-${Date.now()}-${safeId}.jpg`);
      fs.writeFileSync(filePath, Buffer.from(data, "base64"));
    }
    const result: Record<string, unknown> = {
      path: filePath,
      format: "jpeg",
      quality,
      width: Math.max(1, Math.round(w * scale)),
      height: Math.max(1, Math.round(h * scale)),
      bytes: Math.floor((data.length * 3) / 4),
      tab_id: id,
    };
    if (a.include_data) result.data = data; // opt-in: keeps base64 out of the model by default
    return result;
  }

  async function tabsOp(a: any): Promise<unknown> {
    const action = String(a.action ?? "").toLowerCase();
    const view = readView(tabs);
    if (action === "list") {
      const out: Array<Record<string, unknown>> = [];
      for (const [tid, v] of view.views) {
        if (!v.webContents.isDestroyed()) {
          out.push({ id: tid, url: v.webContents.getURL(), title: v.webContents.getTitle(), active: tid === activeTabId });
        }
      }
      if (!activeTabId && out.length) activeTabId = String(out[out.length - 1].id);
      return { tabs: out, active: activeTabId ?? out[out.length - 1]?.id ?? null };
    }
    if (action === "create") {
      const url = a.url ? assertSafeURL(String(a.url)) : "about:blank";
      const id = typeof a.tab_id === "string" && a.tab_id ? a.tab_id : crypto.randomUUID();
      if (view.views.has(id)) throw new BrowserOpError("bad_request", "tab already exists: " + id);
      const bounds: Bounds = { x: 0, y: 0, width: 1280, height: 720, ...(a.bounds ?? {}) };
      tabs.create(id, bounds, url);
      activeTabId = id;
      return { id, url, active: true };
    }
    if (action === "close") {
      const id = String(a.tab_id ?? "");
      if (!id || !view.views.has(id)) throw new BrowserOpError("unknown_tab", "no such tab: " + id);
      detachState(id);
      tabs.destroy(id);
      if (activeTabId === id) activeTabId = null;
      return { closed: id };
    }
    if (action === "select") {
      const id = String(a.tab_id ?? "");
      if (!id || !view.views.has(id)) throw new BrowserOpError("unknown_tab", "no such tab: " + id);
      for (const tid of view.views.keys()) tabs.setVisible(tid, tid === id);
      activeTabId = id;
      return { selected: id };
    }
    throw new BrowserOpError("bad_request", "action must be list, create, close or select");
  }

  // --- wrap + register ------------------------------------------------------

  const ops: Record<string, (a: any) => Promise<unknown>> = {
    navigate: navigateOp, click: clickOp, type: typeOp, key: keyOp,
    scroll: scrollOp, wait: waitOp, dom: domOp, text: textOp,
    console: consoleOp, network: networkOp, screenshot: screenshotOp, tabs: tabsOp,
  };

  const wrap = (fn: (a: any) => Promise<unknown>): OpHandler =>
    async (req: BridgeRequest): Promise<BridgeResponse> => {
      if (!bridge.connected) {
        return fail(req.id, "desktop_unavailable", "desktop runtime is not connected");
      }
      try {
        const args = (req.args && typeof req.args === "object" ? req.args : {}) as Record<string, unknown>;
        return ok(req.id, await fn(args));
      } catch (e) {
        if (e instanceof BrowserOpError) return fail(req.id, e.code, e.message);
        return fail(req.id, "op_failed", e instanceof Error ? e.message : String(e));
      }
    };

  const unregisters: Array<() => void> = [];
  for (const op of BROWSER_OPS) {
    unregisters.push(bridge.registerOpHandler(op, wrap(ops[op])));
  }

  return () => {
    for (const u of unregisters) u();
    for (const id of [...tabsState.keys()]) detachState(id);
  };
}

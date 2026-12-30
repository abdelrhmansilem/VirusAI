import { BrowserWindow, WebContentsView, session } from "electron";
import fs from "node:fs";
import path from "node:path";
import { BROWSER_PARTITION, certRejectForUrl } from "./certpin";
import { proxyRules, setProxyAttribution } from "./proxy-auth";

export interface Bounds {
  x: number;
  y: number;
  width: number;
  height: number;
}

/**
 * One Chromium view per browser tab.
 *
 * This is the reason the shell is Electron and not a web page: an iframe cannot
 * load an arbitrary target (X-Frame-Options), and a header-stripping reverse
 * proxy changes the traffic we are trying to observe. A WebContentsView is a
 * real browser context, so its requests are exactly what an operator's browser
 * would send, and `session.setProxy` can point all of them at the recording
 * proxy inside the engine.
 */
export class BrowserTabs {
  private views = new Map<string, WebContentsView>();
  private visible = new Set<string>();
  private proxyOn = false;

  constructor(private readonly win: BrowserWindow) {}

  private ses() {
    return session.fromPartition(BROWSER_PARTITION);
  }

  async setProxy(enabled: boolean, proxyPort: number, taskId?: string): Promise<void> {
    this.proxyOn = enabled;
    const ses = this.ses();
    if (enabled) {
      const attribution = taskId?.trim() ?? "";
      if (!attribution) {
        this.proxyOn = false;
        setProxyAttribution({ enabled: false, port: 0, taskId: "" });
        await ses.setProxy({ mode: "direct" });
        throw new Error("Browser proxy requires an explicitly selected task for scope attribution");
      }
      // The rule carries NO userinfo: Chromium rejects a proxy rule with
      // credentials outright and then blocks every request without contacting
      // the proxy at all (T003, measured). The marker reaches the proxy as
      // Proxy-Authorization instead, in answer to its 407 challenge, from the
      // app-wide login handler in index.ts - which is why the attribution is
      // recorded here before the session is pointed anywhere.
      setProxyAttribution({ enabled: true, port: proxyPort, taskId: attribution });
      await ses.setProxy({
        proxyRules: proxyRules(proxyPort),
        // Loopback targets are in scope as often as public ones; Chromium skips
        // them by default, which would silently record nothing.
        proxyBypassRules: "<-loopback>",
      });
    } else {
      setProxyAttribution({ enabled: false, port: 0, taskId: "" });
      await ses.setProxy({ mode: "direct" });
    }
    for (const view of this.views.values()) {
      view.webContents.reload();
    }
  }

  isProxied(): boolean {
    return this.proxyOn;
  }

  create(tabId: string, bounds: Bounds, url: string): void {
    if (this.views.has(tabId)) return;
    const view = new WebContentsView({
      webPreferences: {
        partition: BROWSER_PARTITION,
        sandbox: true,
        contextIsolation: true,
        nodeIntegration: false,
        // The pane exists to look at hostile pages. Devtools stay available
        // because reading a target's console is part of the job.
        devTools: true,
      },
    });
    this.views.set(tabId, view);
    this.win.contentView.addChildView(view);
    view.setBounds(bounds);
    this.visible.add(tabId);
    this.wire(tabId, view);
    const target = url && url.trim() ? url : "about:blank";
    void view.webContents.loadURL(target).catch(() => undefined);
  }

  private wire(tabId: string, view: WebContentsView): void {
    const send = (payload: Record<string, unknown>) => {
      if (this.win.isDestroyed()) return;
      this.win.webContents.send("browser:event", { tabId, ...payload });
    };
    const wc = view.webContents;
    wc.on("did-start-loading", () => send({ type: "loading", loading: true }));
    wc.on("did-stop-loading", () => send({ type: "loading", loading: false }));
    wc.on("did-navigate", (_e, url) => send({ type: "navigate", url, canGoBack: wc.navigationHistory.canGoBack() }));
    wc.on("did-navigate-in-page", (_e, url) => send({ type: "navigate", url }));
    wc.on("page-title-updated", (_e, title) => send({ type: "title", title }));
    wc.on("did-fail-load", (_e, code, desc, url) => {
      // FR-015: surface the certpin reason code instead of a bare ERR_FAILED.
      // Only a recent pin rejection for this host qualifies; other -2 causes
      // (offline, DNS) keep the plain Chromium description.
      let detail = desc;
      if (code === -2 && url) {
        const reason = certRejectForUrl(url);
        if (reason) detail = `${desc} (cert-reject: ${reason.reason})`;
      }
      send({ type: "error", code, desc: detail, url });
    });
    wc.on("render-process-gone", (_e, details) => send({ type: "gone", reason: details.reason }));
    // New windows open in the same tab: a popup would escape the pane's bounds
    // and, worse, the visible area the operator is watching.
    // Dangerous schemes (file:, javascript:) are strictly denied.
    wc.setWindowOpenHandler(({ url }) => {
      const lower = url.trim().toLowerCase();
      if (!lower.startsWith("http://") && !lower.startsWith("https://") && lower !== "about:blank") {
        return { action: "deny" };
      }
      void wc.loadURL(url).catch(() => undefined);
      return { action: "deny" };
    });
  }

  setBounds(tabId: string, bounds: Bounds): void {
    const view = this.views.get(tabId);
    if (!view) return;
    view.setBounds({
      x: Math.max(0, Math.round(bounds.x)),
      y: Math.max(0, Math.round(bounds.y)),
      width: Math.max(0, Math.round(bounds.width)),
      height: Math.max(0, Math.round(bounds.height)),
    });
  }

  setVisible(tabId: string, visible: boolean): void {
    const view = this.views.get(tabId);
    if (!view) return;
    if (visible) {
      this.win.contentView.addChildView(view);
      this.visible.add(tabId);
    } else {
      this.win.contentView.removeChildView(view);
      this.visible.delete(tabId);
    }
  }

  navigate(tabId: string, url: string): void {
    const view = this.views.get(tabId);
    if (!view) return;
    const trimmed = (url || "").trim();
    const lower = trimmed.toLowerCase();
    if (lower.startsWith("file:") || lower.startsWith("javascript:") || lower.startsWith("vbscript:")) {
      console.warn(`[browser] blocked unsafe scheme navigation: ${trimmed}`);
      return;
    }
    const target = /^[a-z]+:\/\//i.test(trimmed) ? trimmed : `https://${trimmed}`;
    void view.webContents.loadURL(target).catch(() => undefined);
  }

  back(tabId: string): void {
    const wc = this.views.get(tabId)?.webContents;
    if (wc?.navigationHistory.canGoBack()) wc.navigationHistory.goBack();
  }

  forward(tabId: string): void {
    const wc = this.views.get(tabId)?.webContents;
    if (wc?.navigationHistory.canGoForward()) wc.navigationHistory.goForward();
  }

  reload(tabId: string): void {
    this.views.get(tabId)?.webContents.reload();
  }

  openDevTools(tabId: string): void {
    this.views.get(tabId)?.webContents.openDevTools({ mode: "detach" });
  }

  async screenshot(tabId: string, outDir: string): Promise<string> {
    const view = this.views.get(tabId);
    if (!view) throw new Error("no such browser tab");
    const image = await view.webContents.capturePage();
    fs.mkdirSync(outDir, { recursive: true });
    const stamp = new Date().toISOString().replace(/[:.]/g, "-");
    const file = path.join(outDir, `shot-${stamp}.png`);
    fs.writeFileSync(file, image.toPNG());
    return file;
  }

  destroy(tabId: string): void {
    const view = this.views.get(tabId);
    if (!view) return;
    try {
      this.win.contentView.removeChildView(view);
    } catch {
      // already detached
    }
    view.webContents.close();
    this.views.delete(tabId);
    this.visible.delete(tabId);
  }

  destroyAll(): void {
    for (const id of [...this.views.keys()]) this.destroy(id);
  }
}

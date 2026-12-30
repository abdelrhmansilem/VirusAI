"use client";

import * as React from "react";

import { ArrowLeft, ArrowRight, Camera, Code2, Globe, Loader2, RotateCw, ShieldCheck, ShieldOff } from "lucide-react";

import { proxyApi } from "@/lib/api/proxy";
import { trafficApi } from "@/lib/api/traffic";
import { auth } from "@/lib/auth";
import { type BrowserEvent, bridge } from "@/lib/virusai";

interface Props {
  tabId: string;
  active: boolean;
  initialUrl: string;
  visible?: boolean;
  onUrlChange?: (url: string) => void;
}

// 0.1.0-beta shipped this pane disabled (owner call, 2026-11-21) because it had
// no working proxy: the session was pointed at a rule carrying userinfo, which
// Chromium rejects outright, so every request died before the proxy and nothing
// was recorded. 0.2.0-beta fixes the attribution (proxy challenges, the desktop
// answers with the pace marker - see desktop/src/main/proxy-auth.ts) and ships
// the pane as an advertised feature. Kept as a flag so a build can still turn
// the pane off without reverting the work.
const BROWSER_PANE_DISABLED = false;

/**
 * Hosts an embedded browser pane.
 *
 * In Desktop mode (Electron):
 * - Positions a sandboxed WebContentsView over the placeholder rect so pages render
 *   natively without X-Frame-Options or CSP framing issues, routed through the
 *   engine's recording proxy (the port the engine actually bound, never a literal).
 *
 * In Web mode (Browser):
 * - Renders an interactive, sandboxed web iframe with address bar, back/forward history,
 *   reload controls, and direct fallback options when framing is denied by target CSP.
 */
export function BrowserPane({ tabId, active, initialUrl, visible = true, onUrlChange }: Props) {
  const desktopApi = bridge();
  const hostRef = React.useRef<HTMLDivElement | null>(null);
  const iframeRef = React.useRef<HTMLIFrameElement | null>(null);
  const createdRef = React.useRef(false);

  const startUrl = initialUrl && initialUrl !== "about:blank" ? initialUrl : "";
  const [address, setAddress] = React.useState(startUrl);
  const [url, setUrl] = React.useState(startUrl);
  const [loading, setLoading] = React.useState(false);
  const [title, setTitle] = React.useState("");
  const [proxied, setProxied] = React.useState(false);
  const [error, setError] = React.useState("");
  const [shot, setShot] = React.useState("");

  // The recording proxy address the engine actually bound (P1-1): the desktop
  // setProxy call and the status labels use it instead of a hardcoded port,
  // which breaks whenever the engine fell back to another port.
  const [proxyAddr, setProxyAddr] = React.useState("");
  const [proxyTaskID, setProxyTaskID] = React.useState("");
  // Once the operator presses the shield, their choice wins over the default.
  const [proxyTouched, setProxyTouched] = React.useState(false);
  React.useEffect(() => {
    let on = true;
    trafficApi
      .traffic(0, 1)
      .then((r) => {
        if (on && r.proxy) setProxyAddr(r.proxy);
      })
      .catch(() => {});
    return () => {
      on = false;
    };
  }, []);
  // Proxy Workbench can change the attribution task at any time; poll while the
  // pane is visible so enabling capture uses the task the operator selected.
  // A cleared attribution (task_exists: false) must clear the local id too,
  // otherwise the pane keeps naming a task the engine no longer attributes to.
  React.useEffect(() => {
    let on = true;
    const sync = () => {
      if (typeof document !== "undefined" && document.hidden) return;
      proxyApi
        .proxyAttribution()
        .then((result) => {
          if (on) setProxyTaskID(result.task_exists ? result.task_id : "");
        })
        .catch(() => {});
    };
    sync();
    const interval = window.setInterval(sync, 2000);
    return () => {
      on = false;
      window.clearInterval(interval);
    };
  }, []);
  const proxyPort = Number(proxyAddr.split(":").pop()) || 8791;

  // Attribution is the consent boundary: once the operator has told the pane
  // which task it works for, recording into that task is what they asked for,
  // so the pane opens PROXIED instead of recording nothing (the 0.1.0 shape of
  // the same complaint). Their own toggle wins from the first press, and
  // clearing the attribution drops back to DIRECT rather than recording into a
  // task that no longer exists.
  React.useEffect(() => {
    if (!desktopApi?.isDesktop || proxyTouched) return;
    if (proxyTaskID) {
      if (proxied) return;
      setProxied(true);
      void desktopApi.browser.setProxy(true, proxyPort, proxyTaskID).catch((err) => {
        setProxied(false);
        setError(String(err));
      });
      return;
    }
    if (proxied) {
      setProxied(false);
      void desktopApi.browser.setProxy(false, proxyPort).catch(() => undefined);
    }
  }, [desktopApi, proxyTouched, proxyTaskID, proxied, proxyPort]);

  // Web mode navigation history stack
  const [webHistory, setWebHistory] = React.useState<string[]>(startUrl ? [startUrl] : []);
  const [historyIndex, setHistoryIndex] = React.useState(0);

  const isDesktopMode = Boolean(desktopApi?.isDesktop);

  // Sync with child iframe postMessage navigation & title updates
  React.useEffect(() => {
    if (isDesktopMode) return;
    const handleMsg = (e: MessageEvent) => {
      // The proxied document is CSP-sandboxed (P0-2), so it posts from an
      // opaque origin, reported as "null". Accept that plus our own origin;
      // anything else is not a VirusAI browser pane message.
      if (e.origin !== "null" && e.origin !== window.location.origin) return;
      if (!e.data || typeof e.data !== "object") return;
      if (e.data.type === "virusai-browser-navigate" && e.data.url) {
        let clean = String(e.data.url);
        try {
          const u = new URL(clean, window.location.origin);
          if (u.pathname.includes("/api/browser/proxy-view") && u.searchParams.get("url")) {
            clean = u.searchParams.get("url")!;
          }
        } catch {}
        setUrl(clean);
        setAddress(clean);
        onUrlChange?.(clean);
      }
      if (e.data.type === "virusai-browser-title" && e.data.title) {
        setTitle(e.data.title);
      }
    };
    window.addEventListener("message", handleMsg);
    return () => window.removeEventListener("message", handleMsg);
  }, [isDesktopMode, onUrlChange]);

  const bounds = React.useCallback(() => {
    const host = hostRef.current;
    if (!host) return null;
    const rect = host.getBoundingClientRect();
    return {
      x: Math.round(rect.left),
      y: Math.round(rect.top),
      width: Math.round(rect.width),
      height: Math.round(rect.height),
    };
  }, []);

  // Desktop mode: position native WebContentsView over placeholder
  React.useEffect(() => {
    if (!desktopApi || !isDesktopMode) return;
    const host = hostRef.current;
    if (!host || createdRef.current) return;

    const push = () => {
      const rect = bounds();
      if (!rect || rect.width < 2 || rect.height < 2) return;
      if (!createdRef.current) {
        createdRef.current = true;
        void desktopApi.browser.create(tabId, rect, startUrl).then(() => {
          if (!active) void desktopApi.browser.setVisible(tabId, false);
        });
      } else {
        void desktopApi.browser.setBounds(tabId, rect);
      }
    };

    push();
    const observer = new ResizeObserver(push);
    observer.observe(host);
    window.addEventListener("resize", push);

    return () => {
      observer.disconnect();
      window.removeEventListener("resize", push);
      createdRef.current = false;
      void desktopApi.browser.destroy(tabId);
    };
  }, [desktopApi, isDesktopMode, tabId, startUrl, active, bounds]);

  React.useEffect(() => {
    if (!desktopApi || !isDesktopMode) return;
    void desktopApi.browser.setVisible(tabId, active && visible);
  }, [desktopApi, isDesktopMode, tabId, active, visible]);

  React.useEffect(() => {
    if (!desktopApi || !isDesktopMode) return;
    void desktopApi.browser.isProxied().then(setProxied);
    const off = desktopApi.browser.onEvent((event: BrowserEvent) => {
      if (event.tabId !== tabId) return;
      if (event.type === "loading") setLoading(Boolean(event.loading));
      if (event.type === "navigate" && event.url) {
        setUrl(event.url);
        setAddress(event.url);
        onUrlChange?.(event.url);
      }
      if (event.type === "title" && event.title) setTitle(event.title);
      if (event.type === "error") setError(`${event.desc ?? "load failed"} (${event.code ?? "-"})`);
      if (event.type === "gone") setError(`renderer gone: ${event.reason ?? "unknown"}`);
    });
    return off;
  }, [desktopApi, isDesktopMode, tabId, onUrlChange]);

  const getProxyUrl = React.useCallback((targetUrl: string, useProxy: boolean) => {
    if (!targetUrl || targetUrl === "about:blank") {
      return `/api/browser/proxy-view`;
    }
    if (targetUrl.startsWith("/api/")) {
      return targetUrl;
    }
    return `/api/browser/proxy-view?url=${encodeURIComponent(targetUrl)}${useProxy ? "&proxied=1" : ""}`;
  }, []);

  const go = (targetInput: string) => {
    let target = targetInput.trim();
    if (!target) return;
    if (!/^https?:\/\//i.test(target)) {
      target = `https://${target}`;
    }
    setError("");
    setUrl(target);
    setAddress(target);
    onUrlChange?.(target);

    if (isDesktopMode && desktopApi) {
      void desktopApi.browser.navigate(tabId, target);
    } else {
      setWebHistory((prev) => [...prev.slice(0, historyIndex + 1), target]);
      setHistoryIndex((prev) => prev + 1);
      setLoading(true);
      if (iframeRef.current) {
        iframeRef.current.src = getProxyUrl(target, proxied);
      }
    }
  };

  const handleBack = () => {
    if (isDesktopMode && desktopApi) {
      void desktopApi.browser.back(tabId);
    } else if (historyIndex > 0) {
      const prevUrl = webHistory[historyIndex - 1];
      setHistoryIndex((idx) => idx - 1);
      setUrl(prevUrl);
      setAddress(prevUrl);
      onUrlChange?.(prevUrl);
    }
  };

  const handleForward = () => {
    if (isDesktopMode && desktopApi) {
      void desktopApi.browser.forward(tabId);
    } else if (historyIndex < webHistory.length - 1) {
      const nextUrl = webHistory[historyIndex + 1];
      setHistoryIndex((idx) => idx + 1);
      setUrl(nextUrl);
      setAddress(nextUrl);
      onUrlChange?.(nextUrl);
    }
  };

  const handleReload = () => {
    if (isDesktopMode && desktopApi) {
      void desktopApi.browser.reload(tabId);
    } else if (iframeRef.current) {
      setLoading(true);
      iframeRef.current.src = getProxyUrl(url, proxied);
    }
  };

  // Only a build that deliberately turns the pane off reaches this panel; the
  // 0.2.0-beta default is the working pane below.
  if (BROWSER_PANE_DISABLED) {
    return (
      <div className="flex h-full min-h-0 flex-col items-center justify-center bg-[#0b0d10] px-6 text-center">
        <Globe className="mb-4 h-10 w-10 text-muted-foreground/50" />
        <p className="font-mono text-sm font-semibold tracking-widest text-foreground">SECURITY BROWSER</p>
        <p className="mt-2 max-w-md text-xs leading-relaxed text-muted-foreground">
          The instrumented browser is turned off in this build. The engine&apos;s recording proxy, capture and scope
          gate remain available for the supported workflows.
        </p>
        <p className="mt-4 rounded border border-amber-500/40 bg-amber-500/10 px-2 py-0.5 font-mono text-[10px] text-amber-200">
          DISABLED IN THIS BUILD
        </p>
      </div>
    );
  }

  return (
    <div className="flex h-full min-h-0 flex-col bg-[#0b0d10]">
      {/* Browser Controls Header */}
      <div className="flex items-center gap-1 border-b border-border/60 bg-card px-2 py-1.5 text-xs">
        <button
          type="button"
          title="Back"
          className="rounded p-1 text-muted-foreground hover:text-foreground hover:bg-muted disabled:opacity-30 transition-colors"
          disabled={!isDesktopMode && historyIndex <= 0}
          onClick={handleBack}
        >
          <ArrowLeft className="h-3.5 w-3.5" />
        </button>
        <button
          type="button"
          title="Forward"
          className="rounded p-1 text-muted-foreground hover:text-foreground hover:bg-muted disabled:opacity-30 transition-colors"
          disabled={!isDesktopMode && historyIndex >= webHistory.length - 1}
          onClick={handleForward}
        >
          <ArrowRight className="h-3.5 w-3.5" />
        </button>
        <button
          type="button"
          title="Reload"
          className="rounded p-1 text-muted-foreground hover:text-foreground hover:bg-muted transition-colors"
          onClick={handleReload}
        >
          <RotateCw className={`h-3.5 w-3.5 ${loading ? "animate-spin" : ""}`} />
        </button>

        <form
          className="flex min-w-0 flex-1 items-center gap-1.5"
          onSubmit={(event) => {
            event.preventDefault();
            go(address);
          }}
        >
          <input
            value={address}
            onChange={(event) => setAddress(event.target.value)}
            spellCheck={false}
            placeholder="https://example.com or domain.com"
            className="min-w-0 flex-1 rounded border border-border bg-background px-2.5 py-1 font-mono text-[11px] text-foreground outline-none transition-colors focus:border-[#C8102E] focus:ring-1 focus:ring-[#C8102E]/50"
          />
          <button
            type="submit"
            title="Navigate to address (Enter)"
            className="flex items-center gap-1 rounded bg-[#C8102E] px-2.5 py-1 font-mono text-[11px] font-semibold text-white hover:bg-[#a00d24] transition-colors shadow-xs shrink-0"
          >
            <span>Go</span>
            <ArrowRight className="h-3 w-3" />
          </button>
        </form>

        <button
          type="button"
          title={
            proxied
              ? `Traffic is recorded on ${proxyAddr || "127.0.0.1:8791"} (click to toggle)`
              : "Traffic is NOT recorded (click to proxy)"
          }
          className={`flex items-center gap-1.5 rounded border px-2 py-0.5 font-mono text-[10px] transition-all ${
            proxied
              ? "border-[#C8102E]/60 bg-[#C8102E]/15 text-[#ff667a] shadow-[0_0_8px_rgba(200,16,46,0.25)]"
              : "border-border bg-muted/60 text-[#8A8D93]"
          }`}
          onClick={() => {
            const next = !proxied;
            setProxyTouched(true);
            setProxied(next);
            if (isDesktopMode && desktopApi) {
              if (!proxyTaskID) {
                setError("Select a proxy attribution task in Proxy Workbench before enabling browser capture.");
                setProxied(false);
                return;
              }
              void desktopApi.browser.setProxy(next, proxyPort, proxyTaskID).catch((err) => {
                setProxied(false);
                setError(String(err));
              });
            } else if (iframeRef.current && url) {
              setLoading(true);
              iframeRef.current.src = getProxyUrl(url, next);
            }
          }}
        >
          {proxied ? (
            <ShieldCheck className="h-3 w-3 text-[#C8102E]" />
          ) : (
            <ShieldOff className="h-3 w-3 text-[#8A8D93]" />
          )}
          {/* Visible without hovering, with the task named: nobody is recorded
              without seeing that they are, and into which task. */}
          <span>{proxied ? `PROXIED :${proxyPort}${proxyTaskID ? ` - task ${proxyTaskID}` : ""}` : "DIRECT"}</span>
        </button>

        <button
          type="button"
          title={`Open target in external browser tab (routed via proxy :${proxyPort})`}
          className="flex items-center gap-1 rounded bg-primary/10 border border-primary/30 px-2 py-0.5 text-[10px] font-mono text-primary hover:bg-primary/20 transition-colors"
          onClick={() => window.open(url, "_blank", "noopener,noreferrer")}
        >
          <Globe className="h-3 w-3" />
          <span className="hidden sm:inline">Launch Tab ↗</span>
        </button>

        {!isDesktopMode && (
          // FR-016: the iframe rewriter is not the same capability as the
          // desktop pane — label it honestly.
          <span
            title="Preview over the proxy rewriter: no POST bodies, WebSockets, or origin semantics. A test that needs them is a desktop-only test."
            className="rounded border border-amber-500/40 bg-amber-500/15 px-1.5 py-0.5 font-mono text-[10px] text-amber-200"
          >
            PREVIEW
          </span>
        )}

        {isDesktopMode && (
          <>
            <button
              type="button"
              title="Screenshot into evidence"
              className="rounded p-1 text-muted-foreground hover:text-foreground hover:bg-muted transition-colors"
              onClick={() =>
                void desktopApi?.browser?.screenshot(tabId).then((file) => {
                  setShot(file);
                  void desktopApi?.app?.reveal(file);
                })
              }
            >
              <Camera className="h-3.5 w-3.5" />
            </button>
            <button
              type="button"
              title="DevTools"
              className="rounded p-1 text-muted-foreground hover:text-foreground hover:bg-muted transition-colors"
              onClick={() => void desktopApi?.browser?.devtools(tabId)}
            >
              <Code2 className="h-3.5 w-3.5" />
            </button>
          </>
        )}
      </div>

      {(error || shot) && (
        <div className="flex items-center justify-between gap-2 border-b border-amber-500/20 bg-amber-500/10 px-2 py-0.5 text-[10px] text-amber-200">
          <span className="truncate">{error || `saved ${shot}`}</span>
          <button
            type="button"
            className="text-amber-300/80 hover:text-amber-200"
            onClick={() => {
              setError("");
              setShot("");
            }}
          >
            dismiss
          </button>
        </div>
      )}

      {/* Browser Viewport */}
      <div className="relative min-h-0 flex-1 bg-black">
        {isDesktopMode ? (
          // In Desktop mode, Electron positions its native WebContentsView over hostRef
          <div ref={hostRef} className="absolute inset-0" />
        ) : (
          // In Web mode, render sandboxed iframe backed by the VirusAI proxy view
          <div className="relative w-full h-full flex flex-col">
            <iframe
              ref={iframeRef}
              src={getProxyUrl(url, proxied)}
              title="VirusAI Preview (proxied web view)"
              sandbox="allow-scripts allow-forms allow-popups allow-modals"
              className="w-full h-full border-0 bg-white dark:bg-[#0B0B0C]"
              onLoad={() => setLoading(false)}
              onError={() => {
                setLoading(false);
                setError("Page failed to load. Use 'Launch Tab ↗' to browse in external tab.");
              }}
            />
          </div>
        )}

        {loading ? (
          <div className="pointer-events-none absolute right-3 top-3 rounded-md bg-black/80 px-2.5 py-1 text-xs text-white flex items-center gap-1.5 shadow-lg">
            <Loader2 className="h-3.5 w-3.5 animate-spin text-[#C8102E]" />
            <span>Loading target...</span>
          </div>
        ) : null}

        <div className="pointer-events-none absolute inset-x-0 bottom-0 truncate bg-black/80 px-2.5 py-0.5 font-mono text-[10px] text-zinc-400 border-t border-white/5 flex items-center justify-between">
          <span className="truncate">{title || url || "about:blank"}</span>
          <span className="text-zinc-500 text-[9px] shrink-0 ml-2">
            {isDesktopMode ? "Native Electron View" : "Preview"}
          </span>
        </div>
      </div>
    </div>
  );
}

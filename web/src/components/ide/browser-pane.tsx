"use client";

import * as React from "react";
import { ArrowLeft, ArrowRight, Camera, Code2, Globe, Loader2, RotateCw, ShieldCheck, ShieldOff } from "lucide-react";

import { bridge, type BrowserEvent } from "@/lib/virusai";

interface Props {
  tabId: string;
  active: boolean;
  initialUrl: string;
  visible?: boolean;
  onUrlChange?: (url: string) => void;
}

/**
 * Hosts a native Chromium view positioned over this placeholder.
 *
 * The renderer only reports geometry and intent; the actual page runs in a
 * sandboxed WebContentsView owned by the main process. That is what makes the
 * embedded browser a real browser (no X-Frame-Options problem) and lets every
 * request be routed through the recording proxy.
 */
export function BrowserPane({ tabId, active, initialUrl, visible = true, onUrlChange }: Props) {
  const api = bridge();
  const hostRef = React.useRef<HTMLDivElement | null>(null);
  const createdRef = React.useRef(false);
  const [address, setAddress] = React.useState(initialUrl);
  const [url, setUrl] = React.useState(initialUrl);
  const [loading, setLoading] = React.useState(false);
  const [title, setTitle] = React.useState("");
  const [proxied, setProxied] = React.useState(true);
  const [error, setError] = React.useState("");
  const [shot, setShot] = React.useState("");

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

  // create the native view once the placeholder has real geometry
  React.useEffect(() => {
    if (!api) return;
    const host = hostRef.current;
    if (!host || createdRef.current) return;

    const push = () => {
      const rect = bounds();
      if (!rect || rect.width < 2 || rect.height < 2) return;
      if (!createdRef.current) {
        createdRef.current = true;
        void api.browser.create(tabId, rect, initialUrl).then(() => {
          if (!active) void api.browser.setVisible(tabId, false);
        });
      } else {
        void api.browser.setBounds(tabId, rect);
      }
    };

    push();
    const observer = new ResizeObserver(push);
    observer.observe(host);
    window.addEventListener("resize", push);
    const timer = window.setInterval(push, 700); // catches split drags and tab re-fits

    return () => {
      observer.disconnect();
      window.removeEventListener("resize", push);
      window.clearInterval(timer);
      createdRef.current = false;
      void api.browser.destroy(tabId);
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [api, tabId]);

  React.useEffect(() => {
    if (!api) return;
    void api.browser.setVisible(tabId, active && visible);
  }, [api, tabId, active, visible]);

  React.useEffect(() => {
    if (!api) return;
    void api.browser.isProxied().then(setProxied);
    const off = api.browser.onEvent((event: BrowserEvent) => {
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
  }, [api, tabId]);

  if (!api) {
    return (
      <div className="flex h-full flex-col items-center justify-center gap-3 p-6 text-center">
        <Globe className="h-8 w-8 text-zinc-600" />
        <p className="max-w-sm text-xs text-zinc-500">
          Embedded browsing needs the desktop app. In browser mode, open the target in a normal tab — the recording
          proxy still captures it if you point the browser at 127.0.0.1.
        </p>
        <button
          type="button"
          className="rounded border border-white/15 px-3 py-1 text-xs text-zinc-200 hover:bg-white/10"
          onClick={() => window.open(initialUrl || "https://example.com", "_blank", "noopener")}
        >
          open in a tab
        </button>
      </div>
    );
  }

  const go = (value: string) => {
    const target = value.trim();
    if (!target) return;
    setError("");
    void api.browser.navigate(tabId, target);
  };

  return (
    <div className="flex h-full min-h-0 flex-col bg-[#0b0d10]">
      <div className="flex items-center gap-1 border-b border-white/10 px-2 py-1">
        <button
          type="button"
          title="Back"
          className="rounded p-1 text-zinc-400 hover:bg-white/10"
          onClick={() => void api.browser.back(tabId)}
        >
          <ArrowLeft className="h-3.5 w-3.5" />
        </button>
        <button
          type="button"
          title="Forward"
          className="rounded p-1 text-zinc-400 hover:bg-white/10"
          onClick={() => void api.browser.forward(tabId)}
        >
          <ArrowRight className="h-3.5 w-3.5" />
        </button>
        <button
          type="button"
          title="Reload"
          className="rounded p-1 text-zinc-400 hover:bg-white/10"
          onClick={() => void api.browser.reload(tabId)}
        >
          <RotateCw className={`h-3.5 w-3.5 ${loading ? "animate-spin" : ""}`} />
        </button>

        <form
          className="flex min-w-0 flex-1 items-center gap-1"
          onSubmit={(event) => {
            event.preventDefault();
            go(address);
          }}
        >
          <input
            value={address}
            onChange={(event) => setAddress(event.target.value)}
            spellCheck={false}
            placeholder="https://target"
            className="min-w-0 flex-1 rounded border border-white/10 bg-black/60 px-2.5 py-1 font-mono text-[11px] text-zinc-100 outline-none transition-colors focus:border-[#C8102E] focus:ring-1 focus:ring-[#C8102E]/50"
          />
        </form>

        <button
          type="button"
          title={proxied ? "Traffic is recorded on 127.0.0.1:8791 (click to bypass)" : "Traffic is NOT recorded (click to proxy)"}
          className={`flex items-center gap-1.5 rounded border px-2 py-0.5 font-mono text-[10px] transition-all ${
            proxied
              ? "border-[#C8102E]/60 bg-[#C8102E]/15 text-[#ff667a] shadow-[0_0_8px_rgba(200,16,46,0.25)]"
              : "border-white/10 bg-white/5 text-[#8A8D93]"
          }`}
          onClick={() => {
            const next = !proxied;
            setProxied(next);
            void api.browser.setProxy(next, 8791);
          }}
        >
          {proxied ? <ShieldCheck className="h-3 w-3 text-[#C8102E]" /> : <ShieldOff className="h-3 w-3 text-[#8A8D93]" />}
          {proxied ? "PROXIED" : "DIRECT"}
        </button>

        <button
          type="button"
          title="Screenshot into evidence"
          className="rounded p-1 text-zinc-400 hover:bg-white/10"
          onClick={() =>
            void api.browser.screenshot(tabId).then((file) => {
              setShot(file);
              void api.app.reveal(file);
            })
          }
        >
          <Camera className="h-3.5 w-3.5" />
        </button>
        <button
          type="button"
          title="DevTools"
          className="rounded p-1 text-zinc-400 hover:bg-white/10"
          onClick={() => void api.browser.devtools(tabId)}
        >
          <Code2 className="h-3.5 w-3.5" />
        </button>
      </div>

      {(error || shot) && (
        <div className="flex items-center justify-between gap-2 border-b border-amber-500/20 bg-amber-500/10 px-2 py-0.5 text-[10px] text-amber-200">
          <span className="truncate">{error || `saved ${shot}`}</span>
          <button type="button" className="text-amber-300/80 hover:text-amber-200" onClick={() => { setError(""); setShot(""); }}>
            dismiss
          </button>
        </div>
      )}

      <div className="relative min-h-0 flex-1">
        <div ref={hostRef} className="absolute inset-0" />
        {loading ? (
          <div className="pointer-events-none absolute right-2 top-2 rounded bg-black/70 p-1 text-indigo-300">
            <Loader2 className="h-3.5 w-3.5 animate-spin" />
          </div>
        ) : null}
        <div className="pointer-events-none absolute inset-x-0 bottom-0 truncate bg-black/60 px-2 py-0.5 text-[10px] text-zinc-400">
          {title || url || "about:blank"}
        </div>
      </div>
    </div>
  );
}

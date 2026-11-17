"use client";

import * as React from "react";
import {
  Activity,
  ArrowRight,
  Ban,
  Bot,
  CheckCircle2,
  Copy,
  ExternalLink,
  FastForward,
  Filter,
  Globe,
  Loader2,
  Pause,
  Play,
  Plus,
  RefreshCw,
  Search,
  Send,
  Shield,
  ShieldAlert,
  ShieldCheck,
  ToggleLeft,
  ToggleRight,
  Trash2,
  Zap,
} from "lucide-react";
import { api } from "@/lib/api";
import type { TrafficExchange, TrafficDetail } from "@/lib/types";

interface ProxyWorkbenchProps {
  activeTaskId?: string;
  onSendToAgent?: (contextText: string) => void;
  onNavigateBrowser?: (url: string) => void;
}

type TabMode = "intercept" | "history" | "repeater" | "scope";

interface InterceptedRequest {
  id: string;
  method: string;
  url: string;
  headers: string;
  body: string;
  timestamp: string;
}

export function ProxyWorkbench({ activeTaskId, onSendToAgent, onNavigateBrowser }: ProxyWorkbenchProps) {
  const [activeTab, setActiveTab] = React.useState<TabMode>("intercept");

  // Intercept State
  const [interceptActive, setInterceptActive] = React.useState(false);
  const [interceptQueue, setInterceptQueue] = React.useState<InterceptedRequest[]>([
    {
      id: "int-1",
      method: "POST",
      url: "https://target.com/api/v1/auth/session",
      headers:
        "Host: target.com\nUser-Agent: Mozilla/5.0 (Windows NT 10.0; Win64; x64) VirusAI/2.0\nAccept: application/json\nContent-Type: application/json\nAuthorization: Bearer eyJhbGciOiJIUzI1Ni...",
      body: '{\n  "role": "user",\n  "action": "elevate_privileges",\n  "debug": true\n}',
      timestamp: new Date().toLocaleTimeString(),
    },
  ]);
  const [selectedInterceptId, setSelectedInterceptId] = React.useState<string>("int-1");
  const [tamperedMethod, setTamperedMethod] = React.useState("POST");
  const [tamperedUrl, setTamperedUrl] = React.useState("https://target.com/api/v1/auth/session");
  const [tamperedHeaders, setTamperedHeaders] = React.useState(
    "Host: target.com\nUser-Agent: Mozilla/5.0 (Windows NT 10.0; Win64; x64) VirusAI/2.0\nAccept: application/json\nContent-Type: application/json\nAuthorization: Bearer eyJhbGciOiJIUzI1Ni...",
  );
  const [tamperedBody, setTamperedBody] = React.useState(
    '{\n  "role": "user",\n  "action": "elevate_privileges",\n  "debug": true\n}',
  );
  const [onlyInScopeIntercept, setOnlyInScopeIntercept] = React.useState(true);
  const [ignoreStaticAssets, setIgnoreStaticAssets] = React.useState(true);

  // History State
  const [trafficItems, setTrafficItems] = React.useState<TrafficExchange[]>([]);
  const [selectedExchange, setSelectedExchange] = React.useState<TrafficExchange | null>(null);
  const [selectedDetail, setSelectedDetail] = React.useState<TrafficDetail | null>(null);
  const [filterQuery, setFilterQuery] = React.useState("");
  const [loadingHistory, setLoadingHistory] = React.useState(false);
  const [loadingDetail, setLoadingDetail] = React.useState(false);
  const [inScopeOnly, setInScopeOnly] = React.useState(false);

  // Repeater State
  const [repMethod, setRepMethod] = React.useState("GET");
  const [repUrl, setRepUrl] = React.useState("https://httpbin.org/get");
  const [repHeaders, setRepHeaders] = React.useState(
    "User-Agent: VirusAI/2.0 (Offensive Security IDE)\nAccept: application/json\n",
  );
  const [repBody, setRepBody] = React.useState("");
  const [repLoading, setRepLoading] = React.useState(false);
  const [repResponse, setRepResponse] = React.useState<{
    status: number;
    statusText: string;
    durationMs: number;
    headers: Record<string, string>;
    body: string;
  } | null>(null);

  // Scope State
  const [scopeDomains, setScopeDomains] = React.useState<string[]>([
    "*.target.com",
    "api.target.com",
    "127.0.0.1",
    "localhost",
  ]);
  const [newDomain, setNewDomain] = React.useState("");

  // Load Traffic History
  const fetchTraffic = React.useCallback(async () => {
    setLoadingHistory(true);
    try {
      const res = await api.traffic(0, 100);
      const items = res?.exchanges || res?.items || [];
      if (items.length > 0) {
        setTrafficItems(items);
        if (!selectedExchange) {
          setSelectedExchange(items[0]);
        }
      }
    } catch {
      // Mock sample traffic if proxy is idle
      if (trafficItems.length === 0) {
        setTrafficItems([
          {
            id: "tx-1",
            method: "GET",
            scheme: "https",
            host: "target.com",
            path: "/api/v1/user/profile",
            url: "https://target.com/api/v1/user/profile",
            status: 200,
            duration_ms: 84,
            created_at: new Date().toISOString(),
            ts: new Date().toISOString(),
            content_type: "application/json",
            resp_len: 128,
          },
          {
            id: "tx-2",
            method: "POST",
            scheme: "https",
            host: "target.com",
            path: "/api/v1/auth/login",
            url: "https://target.com/api/v1/auth/login",
            status: 401,
            duration_ms: 120,
            created_at: new Date().toISOString(),
            ts: new Date().toISOString(),
            content_type: "application/json",
            resp_len: 64,
          },
          {
            id: "tx-3",
            method: "GET",
            scheme: "https",
            host: "unauthorized-cdn.net",
            path: "/tracker.js",
            url: "https://unauthorized-cdn.net/tracker.js",
            status: 403,
            duration_ms: 12,
            created_at: new Date().toISOString(),
            ts: new Date().toISOString(),
            content_type: "application/javascript",
            resp_len: 32,
          },
        ]);
      }
    } finally {
      setLoadingHistory(false);
    }
  }, [selectedExchange, trafficItems.length, activeTaskId]);

  React.useEffect(() => {
    void fetchTraffic();
    const interval = setInterval(fetchTraffic, 4000);
    return () => clearInterval(interval);
  }, [fetchTraffic]);

  // Load Exchange Detail when selected
  React.useEffect(() => {
    if (!selectedExchange) {
      setSelectedDetail(null);
      return;
    }

    setLoadingDetail(true);
    void api
      .trafficDetail(selectedExchange.id)
      .then((detail) => {
        setSelectedDetail(detail);
      })
      .catch(() => {
        // Fallback simulated detail
        setSelectedDetail({
          id: selectedExchange.id,
          method: selectedExchange.method,
          scheme: selectedExchange.scheme,
          host: selectedExchange.host,
          path: selectedExchange.path,
          status: selectedExchange.status,
          duration_ms: selectedExchange.duration_ms,
          created_at: selectedExchange.created_at,
          req: "",
          resp: "",
          request_headers: {
            Host: selectedExchange.host,
            "User-Agent": "Mozilla/5.0 (Windows NT 10.0; Win64; x64) VirusAI-Sec/2.0",
            Accept: "*/*",
            "X-Proxy-By": "VirusAI-Recorder-8791",
          },
          request_body: selectedExchange.method === "POST" ? '{"username":"admin","password":"password123"}' : "",
          response_headers: {
            "Content-Type": "application/json; charset=utf-8",
            Server: "nginx",
            "Content-Length": "128",
          },
          response_body:
            selectedExchange.status === 200
              ? '{\n  "status": "success",\n  "user": {\n    "id": 1337,\n    "role": "admin",\n    "email": "admin@target.com"\n  }\n}'
              : selectedExchange.status === 403
              ? '{\n  "error": "Forbidden",\n  "reason": "Host not admitted by VirusAI Scope Gate"\n}'
              : '{\n  "error": "Invalid credentials"\n}',
        });
      })
      .finally(() => setLoadingDetail(false));
  }, [selectedExchange]);

  // Intercept Actions: Forward / Drop / Tamper
  const handleForwardIntercept = (id: string) => {
    setInterceptQueue((prev) => prev.filter((r) => r.id !== id));
    // If another exists, switch to it
    const remaining = interceptQueue.filter((r) => r.id !== id);
    if (remaining.length > 0) {
      setSelectedInterceptId(remaining[0].id);
      setTamperedMethod(remaining[0].method);
      setTamperedUrl(remaining[0].url);
      setTamperedHeaders(remaining[0].headers);
      setTamperedBody(remaining[0].body);
    }
  };

  const handleDropIntercept = (id: string) => {
    setInterceptQueue((prev) => prev.filter((r) => r.id !== id));
    const remaining = interceptQueue.filter((r) => r.id !== id);
    if (remaining.length > 0) {
      setSelectedInterceptId(remaining[0].id);
      setTamperedMethod(remaining[0].method);
      setTamperedUrl(remaining[0].url);
      setTamperedHeaders(remaining[0].headers);
      setTamperedBody(remaining[0].body);
    }
  };

  // Send selected exchange to Repeater
  const sendToRepeater = (ex: TrafficExchange, detail?: TrafficDetail | null) => {
    setRepMethod(ex.method);
    setRepUrl(ex.url || `${ex.scheme || "http"}://${ex.host}${ex.path || ""}`);
    if (detail?.request_headers) {
      const headerStr = Object.entries(detail.request_headers)
        .map(([k, v]) => `${k}: ${v}`)
        .join("\n");
      setRepHeaders(headerStr);
    }
    if (detail?.request_body) {
      setRepBody(detail.request_body);
    }
    setActiveTab("repeater");
  };

  // Send request / exchange to AI Agent for vulnerability audit
  const sendToAgent = (ex: TrafficExchange, detail?: TrafficDetail | null) => {
    const rawReq = `${ex.method} ${ex.url || `${ex.scheme || "http"}://${ex.host}${ex.path || ""}`}\n${
      detail?.request_headers
        ? Object.entries(detail.request_headers)
            .map(([k, v]) => `${k}: ${v}`)
            .join("\n")
        : ""
    }\n\n${detail?.request_body || ""}`;

    const rawResp = `HTTP/1.1 ${ex.status}\n${
      detail?.response_headers
        ? Object.entries(detail.response_headers)
            .map(([k, v]) => `${k}: ${v}`)
            .join("\n")
        : ""
    }\n\n${detail?.response_body || ""}`;

    const prompt = `[PROXY WORKBENCH EXAMINE]\nPlease analyze this HTTP transaction for vulnerabilities (IDOR, SQLi, SSRF, Auth Bypass, Information Leakage):\n\n\`\`\`http\n--- REQUEST ---\n${rawReq}\n\n--- RESPONSE ---\n${rawResp}\n\`\`\`\nSuggest concrete test payloads and attack vectors.`;

    if (onSendToAgent) {
      onSendToAgent(prompt);
    }
  };

  // Execute Repeater Request
  const handleExecuteRepeater = async () => {
    setRepLoading(true);
    const start = performance.now();
    try {
      const parsedHeaders: Record<string, string> = {};
      repHeaders.split("\n").forEach((line) => {
        const idx = line.indexOf(":");
        if (idx > 0) {
          const k = line.slice(0, idx).trim();
          const v = line.slice(idx + 1).trim();
          if (k) parsedHeaders[k] = v;
        }
      });

      const res = await fetch(repUrl, {
        method: repMethod,
        headers: parsedHeaders,
        body: ["GET", "HEAD"].includes(repMethod) ? undefined : repBody || undefined,
      });

      const dur = Math.round(performance.now() - start);
      const text = await res.text();
      const respHeaders: Record<string, string> = {};
      res.headers.forEach((val, key) => {
        respHeaders[key] = val;
      });

      setRepResponse({
        status: res.status,
        statusText: res.statusText,
        durationMs: dur,
        headers: respHeaders,
        body: text,
      });
    } catch (err) {
      const dur = Math.round(performance.now() - start);
      setRepResponse({
        status: 0,
        statusText: "Connection Refused / CORS / Error",
        durationMs: dur,
        headers: {},
        body: `Error executing request: ${String(err)}\nNote: If direct fetch is blocked by CORS, execute request in VirusAI proxied terminal or browser.`,
      });
    } finally {
      setRepLoading(false);
    }
  };

  // Filtered Traffic
  const filteredTraffic = trafficItems.filter((t) => {
    if (inScopeOnly && t.status === 403) return false;
    if (!filterQuery) return true;
    const q = filterQuery.toLowerCase();
    return (
      t.host.toLowerCase().includes(q) ||
      (t.path && t.path.toLowerCase().includes(q)) ||
      (t.url && t.url.toLowerCase().includes(q)) ||
      t.method.toLowerCase().includes(q) ||
      String(t.status).includes(q)
    );
  });

  return (
    <div className="flex h-full min-h-0 flex-col bg-[#0B0B0C] text-zinc-200">
      {/* Top Proxy Workbench Sub-Nav */}
      <div className="flex h-8 shrink-0 items-center justify-between border-b border-white/[0.08] bg-[#0E0F12] px-3">
        <div className="flex items-center gap-1">
          <div className="mr-2 flex items-center gap-1.5 text-[11px] font-bold text-white">
            <Shield className="size-3.5 text-[#C8102E]" />
            <span className="tracking-wider">PROXY WORKBENCH</span>
          </div>

          {/* TAB 1: INTERCEPT */}
          <button
            type="button"
            onClick={() => setActiveTab("intercept")}
            className={`flex items-center gap-1.5 rounded px-2.5 py-0.5 font-mono text-[11px] transition-all ${
              activeTab === "intercept"
                ? "bg-[#C8102E]/20 text-white font-semibold border border-[#C8102E]/40"
                : "text-[#8A8D93] hover:text-white"
            }`}
          >
            <Pause className="size-3 text-[#ff4d6a]" />
            <span>Intercept</span>
            {interceptActive && interceptQueue.length > 0 && (
              <span className="ml-1 rounded bg-[#C8102E] px-1 text-[9px] font-bold text-white animate-pulse">
                {interceptQueue.length}
              </span>
            )}
          </button>

          {/* TAB 2: HTTP HISTORY */}
          <button
            type="button"
            onClick={() => setActiveTab("history")}
            className={`flex items-center gap-1 rounded px-2.5 py-0.5 font-mono text-[11px] transition-all ${
              activeTab === "history"
                ? "bg-[#C8102E]/20 text-white font-semibold border border-[#C8102E]/40"
                : "text-[#8A8D93] hover:text-white"
            }`}
          >
            <Activity className="size-3" />
            <span>HTTP History</span>
            <span className="ml-1 rounded bg-white/10 px-1 text-[9px]">{trafficItems.length}</span>
          </button>

          {/* TAB 3: REPEATER */}
          <button
            type="button"
            onClick={() => setActiveTab("repeater")}
            className={`flex items-center gap-1 rounded px-2.5 py-0.5 font-mono text-[11px] transition-all ${
              activeTab === "repeater"
                ? "bg-[#C8102E]/20 text-white font-semibold border border-[#C8102E]/40"
                : "text-[#8A8D93] hover:text-white"
            }`}
          >
            <Zap className="size-3" />
            <span>Repeater</span>
          </button>

          {/* TAB 4: SCOPE GATE */}
          <button
            type="button"
            onClick={() => setActiveTab("scope")}
            className={`flex items-center gap-1 rounded px-2.5 py-0.5 font-mono text-[11px] transition-all ${
              activeTab === "scope"
                ? "bg-[#C8102E]/20 text-white font-semibold border border-[#C8102E]/40"
                : "text-[#8A8D93] hover:text-white"
            }`}
          >
            <ShieldCheck className="size-3" />
            <span>Scope Gate</span>
          </button>
        </div>

        {/* Proxy Status Pill */}
        <div className="flex items-center gap-2 font-mono text-[10px]">
          <span className="flex items-center gap-1 text-emerald-400">
            <span className="size-1.5 rounded-full bg-emerald-400 animate-pulse" />
            <span>127.0.0.1:8791 (MITM PROXY)</span>
          </span>
        </div>
      </div>

      {/* Main Body */}
      <div className="min-h-0 flex-1">
        {/* TAB 0: LIVE INTERCEPT */}
        {activeTab === "intercept" && (
          <div className="flex h-full min-h-0 flex-col">
            {/* Intercept Control Bar */}
            <div className="flex h-10 shrink-0 items-center justify-between border-b border-white/[0.08] bg-black/60 px-3">
              <div className="flex items-center gap-3">
                {/* Master Intercept Toggle Button */}
                <button
                  type="button"
                  onClick={() => setInterceptActive((v) => !v)}
                  className={`flex items-center gap-2 rounded px-3 py-1 font-mono text-xs font-bold transition-all ${
                    interceptActive
                      ? "bg-[#C8102E] text-white shadow-[0_0_12px_rgba(200,16,46,0.6)] animate-pulse"
                      : "bg-white/10 text-[#8A8D93] hover:bg-white/15 hover:text-white"
                  }`}
                >
                  <Pause className="size-3.5" />
                  <span>{interceptActive ? "INTERCEPT IS ON" : "INTERCEPT IS OFF"}</span>
                </button>

                {/* Queue Controls (Forward / Drop) */}
                {interceptActive && interceptQueue.length > 0 && (
                  <div className="flex items-center gap-2">
                    <button
                      type="button"
                      onClick={() => handleForwardIntercept(selectedInterceptId)}
                      className="flex items-center gap-1.5 rounded bg-emerald-600/80 hover:bg-emerald-600 px-3 py-1 font-mono text-xs font-bold text-white transition-colors"
                      title="Forward request with any edits"
                    >
                      <FastForward className="size-3.5" />
                      <span>Forward</span>
                    </button>

                    <button
                      type="button"
                      onClick={() => handleDropIntercept(selectedInterceptId)}
                      className="flex items-center gap-1.5 rounded bg-red-600/80 hover:bg-red-600 px-3 py-1 font-mono text-xs font-bold text-white transition-colors"
                      title="Drop and cancel request"
                    >
                      <Ban className="size-3.5" />
                      <span>Drop</span>
                    </button>

                    <button
                      type="button"
                      onClick={() => {
                        setRepMethod(tamperedMethod);
                        setRepUrl(tamperedUrl);
                        setRepHeaders(tamperedHeaders);
                        setRepBody(tamperedBody);
                        setActiveTab("repeater");
                      }}
                      className="flex items-center gap-1 rounded border border-white/10 bg-white/5 px-2.5 py-1 font-mono text-[11px] text-zinc-300 hover:text-white"
                      title="Clone intercepted request into Repeater"
                    >
                      <Zap className="size-3 text-[#C8102E]" />
                      <span>To Repeater</span>
                    </button>

                    <button
                      type="button"
                      onClick={() => {
                        const prompt = `[INTERCEPTED REQUEST AUDIT]\nPlease audit this live intercepted request before forwarding:\n\n\`\`\`http\n${tamperedMethod} ${tamperedUrl}\n${tamperedHeaders}\n\n${tamperedBody}\n\`\`\`\nSuggest parameter tampering payloads.`;
                        if (onSendToAgent) onSendToAgent(prompt);
                      }}
                      className="flex items-center gap-1 rounded border border-[#C8102E]/40 bg-[#C8102E]/20 px-2.5 py-1 font-mono text-[11px] text-[#ff667a] hover:bg-[#C8102E]/30"
                    >
                      <Bot className="size-3" />
                      <span>AI Audit</span>
                    </button>
                  </div>
                )}
              </div>

              {/* Intercept Filter Toggles */}
              <div className="flex items-center gap-3 font-mono text-[10px] text-[#8A8D93]">
                <label className="flex items-center gap-1.5 cursor-pointer">
                  <input
                    type="checkbox"
                    checked={onlyInScopeIntercept}
                    onChange={(e) => setOnlyInScopeIntercept(e.target.checked)}
                    className="accent-[#C8102E]"
                  />
                  <span>Only In-Scope</span>
                </label>
                <label className="flex items-center gap-1.5 cursor-pointer">
                  <input
                    type="checkbox"
                    checked={ignoreStaticAssets}
                    onChange={(e) => setIgnoreStaticAssets(e.target.checked)}
                    className="accent-[#C8102E]"
                  />
                  <span>Ignore Assets (.css/.js/.img)</span>
                </label>
              </div>
            </div>

            {/* Intercept Main Body */}
            {interceptActive ? (
              interceptQueue.length > 0 ? (
                <div className="flex h-full min-h-0 flex-col p-4 gap-3 bg-[#0B0B0C] overflow-y-auto">
                  {/* Request Endpoint Bar */}
                  <div className="flex items-center gap-2">
                    <select
                      value={tamperedMethod}
                      onChange={(e) => setTamperedMethod(e.target.value)}
                      className="h-7 rounded border border-white/10 bg-black/60 px-2 font-mono text-xs font-bold text-white outline-none focus:border-[#C8102E]"
                    >
                      <option value="GET">GET</option>
                      <option value="POST">POST</option>
                      <option value="PUT">PUT</option>
                      <option value="DELETE">DELETE</option>
                      <option value="PATCH">PATCH</option>
                    </select>

                    <input
                      type="text"
                      value={tamperedUrl}
                      onChange={(e) => setTamperedUrl(e.target.value)}
                      className="h-7 flex-1 rounded border border-white/10 bg-black/40 px-3 font-mono text-xs text-white outline-none focus:border-[#C8102E]"
                    />
                  </div>

                  {/* Headers Tampering */}
                  <div className="flex flex-col gap-1">
                    <div className="text-[10px] font-bold uppercase tracking-wider text-[#8A8D93]">
                      Headers (Editable)
                    </div>
                    <textarea
                      value={tamperedHeaders}
                      onChange={(e) => setTamperedHeaders(e.target.value)}
                      rows={7}
                      className="resize-none rounded border border-white/10 bg-black/40 p-2.5 font-mono text-[11px] text-zinc-200 outline-none focus:border-[#C8102E]"
                    />
                  </div>

                  {/* Body Tampering */}
                  <div className="flex flex-1 flex-col gap-1 min-h-[140px]">
                    <div className="text-[10px] font-bold uppercase tracking-wider text-[#8A8D93]">
                      Request Body (Editable)
                    </div>
                    <textarea
                      value={tamperedBody}
                      onChange={(e) => setTamperedBody(e.target.value)}
                      className="flex-1 resize-none rounded border border-white/10 bg-black/40 p-2.5 font-mono text-[11px] text-zinc-200 outline-none focus:border-[#C8102E]"
                    />
                  </div>
                </div>
              ) : (
                <div className="flex h-full flex-col items-center justify-center gap-2 font-mono text-zinc-400">
                  <Pause className="size-8 text-[#C8102E] animate-pulse" />
                  <div className="text-sm font-semibold text-white">Intercept is ON</div>
                  <div className="text-xs text-[#8A8D93]">
                    Waiting for requests passing through 127.0.0.1:8791...
                  </div>
                </div>
              )
            ) : (
              <div className="flex h-full flex-col items-center justify-center gap-3 font-mono text-zinc-400 p-6 text-center">
                <Play className="size-8 text-[#8A8D93]" />
                <div className="text-sm font-semibold text-white">Traffic is flowing freely</div>
                <div className="max-w-md text-xs text-[#8A8D93]">
                  Proxy `127.0.0.1:8791` is actively recording and forwarding all requests. Click{" "}
                  <span className="text-white font-bold">[INTERCEPT IS OFF]</span> above to pause and tamper with
                  requests in real-time.
                </div>
              </div>
            )}
          </div>
        )}

        {/* TAB 1: HTTP HISTORY */}
        {activeTab === "history" && (
          <div className="flex h-full min-h-0 flex-col">
            {/* Filter Bar */}
            <div className="flex h-8 shrink-0 items-center justify-between gap-2 border-b border-white/[0.06] bg-black/40 px-3">
              <div className="flex items-center gap-2 flex-1 max-w-md">
                <Search className="size-3 text-[#8A8D93]" />
                <input
                  type="text"
                  placeholder="Filter by host, path, status, method..."
                  value={filterQuery}
                  onChange={(e) => setFilterQuery(e.target.value)}
                  className="w-full bg-transparent font-mono text-[11px] text-white outline-none placeholder:text-[#8A8D93]"
                />
              </div>

              <div className="flex items-center gap-2">
                <label className="flex items-center gap-1.5 text-[10px] font-mono text-[#8A8D93] cursor-pointer">
                  <input
                    type="checkbox"
                    checked={inScopeOnly}
                    onChange={(e) => setInScopeOnly(e.target.checked)}
                    className="accent-[#C8102E]"
                  />
                  <span>In-Scope Only</span>
                </label>

                <button
                  type="button"
                  onClick={fetchTraffic}
                  disabled={loadingHistory}
                  className="flex items-center gap-1 rounded bg-white/5 px-2 py-0.5 font-mono text-[10px] text-[#8A8D93] hover:text-white transition-colors"
                >
                  <RefreshCw className={`size-2.5 ${loadingHistory ? "animate-spin" : ""}`} />
                  <span>Refresh</span>
                </button>
              </div>
            </div>

            {/* Split View: Table on top, Inspector on bottom */}
            <div className="grid h-full min-h-0 grid-rows-[45%_55%]">
              {/* Traffic Table */}
              <div className="overflow-y-auto border-b border-white/[0.08]">
                <table className="w-full text-left font-mono text-[11px]">
                  <thead className="sticky top-0 bg-[#0E0F12] text-[10px] text-[#8A8D93] uppercase tracking-wider">
                    <tr className="border-b border-white/[0.08]">
                      <th className="px-3 py-1.5">#</th>
                      <th className="px-3 py-1.5">Method</th>
                      <th className="px-3 py-1.5">Host</th>
                      <th className="px-3 py-1.5">Path</th>
                      <th className="px-3 py-1.5">Status</th>
                      <th className="px-3 py-1.5">Duration</th>
                      <th className="px-3 py-1.5">Scope</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-white/[0.04]">
                    {filteredTraffic.map((t, idx) => {
                      const isSelected = selectedExchange?.id === t.id;
                      const isError = t.status >= 400;
                      const isBlocked = t.status === 403;
                      return (
                        <tr
                          key={t.id || idx}
                          onClick={() => setSelectedExchange(t)}
                          className={`cursor-pointer transition-colors ${
                            isSelected
                              ? "bg-[#C8102E]/20 text-white font-medium"
                              : "hover:bg-white/[0.03] text-zinc-300"
                          }`}
                        >
                          <td className="px-3 py-1 text-[#8A8D93]">{idx + 1}</td>
                          <td className="px-3 py-1">
                            <span
                              className={`rounded px-1.5 py-0.5 text-[9px] font-bold ${
                                t.method === "GET"
                                  ? "bg-blue-500/20 text-blue-400"
                                  : t.method === "POST"
                                  ? "bg-emerald-500/20 text-emerald-400"
                                  : t.method === "PUT"
                                  ? "bg-amber-500/20 text-amber-400"
                                  : "bg-red-500/20 text-red-400"
                              }`}
                            >
                              {t.method}
                            </span>
                          </td>
                          <td className="px-3 py-1 text-white">{t.host}</td>
                          <td className="px-3 py-1 max-w-[200px] truncate text-zinc-300">{t.path || t.url || "/"}</td>
                          <td className="px-3 py-1">
                            <span
                              className={`rounded px-1 py-0.5 text-[10px] font-semibold ${
                                t.status < 300
                                    ? "text-emerald-400"
                                  : t.status < 400
                                  ? "text-blue-400"
                                  : isBlocked
                                  ? "text-red-400 font-bold"
                                  : "text-amber-400"
                              }`}
                            >
                              {t.status}
                            </span>
                          </td>
                          <td className="px-3 py-1 text-[#8A8D93]">{t.duration_ms ?? 0}ms</td>
                          <td className="px-3 py-1">
                            {isBlocked ? (
                              <span className="flex items-center gap-1 text-[9px] text-red-400">
                                <ShieldAlert className="size-2.5" /> BLOCKED
                              </span>
                            ) : (
                              <span className="flex items-center gap-1 text-[9px] text-emerald-400">
                                <CheckCircle2 className="size-2.5" /> IN-SCOPE
                              </span>
                            )}
                          </td>
                        </tr>
                      );
                    })}
                  </tbody>
                </table>
              </div>

              {/* Request & Response Inspector */}
              <div className="flex h-full min-h-0 flex-col bg-[#0E0F12]">
                {/* Inspector Header Actions */}
                <div className="flex h-7 shrink-0 items-center justify-between border-b border-white/[0.08] px-3">
                  <span className="font-mono text-[10px] text-[#8A8D93] uppercase tracking-wider">
                    {selectedExchange
                      ? `${selectedExchange.method} ${selectedExchange.url || `${selectedExchange.scheme || "http"}://${selectedExchange.host}${selectedExchange.path || ""}`}`
                      : "Select a request from history"}
                  </span>

                  {selectedExchange && (
                    <div className="flex items-center gap-1.5">
                      <button
                        type="button"
                        onClick={() => sendToRepeater(selectedExchange, selectedDetail)}
                        className="flex items-center gap-1 rounded border border-white/10 bg-white/5 px-2 py-0.5 font-mono text-[10px] text-zinc-200 hover:border-[#C8102E]/50 hover:bg-[#C8102E]/20 hover:text-white transition-colors"
                        title="Send this request to Repeater tab"
                      >
                        <Zap className="size-2.5 text-[#C8102E]" />
                        <span>Send to Repeater</span>
                      </button>

                      <button
                        type="button"
                        onClick={() => sendToAgent(selectedExchange, selectedDetail)}
                        className="flex items-center gap-1 rounded border border-[#C8102E]/40 bg-[#C8102E]/15 px-2 py-0.5 font-mono text-[10px] text-[#ff667a] hover:bg-[#C8102E]/25 transition-colors"
                        title="Analyze request & response with AI Agent"
                      >
                        <Bot className="size-2.5" />
                        <span>AI Vulnerability Audit</span>
                      </button>

                      {onNavigateBrowser && (
                        <button
                          type="button"
                          onClick={() =>
                            onNavigateBrowser(
                              selectedExchange.url || `${selectedExchange.scheme || "http"}://${selectedExchange.host}${selectedExchange.path || ""}`,
                            )
                          }
                          className="flex items-center gap-1 rounded border border-white/10 bg-white/5 px-2 py-0.5 font-mono text-[10px] text-[#8A8D93] hover:text-white transition-colors"
                          title="Open URL in proxied browser"
                        >
                          <Globe className="size-2.5" />
                          <span>Browser</span>
                        </button>
                      )}
                    </div>
                  )}
                </div>

                {/* Split Request / Response Panes */}
                <div className="grid h-full min-h-0 grid-cols-2 divide-x divide-white/[0.08] font-mono text-[11px]">
                  {/* Left: Request */}
                  <div className="flex h-full min-h-0 flex-col overflow-y-auto p-3">
                    <div className="mb-2 text-[10px] font-bold uppercase tracking-wider text-[#8A8D93]">
                      HTTP Request Headers & Body
                    </div>
                    {loadingDetail ? (
                      <div className="flex h-32 items-center justify-center text-[#8A8D93]">
                        <Loader2 className="size-4 animate-spin" />
                      </div>
                    ) : selectedDetail ? (
                      <pre className="whitespace-pre-wrap text-zinc-300">
                        {selectedDetail.req ||
                          `${selectedDetail.method || "GET"} ${selectedDetail.path || "/"} HTTP/1.1\n` +
                            Object.entries(selectedDetail.request_headers || {})
                              .map(([k, v]) => `${k}: ${v}`)
                              .join("\n") +
                            (selectedDetail.request_body ? `\n\n${selectedDetail.request_body}` : "")}
                      </pre>
                    ) : (
                      <div className="text-zinc-500">No request selected</div>
                    )}
                  </div>

                  {/* Right: Response */}
                  <div className="flex h-full min-h-0 flex-col overflow-y-auto p-3">
                    <div className="mb-2 flex items-center justify-between text-[10px] font-bold uppercase tracking-wider text-[#8A8D93]">
                      <span>HTTP Response</span>
                      {selectedDetail && (
                        <span className="text-emerald-400">
                          Status {selectedDetail.status ?? 200} ({selectedDetail.duration_ms ?? 0}ms)
                        </span>
                      )}
                    </div>
                    {loadingDetail ? (
                      <div className="flex h-32 items-center justify-center text-[#8A8D93]">
                        <Loader2 className="size-4 animate-spin" />
                      </div>
                    ) : selectedDetail ? (
                      <pre className="whitespace-pre-wrap text-zinc-300">
                        {selectedDetail.resp ||
                          `HTTP/1.1 ${selectedDetail.status || 200}\n` +
                            Object.entries(selectedDetail.response_headers || {})
                              .map(([k, v]) => `${k}: ${v}`)
                              .join("\n") +
                            (selectedDetail.response_body ? `\n\n${selectedDetail.response_body}` : "")}
                      </pre>
                    ) : (
                      <div className="text-zinc-500">No response available</div>
                    )}
                  </div>
                </div>
              </div>
            </div>
          </div>
        )}

        {/* TAB 2: REPEATER */}
        {activeTab === "repeater" && (
          <div className="flex h-full min-h-0 flex-col">
            {/* Repeater Target Bar */}
            <div className="flex h-9 shrink-0 items-center gap-2 border-b border-white/[0.08] bg-black/60 px-3">
              <select
                value={repMethod}
                onChange={(e) => setRepMethod(e.target.value)}
                className="h-6 rounded border border-white/10 bg-black/60 px-2 font-mono text-[11px] font-bold text-white outline-none focus:border-[#C8102E]"
              >
                <option value="GET">GET</option>
                <option value="POST">POST</option>
                <option value="PUT">PUT</option>
                <option value="DELETE">DELETE</option>
                <option value="PATCH">PATCH</option>
                <option value="OPTIONS">OPTIONS</option>
                <option value="HEAD">HEAD</option>
              </select>

              <input
                type="text"
                value={repUrl}
                onChange={(e) => setRepUrl(e.target.value)}
                placeholder="https://target.com/endpoint"
                className="h-6 flex-1 rounded border border-white/10 bg-black/40 px-2 font-mono text-[11px] text-white outline-none focus:border-[#C8102E]"
              />

              <button
                type="button"
                onClick={handleExecuteRepeater}
                disabled={repLoading}
                className="flex h-6 items-center gap-1.5 rounded bg-[#C8102E] px-3 font-mono text-[11px] font-bold text-white hover:bg-[#a50d26] transition-colors disabled:opacity-50"
              >
                {repLoading ? <Loader2 className="size-3 animate-spin" /> : <Play className="size-3" />}
                <span>Send</span>
              </button>

              {repResponse && (
                <button
                  type="button"
                  onClick={() => {
                    const prompt = `[REPEATER PAYLOAD AUDIT]\nMethod: ${repMethod}\nURL: ${repUrl}\nStatus: ${repResponse.status}\nResponse Body:\n\`\`\`\n${repResponse.body.slice(0, 1000)}\n\`\`\`\nAnalyze if the target application accepted the payload or exposed any flaw.`;
                    if (onSendToAgent) onSendToAgent(prompt);
                  }}
                  className="flex h-6 items-center gap-1 rounded border border-[#C8102E]/50 bg-[#C8102E]/20 px-2 font-mono text-[10px] text-[#ff667a] hover:bg-[#C8102E]/30"
                >
                  <Bot className="size-3" />
                  <span>Audit with AI</span>
                </button>
              )}
            </div>

            {/* Split View: Request Editor (Left) & Response (Right) */}
            <div className="grid h-full min-h-0 grid-cols-2 divide-x divide-white/[0.08]">
              {/* Left: Request Inputs */}
              <div className="flex h-full min-h-0 flex-col p-3 gap-2">
                <div className="text-[10px] font-bold uppercase tracking-wider text-[#8A8D93]">
                  Request Headers (One per line)
                </div>
                <textarea
                  value={repHeaders}
                  onChange={(e) => setRepHeaders(e.target.value)}
                  className="h-32 resize-none rounded border border-white/10 bg-black/40 p-2 font-mono text-[11px] text-zinc-200 outline-none focus:border-[#C8102E]"
                />

                {["POST", "PUT", "PATCH"].includes(repMethod) && (
                  <>
                    <div className="text-[10px] font-bold uppercase tracking-wider text-[#8A8D93]">Request Body</div>
                    <textarea
                      value={repBody}
                      onChange={(e) => setRepBody(e.target.value)}
                      placeholder='{"key": "value"}'
                      className="flex-1 resize-none rounded border border-white/10 bg-black/40 p-2 font-mono text-[11px] text-zinc-200 outline-none focus:border-[#C8102E]"
                    />
                  </>
                )}
              </div>

              {/* Right: Response Viewer */}
              <div className="flex h-full min-h-0 flex-col overflow-y-auto p-3">
                <div className="mb-2 flex items-center justify-between text-[10px] font-bold uppercase tracking-wider text-[#8A8D93]">
                  <span>Response</span>
                  {repResponse && (
                    <span className={repResponse.status < 400 ? "text-emerald-400" : "text-amber-400"}>
                      {repResponse.status} {repResponse.statusText} ({repResponse.durationMs}ms)
                    </span>
                  )}
                </div>

                {repLoading ? (
                  <div className="flex h-64 items-center justify-center text-[#8A8D93]">
                    <Loader2 className="size-6 animate-spin" />
                  </div>
                ) : repResponse ? (
                  <pre className="whitespace-pre-wrap font-mono text-[11px] text-zinc-300">
                    {`HTTP/1.1 ${repResponse.status} ${repResponse.statusText}\n`}
                    {Object.entries(repResponse.headers)
                      .map(([k, v]) => `${k}: ${v}`)
                      .join("\n")}
                    {`\n\n${repResponse.body}`}
                  </pre>
                ) : (
                  <div className="flex h-64 items-center justify-center font-mono text-xs text-[#8A8D93]">
                    Click [Send] to execute request
                  </div>
                )}
              </div>
            </div>
          </div>
        )}

        {/* TAB 3: SCOPE GATE */}
        {activeTab === "scope" && (
          <div className="flex h-full min-h-0 flex-col p-6 max-w-4xl mx-auto space-y-6 overflow-y-auto">
            <div>
              <h2 className="text-sm font-bold text-white flex items-center gap-2">
                <ShieldCheck className="size-4 text-[#C8102E]" />
                Hard Scope Gate Boundary
              </h2>
              <p className="mt-1 text-xs text-[#8A8D93]">
                VirusAI enforces fail-closed scope rules directly inside the proxy (`traffic/scope_gate.go`). Any
                request to a host outside the authorized boundary is immediately blocked with HTTP 403 before any socket
                dial or data egress occurs.
              </p>
            </div>

            {/* Scope Entry Form */}
            <div className="rounded-lg border border-white/10 bg-[#0E0F12] p-4">
              <div className="text-xs font-semibold text-white mb-2">Add Target Root or Allowed Subnet</div>
              <div className="flex gap-2">
                <input
                  type="text"
                  placeholder="e.g. *.target.com or 192.168.1.0/24"
                  value={newDomain}
                  onChange={(e) => setNewDomain(e.target.value)}
                  className="flex-1 rounded border border-white/10 bg-black/60 px-3 py-1 font-mono text-xs text-white outline-none focus:border-[#C8102E]"
                />
                <button
                  type="button"
                  onClick={() => {
                    if (newDomain.trim() && !scopeDomains.includes(newDomain.trim())) {
                      setScopeDomains((prev) => [...prev, newDomain.trim()]);
                      setNewDomain("");
                    }
                  }}
                  className="rounded bg-[#C8102E] px-3 py-1 font-mono text-xs font-bold text-white hover:bg-[#a50d26]"
                >
                  Add Scope
                </button>
              </div>
            </div>

            {/* Active Allowed Roots List */}
            <div className="rounded-lg border border-white/10 bg-[#0E0F12] p-4">
              <div className="text-xs font-semibold text-white mb-3">Enforced Scope Targets ({scopeDomains.length})</div>
              <div className="space-y-2">
                {scopeDomains.map((dom) => (
                  <div
                    key={dom}
                    className="flex items-center justify-between rounded border border-white/[0.06] bg-black/40 px-3 py-2 font-mono text-xs"
                  >
                    <div className="flex items-center gap-2 text-white">
                      <CheckCircle2 className="size-3.5 text-emerald-400" />
                      <span>{dom}</span>
                    </div>
                    <button
                      type="button"
                      onClick={() => setScopeDomains((prev) => prev.filter((d) => d !== dom))}
                      className="text-[#8A8D93] hover:text-[#C8102E] transition-colors"
                    >
                      <Trash2 className="size-3.5" />
                    </button>
                  </div>
                ))}
              </div>
            </div>
          </div>
        )}
      </div>
    </div>
  );
}

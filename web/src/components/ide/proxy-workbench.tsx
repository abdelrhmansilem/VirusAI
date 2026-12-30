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
import type { Task, TrafficDetail, TrafficExchange } from "@/lib/types";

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
  rawRequest: string;
  timestamp: string;
}

/**
 * Parses raw HTTP/1.1 text into method, path, httpVersion, headers, and body.
 */
function parseRawHttp(raw: string): {
  method: string;
  path: string;
  httpVersion: string;
  headers: Record<string, string>;
  rawHeaders: string;
  body: string;
  host?: string;
} {
  const normalized = raw.replace(/\r\n/g, "\n");
  const splitIndex = normalized.indexOf("\n\n");
  const head = splitIndex !== -1 ? normalized.slice(0, splitIndex) : normalized;
  const body = splitIndex !== -1 ? normalized.slice(splitIndex + 2) : "";

  const lines = head.split("\n");
  const requestLine = lines[0] || "GET / HTTP/1.1";
  const reqParts = requestLine.trim().split(/\s+/);
  const method = reqParts[0]?.toUpperCase() || "GET";
  const path = reqParts[1] || "/";
  const httpVersion = reqParts[2] || "HTTP/1.1";

  const headerLines = lines.slice(1);
  const headers: Record<string, string> = {};
  let host: string | undefined;

  for (const line of headerLines) {
    const colon = line.indexOf(":");
    if (colon > 0) {
      const k = line.slice(0, colon).trim();
      const v = line.slice(colon + 1).trim();
      if (k) {
        headers[k] = v;
        if (k.toLowerCase() === "host") {
          host = v;
        }
      }
    }
  }

  return {
    method,
    path,
    httpVersion,
    headers,
    rawHeaders: headerLines.join("\n"),
    body,
    host,
  };
}

/**
 * Builds raw HTTP/1.1 stream text from method, URL, headers, and body.
 */
function buildRawHttp(method: string, urlStr: string, headersStr: string, bodyStr: string): string {
  let path = "/";
  let host = "";
  try {
    const u = new URL(urlStr.startsWith("http") ? urlStr : `https://${urlStr}`);
    path = (u.pathname || "/") + (u.search || "") + (u.hash || "");
    host = u.host;
  } catch {
    path = urlStr.startsWith("/") ? urlStr : `/${urlStr}`;
  }

  const lines = headersStr
    .split("\n")
    .map((l) => l.trim())
    .filter((l) => l.length > 0);

  const hasHost = lines.some((l) => l.toLowerCase().startsWith("host:"));
  const headerSection = (hasHost || !host ? lines : [`Host: ${host}`, ...lines]).join("\n");

  const reqLine = `${method.toUpperCase()} ${path || "/"} HTTP/1.1`;
  if (bodyStr && bodyStr.trim()) {
    return `${reqLine}\n${headerSection}\n\n${bodyStr}`;
  }
  return `${reqLine}\n${headerSection}\n\n`;
}

export function ProxyWorkbench({ activeTaskId, onSendToAgent, onNavigateBrowser }: ProxyWorkbenchProps) {
  const [activeTab, setActiveTab] = React.useState<TabMode>("intercept");
  const [tasks, setTasks] = React.useState<Task[]>([]);
  const [attributionTaskID, setAttributionTaskID] = React.useState("");
  // The address the engine actually bound, for the copyable proxy URL.
  const [proxyAddr, setProxyAddr] = React.useState("");
  const [copiedProxyURL, setCopiedProxyURL] = React.useState(false);
  // The proxy URL carrying the pace marker: user `virusai-pace`, password is
  // the attributed task id (egress.MarkProxyURL). Clients that can send their
  // own credentials (curl, an external browser) get attributed with it; the
  // desktop pane gets the same marker from the proxy's 407 challenge.
  const markedProxyURL = React.useMemo(() => {
    const base = proxyAddr || "http://127.0.0.1:8791";
    if (!attributionTaskID) return base;
    try {
      const url = new URL(base);
      url.username = "virusai-pace";
      url.password = attributionTaskID;
      return url.toString();
    } catch {
      return base;
    }
  }, [proxyAddr, attributionTaskID]);
  const [proxyStats, setProxyStats] = React.useState({ count: 0, blocked: 0, last_block_reason: "" });

  // ==========================================
  // Intercept State
  // ==========================================
  const initialInterceptRaw = "";

  const [interceptActive, setInterceptActive] = React.useState(false);
  const [interceptQueue, setInterceptQueue] = React.useState<InterceptedRequest[]>([]);
  const [selectedInterceptId, setSelectedInterceptId] = React.useState<string>("");
  const [tamperedMethod, setTamperedMethod] = React.useState("GET");
  const [tamperedUrl, setTamperedUrl] = React.useState("");
  const [tamperedRaw, setTamperedRaw] = React.useState("");
  const [onlyInScopeIntercept, setOnlyInScopeIntercept] = React.useState(true);
  const [ignoreStaticAssets, setIgnoreStaticAssets] = React.useState(true);

  // Sync Intercept Raw when method dropdown changes
  const handleTamperedMethodChange = (newMethod: string) => {
    setTamperedMethod(newMethod);
    setTamperedRaw((prev) => {
      const lines = prev.split("\n");
      const line1 = lines[0] || "";
      const parts = line1.split(/\s+/);
      if (parts.length >= 2) {
        lines[0] = `${newMethod} ${parts[1]} ${parts[2] || "HTTP/1.1"}`;
      } else {
        lines[0] = `${newMethod} / HTTP/1.1`;
      }
      return lines.join("\n");
    });
  };

  // Sync Intercept Raw when URL input changes
  const handleTamperedUrlChange = (newUrl: string) => {
    setTamperedUrl(newUrl);
    try {
      const u = new URL(newUrl.startsWith("http") ? newUrl : `https://${newUrl}`);
      const newPath = (u.pathname || "/") + (u.search || "") + (u.hash || "");
      const newHost = u.host;

      setTamperedRaw((prev) => {
        const parsed = parseRawHttp(prev);
        const lines = prev.split("\n");
        lines[0] = `${parsed.method} ${newPath} ${parsed.httpVersion || "HTTP/1.1"}`;
        let hostFound = false;
        for (let i = 1; i < lines.length; i++) {
          if (lines[i].toLowerCase().startsWith("host:")) {
            lines[i] = `Host: ${newHost}`;
            hostFound = true;
            break;
          }
        }
        if (!hostFound && newHost) {
          lines.splice(1, 0, `Host: ${newHost}`);
        }
        return lines.join("\n");
      });
    } catch {
      setTamperedRaw((prev) => {
        const lines = prev.split("\n");
        const parts = (lines[0] || "").split(/\s+/);
        lines[0] = `${parts[0] || "GET"} ${newUrl.startsWith("/") ? newUrl : "/" + newUrl} ${parts[2] || "HTTP/1.1"}`;
        return lines.join("\n");
      });
    }
  };

  // Sync Intercept method & URL when raw text is edited
  const handleTamperedRawChange = (newRaw: string) => {
    setTamperedRaw(newRaw);
    const parsed = parseRawHttp(newRaw);
    if (parsed.method && parsed.method !== tamperedMethod) {
      setTamperedMethod(parsed.method);
    }
    if (parsed.path.startsWith("http://") || parsed.path.startsWith("https://")) {
      setTamperedUrl(parsed.path);
    } else if (parsed.host) {
      const scheme = tamperedUrl.startsWith("http://") ? "http" : "https";
      setTamperedUrl(`${scheme}://${parsed.host}${parsed.path.startsWith("/") ? parsed.path : "/" + parsed.path}`);
    }
  };

  // ==========================================
  // HTTP History State
  // ==========================================
  const [trafficItems, setTrafficItems] = React.useState<TrafficExchange[]>([]);
  const [selectedExchange, setSelectedExchange] = React.useState<TrafficExchange | null>(null);
  const [selectedDetail, setSelectedDetail] = React.useState<TrafficDetail | null>(null);
  const [filterQuery, setFilterQuery] = React.useState("");
  const [loadingHistory, setLoadingHistory] = React.useState(false);
  const [loadingDetail, setLoadingDetail] = React.useState(false);
  const [inScopeOnly, setInScopeOnly] = React.useState(false);

  // ==========================================
  // Repeater State (Burp Suite-style Raw Stream)
  // ==========================================
  const initialRepMethod = "GET";
  const initialRepUrl = "http://127.0.0.1:8790/api/health";
  const initialRepRaw =
    "GET /api/health HTTP/1.1\nHost: 127.0.0.1:8790\nUser-Agent: VirusAI/0.1.0-beta.1\nAccept: application/json\n\n";

  const [repMethod, setRepMethod] = React.useState(initialRepMethod);
  const [repUrl, setRepUrl] = React.useState(initialRepUrl);
  const [repRaw, setRepRaw] = React.useState(initialRepRaw);
  const [repLoading, setRepLoading] = React.useState(false);
  const [repResponse, setRepResponse] = React.useState<{
    status: number;
    statusText: string;
    durationMs: number;
    headers: Record<string, string>;
    body: string;
  } | null>(null);

  React.useEffect(() => {
    let live = true;
    const refresh = async () => {
      // Pause polling in a hidden tab: stale-by-2s stats are fine, an idle
      // background poll every 2s forever is not.
      if (typeof document !== "undefined" && document.hidden) return;
      const [attribution, stats, traffic] = await Promise.allSettled([
        api.proxyAttribution(),
        api.proxyStats(),
        api.traffic(0, 1),
      ]);
      if (!live) return;
      if (attribution.status === "fulfilled") {
        setAttributionTaskID(attribution.value.task_exists ? attribution.value.task_id : "");
      }
      if (stats.status === "fulfilled") {
        setProxyStats({ ...stats.value, last_block_reason: stats.value.last_block_reason ?? "" });
      }
      if (traffic.status === "fulfilled" && traffic.value.proxy) {
        setProxyAddr(traffic.value.proxy);
      }
    };
    const loadTasks = async () => {
      const result = await api.tasks();
      if (live) setTasks(result.tasks);
    };
    void loadTasks().catch(() => {});
    void refresh();
    const interval = setInterval(() => void refresh(), 2000);
    const onVisibility = () => {
      if (typeof document !== "undefined" && !document.hidden) void refresh();
    };
    document.addEventListener("visibilitychange", onVisibility);
    return () => {
      live = false;
      clearInterval(interval);
      document.removeEventListener("visibilitychange", onVisibility);
    };
  }, []);

  const selectAttributionTask = async (taskID: string) => {
    try {
      const result = await api.setProxyAttribution(taskID);
      setAttributionTaskID(result.task_id);
    } catch {
      // Keep the previous selection when persistence fails; a Repeater request
      // still carries an explicit task and server-side enforcement stays strict.
    }
  };

  // Sync Repeater Raw when Method Select changes
  const handleRepMethodChange = (newMethod: string) => {
    setRepMethod(newMethod);
    setRepRaw((prev) => {
      const lines = prev.split("\n");
      const line1 = lines[0] || "";
      const parts = line1.split(/\s+/);
      if (parts.length >= 2) {
        lines[0] = `${newMethod} ${parts[1]} ${parts[2] || "HTTP/1.1"}`;
      } else {
        lines[0] = `${newMethod} / HTTP/1.1`;
      }
      return lines.join("\n");
    });
  };

  // Sync Repeater Raw when URL changes
  const handleRepUrlChange = (newUrl: string) => {
    setRepUrl(newUrl);
    try {
      const u = new URL(newUrl.startsWith("http") ? newUrl : `https://${newUrl}`);
      const newPath = (u.pathname || "/") + (u.search || "") + (u.hash || "");
      const newHost = u.host;

      setRepRaw((prev) => {
        const parsed = parseRawHttp(prev);
        const lines = prev.split("\n");
        lines[0] = `${parsed.method} ${newPath} ${parsed.httpVersion || "HTTP/1.1"}`;
        let hostFound = false;
        for (let i = 1; i < lines.length; i++) {
          if (lines[i].toLowerCase().startsWith("host:")) {
            lines[i] = `Host: ${newHost}`;
            hostFound = true;
            break;
          }
        }
        if (!hostFound && newHost) {
          lines.splice(1, 0, `Host: ${newHost}`);
        }
        return lines.join("\n");
      });
    } catch {
      setRepRaw((prev) => {
        const lines = prev.split("\n");
        const parts = (lines[0] || "").split(/\s+/);
        lines[0] = `${parts[0] || "GET"} ${newUrl.startsWith("/") ? newUrl : "/" + newUrl} ${parts[2] || "HTTP/1.1"}`;
        return lines.join("\n");
      });
    }
  };

  // Sync Repeater method & URL when Raw Request is edited
  const handleRepRawChange = (newRaw: string) => {
    setRepRaw(newRaw);
    const parsed = parseRawHttp(newRaw);
    if (parsed.method && parsed.method !== repMethod) {
      setRepMethod(parsed.method);
    }
    if (parsed.path.startsWith("http://") || parsed.path.startsWith("https://")) {
      setRepUrl(parsed.path);
    } else if (parsed.host) {
      const scheme = repUrl.startsWith("http://") ? "http" : "https";
      setRepUrl(`${scheme}://${parsed.host}${parsed.path.startsWith("/") ? parsed.path : "/" + parsed.path}`);
    }
  };

  // ==========================================
  // Scope Gate State
  // ==========================================
  const [scopeDomains, setScopeDomains] = React.useState<string[]>(["127.0.0.1", "localhost"]);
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
      // Do not inject fake mock data in production
    } finally {
      setLoadingHistory(false);
    }
  }, [selectedExchange, trafficItems.length, activeTaskId]);

  React.useEffect(() => {
    void fetchTraffic();
    const interval = setInterval(() => {
      if (typeof document !== "undefined" && document.hidden) return;
      void fetchTraffic();
    }, 4000);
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
        setSelectedDetail(null);
      })
      .finally(() => setLoadingDetail(false));
  }, [selectedExchange]);

  // Intercept Actions: Forward / Drop / Tamper
  const handleForwardIntercept = (id: string) => {
    setInterceptQueue((prev) => prev.filter((r) => r.id !== id));
    const remaining = interceptQueue.filter((r) => r.id !== id);
    if (remaining.length > 0) {
      setSelectedInterceptId(remaining[0].id);
      setTamperedMethod(remaining[0].method);
      setTamperedUrl(remaining[0].url);
      setTamperedRaw(remaining[0].rawRequest);
    }
  };

  const handleDropIntercept = (id: string) => {
    setInterceptQueue((prev) => prev.filter((r) => r.id !== id));
    const remaining = interceptQueue.filter((r) => r.id !== id);
    if (remaining.length > 0) {
      setSelectedInterceptId(remaining[0].id);
      setTamperedMethod(remaining[0].method);
      setTamperedUrl(remaining[0].url);
      setTamperedRaw(remaining[0].rawRequest);
    }
  };

  // Send selected exchange to Repeater
  const sendToRepeater = (ex: TrafficExchange, detail?: TrafficDetail | null) => {
    const method = ex.method || "GET";
    const url = ex.url || `${ex.scheme || "http"}://${ex.host}${ex.path || ""}`;
    const headerStr = detail?.request_headers
      ? Object.entries(detail.request_headers)
          .map(([k, v]) => `${k}: ${v}`)
          .join("\n")
      : `Host: ${ex.host}\nUser-Agent: VirusAI/0.1.0-beta.1\nAccept: */*`;
    const body = detail?.request_body || "";

    const raw = buildRawHttp(method, url, headerStr, body);
    setRepMethod(method);
    setRepUrl(url);
    setRepRaw(raw);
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
    if (!attributionTaskID) {
      setRepResponse({
        status: 0,
        statusText: "Select a Task first",
        durationMs: 0,
        headers: {},
        body: "Repeater is fail-closed. Select the task that owns this target before sending a request.",
      });
      return;
    }
    setRepLoading(true);
    try {
      const res = await api.proxyRepeater({ task_id: attributionTaskID, raw: repRaw, url: repUrl });
      setRepResponse({
        status: res.status,
        statusText: res.status_text || (res.status === 200 ? "OK" : "Status " + res.status),
        durationMs: res.duration_ms,
        headers: res.headers,
        body: res.recording_error ? `${res.body}\n\n[Evidence warning] ${res.recording_error}` : res.body,
      });
    } catch (err) {
      setRepResponse({
        status: 0,
        statusText: "Repeater refused request",
        durationMs: 0,
        headers: {},
        body: `Error executing scoped request: ${String(err)}`,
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
    <div className="flex h-full min-h-0 flex-col bg-background text-foreground select-text">
      {/* Top Proxy Workbench Sub-Nav */}
      <div className="flex min-h-10 shrink-0 flex-wrap items-center justify-between gap-2 border-b border-border bg-card px-3 py-1.5 shadow-2xs">
        <div className="flex flex-wrap items-center gap-1.5">
          <div className="mr-2 flex items-center gap-1.5 text-xs font-bold text-foreground">
            <Shield className="size-4 text-primary" />
            <span className="tracking-wide">PROXY WORKBENCH</span>
          </div>

          {/* TAB 1: INTERCEPT */}
          <button
            type="button"
            onClick={() => setActiveTab("intercept")}
            className={`flex items-center gap-1.5 rounded-md px-2.5 py-1 font-mono text-xs transition-colors ${
              activeTab === "intercept"
                ? "bg-primary/10 text-primary border border-primary/30 font-semibold shadow-xs"
                : "text-muted-foreground hover:bg-muted hover:text-foreground"
            }`}
          >
            <Pause className="size-3.5 text-primary" />
            <span>Intercept</span>
            {interceptActive && interceptQueue.length > 0 && (
              <span className="ml-1 rounded-full bg-primary px-1.5 py-0.2 text-[9px] font-bold text-primary-foreground animate-pulse">
                {interceptQueue.length}
              </span>
            )}
          </button>

          {/* TAB 2: HTTP HISTORY */}
          <button
            type="button"
            onClick={() => setActiveTab("history")}
            className={`flex items-center gap-1.5 rounded-md px-2.5 py-1 font-mono text-xs transition-colors ${
              activeTab === "history"
                ? "bg-primary/10 text-primary border border-primary/30 font-semibold shadow-xs"
                : "text-muted-foreground hover:bg-muted hover:text-foreground"
            }`}
          >
            <Activity className="size-3.5" />
            <span>HTTP History</span>
            <span className="ml-1 rounded bg-muted px-1.5 py-0.2 text-[10px] text-muted-foreground">
              {trafficItems.length}
            </span>
          </button>

          {/* TAB 3: REPEATER */}
          <button
            type="button"
            onClick={() => setActiveTab("repeater")}
            className={`flex items-center gap-1.5 rounded-md px-2.5 py-1 font-mono text-xs transition-colors ${
              activeTab === "repeater"
                ? "bg-primary/10 text-primary border border-primary/30 font-semibold shadow-xs"
                : "text-muted-foreground hover:bg-muted hover:text-foreground"
            }`}
          >
            <Zap className="size-3.5" />
            <span>Repeater</span>
          </button>

          {/* TAB 4: SCOPE GATE */}
          <button
            type="button"
            onClick={() => setActiveTab("scope")}
            className={`flex items-center gap-1.5 rounded-md px-2.5 py-1 font-mono text-xs transition-colors ${
              activeTab === "scope"
                ? "bg-primary/10 text-primary border border-primary/30 font-semibold shadow-xs"
                : "text-muted-foreground hover:bg-muted hover:text-foreground"
            }`}
          >
            <ShieldCheck className="size-3.5" />
            <span>Scope Gate</span>
          </button>
        </div>

        {/* Proxy Status Badge */}
        <div className="flex items-center gap-2 font-mono text-[11px]">
          <label className="flex items-center gap-1 text-muted-foreground" htmlFor="proxy-attribution-task">
            <span>Task</span>
            <select
              id="proxy-attribution-task"
              value={attributionTaskID}
              onChange={(event) => void selectAttributionTask(event.target.value)}
              className="max-w-40 rounded border border-border bg-background px-1.5 py-0.5 text-foreground"
            >
              <option value="">Select task…</option>
              {tasks.map((task) => (
                <option key={task.id} value={task.id}>
                  {task.name || task.description || `Task ${task.id}`} · {task.id}
                </option>
              ))}
            </select>
          </label>
          {/* Attribution and proxy-wide counters are different facts: say each
            one exactly. The counters are engine-wide (all tasks), not scoped to
            the task selected above. */}
          <div className="flex flex-col items-end gap-0.5 font-mono text-[11px]">
            <span className="text-[10px] text-muted-foreground">
              {attributionTaskID ? `Attributing to Task ${attributionTaskID}` : "No attribution task"}
            </span>
            {/* The same marker the desktop browser gets from the proxy's 407
                challenge, for clients that can send it themselves (curl, an
                external browser). Without a task it is the plain URL: an empty
                marker is refused, so there is nothing useful to copy. */}
            <span className="flex items-center gap-1 text-[10px] text-muted-foreground">
              <code className="max-w-56 truncate" title={markedProxyURL}>
                {markedProxyURL}
              </code>
              <button
                type="button"
                className="rounded border border-border px-1 hover:text-foreground"
                onClick={() => {
                  void navigator.clipboard.writeText(markedProxyURL).then(() => {
                    setCopiedProxyURL(true);
                    window.setTimeout(() => setCopiedProxyURL(false), 1500);
                  });
                }}
              >
                {copiedProxyURL ? "Copied" : <Copy className="size-3" />}
              </button>
            </span>
            <span className="flex items-center gap-1.5 rounded-full border border-emerald-500/25 bg-emerald-500/10 px-2.5 py-0.5 text-emerald-600 dark:text-emerald-400 font-medium">
              <span className="size-2 rounded-full bg-emerald-500" />
              <span>
                {proxyStats.count} recorded · {proxyStats.blocked} blocked (all tasks)
              </span>
            </span>
          </div>
        </div>
      </div>

      {/* Main Body */}
      <div className="min-h-0 flex-1 overflow-hidden">
        {/* ========================================================= */}
        {/* TAB 0: LIVE INTERCEPT                                     */}
        {/* ========================================================= */}
        {activeTab === "intercept" && (
          <div className="flex h-full min-h-0 flex-col bg-background">
            {/* Intercept Control Bar */}
            <div className="flex min-h-11 shrink-0 flex-wrap items-center justify-between gap-2 border-b border-border bg-muted/40 px-3 py-1.5">
              <div className="flex flex-wrap items-center gap-2">
                {/* Master Intercept Toggle Button */}
                <button
                  type="button"
                  onClick={() => setInterceptActive((v) => !v)}
                  className={`flex items-center gap-2 rounded-md px-3 py-1.5 font-mono text-xs font-bold transition-all ${
                    interceptActive
                      ? "bg-primary text-primary-foreground shadow-sm shadow-primary/30 animate-pulse"
                      : "bg-muted text-muted-foreground hover:bg-muted/80 hover:text-foreground border border-border"
                  }`}
                >
                  <Pause className="size-3.5" />
                  <span>{interceptActive ? "INTERCEPT IS ON" : "INTERCEPT IS OFF"}</span>
                </button>

                {/* Queue Controls (Forward / Drop / To Repeater / AI Audit) */}
                {interceptActive && interceptQueue.length > 0 && (
                  <div className="flex flex-wrap items-center gap-1.5">
                    <button
                      type="button"
                      onClick={() => handleForwardIntercept(selectedInterceptId)}
                      className="flex items-center gap-1.5 rounded-md bg-emerald-600 hover:bg-emerald-700 px-3 py-1.5 font-mono text-xs font-semibold text-white transition-colors shadow-xs"
                      title="Forward request with any tampering"
                    >
                      <FastForward className="size-3.5" />
                      <span>Forward</span>
                    </button>

                    <button
                      type="button"
                      onClick={() => handleDropIntercept(selectedInterceptId)}
                      className="flex items-center gap-1.5 rounded-md bg-destructive hover:bg-destructive/90 px-3 py-1.5 font-mono text-xs font-semibold text-destructive-foreground transition-colors shadow-xs"
                      title="Drop and terminate request"
                    >
                      <Ban className="size-3.5" />
                      <span>Drop</span>
                    </button>

                    <button
                      type="button"
                      onClick={() => {
                        setRepMethod(tamperedMethod);
                        setRepUrl(tamperedUrl);
                        setRepRaw(tamperedRaw);
                        setActiveTab("repeater");
                      }}
                      className="flex items-center gap-1 rounded-md border border-border bg-card px-2.5 py-1.5 font-mono text-xs text-foreground hover:bg-muted transition-colors"
                      title="Clone intercepted request into Repeater"
                    >
                      <Zap className="size-3 text-primary" />
                      <span>To Repeater</span>
                    </button>

                    <button
                      type="button"
                      onClick={() => {
                        const prompt = `[INTERCEPTED REQUEST AUDIT]\nPlease audit this live intercepted HTTP request before forwarding:\n\n\`\`\`http\n${tamperedRaw}\n\`\`\`\nSuggest parameter tampering payloads and test vectors.`;
                        if (onSendToAgent) onSendToAgent(prompt);
                      }}
                      className="flex items-center gap-1 rounded-md border border-primary/30 bg-primary/10 px-2.5 py-1.5 font-mono text-xs text-primary hover:bg-primary/20 transition-colors"
                    >
                      <Bot className="size-3.5" />
                      <span>AI Audit</span>
                    </button>
                  </div>
                )}
              </div>

              {/* Intercept Filter Toggles */}
              <div className="flex flex-wrap items-center gap-3 font-mono text-xs text-muted-foreground">
                <label className="flex items-center gap-1.5 cursor-pointer hover:text-foreground">
                  <input
                    type="checkbox"
                    checked={onlyInScopeIntercept}
                    onChange={(e) => setOnlyInScopeIntercept(e.target.checked)}
                    className="accent-primary"
                  />
                  <span>Only In-Scope</span>
                </label>
                <label className="flex items-center gap-1.5 cursor-pointer hover:text-foreground">
                  <input
                    type="checkbox"
                    checked={ignoreStaticAssets}
                    onChange={(e) => setIgnoreStaticAssets(e.target.checked)}
                    className="accent-primary"
                  />
                  <span>Ignore Assets (.css/.js/.img)</span>
                </label>
              </div>
            </div>

            {/* Intercept Main Body */}
            {interceptActive ? (
              interceptQueue.length > 0 ? (
                <div className="flex h-full min-h-0 flex-col p-4 gap-3 bg-background overflow-y-auto">
                  {/* Request Endpoint Bar (Two-way Synced) */}
                  <div className="flex flex-wrap items-center gap-2">
                    <select
                      value={tamperedMethod}
                      onChange={(e) => handleTamperedMethodChange(e.target.value)}
                      className="h-8 rounded-md border border-border bg-background px-2.5 font-mono text-xs font-bold text-foreground outline-none focus:border-primary shadow-xs"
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
                      value={tamperedUrl}
                      onChange={(e) => handleTamperedUrlChange(e.target.value)}
                      placeholder="http://127.0.0.1:8080/api"
                      className="h-8 min-w-[240px] flex-1 rounded-md border border-border bg-background px-3 font-mono text-xs text-foreground outline-none focus:border-primary shadow-xs"
                    />
                  </div>

                  {/* Raw Request Stream (Burp Suite-style) */}
                  <div className="flex flex-1 min-h-[300px] flex-col rounded-lg border border-border bg-card shadow-xs overflow-hidden">
                    <div className="flex items-center justify-between border-b border-border bg-muted/30 px-3 py-1.5 text-[11px] font-semibold uppercase tracking-wider text-muted-foreground">
                      <span>Raw HTTP Request (Headers & Body)</span>
                      <span className="font-mono text-[10px] text-muted-foreground">
                        {tamperedRaw.split("\n").length} lines · {tamperedRaw.length} bytes
                      </span>
                    </div>
                    <textarea
                      value={tamperedRaw}
                      onChange={(e) => handleTamperedRawChange(e.target.value)}
                      placeholder="GET / HTTP/1.1\nHost: 127.0.0.1\n\n"
                      spellCheck={false}
                      className="flex-1 w-full resize-none bg-background p-3 font-mono text-xs leading-relaxed text-foreground outline-none border-0"
                    />
                  </div>
                </div>
              ) : (
                <div className="flex h-full flex-col items-center justify-center gap-2 font-mono text-muted-foreground">
                  <Pause className="size-8 text-primary animate-pulse" />
                  <div className="text-sm font-semibold text-foreground">Intercept is ON</div>
                  <div className="text-xs text-muted-foreground">
                    Waiting for requests passing through 127.0.0.1:8791...
                  </div>
                </div>
              )
            ) : (
              <div className="flex h-full flex-col items-center justify-center gap-3 font-mono text-muted-foreground p-6 text-center">
                <Play className="size-8 text-muted-foreground" />
                <div className="text-sm font-semibold text-foreground">No requests recorded yet</div>
                <div className="max-w-md text-xs text-muted-foreground">
                  Intercept is off, so nothing is paused for tampering. Requests the engine proxy captures appear in{" "}
                  <span className="text-foreground font-semibold">HTTP History</span>. Click{" "}
                  <span className="text-foreground font-bold">[INTERCEPT IS ON]</span> above to pause and tamper in
                  real-time.
                </div>
              </div>
            )}
          </div>
        )}

        {/* ========================================================= */}
        {/* TAB 1: HTTP HISTORY                                       */}
        {/* ========================================================= */}
        {activeTab === "history" && (
          <div className="flex h-full min-h-0 flex-col bg-background">
            {/* Filter Bar */}
            <div className="flex min-h-9 shrink-0 flex-wrap items-center justify-between gap-2 border-b border-border bg-muted/30 px-3 py-1">
              <div className="flex items-center gap-2 flex-1 min-w-[220px] max-w-md">
                <Search className="size-3.5 text-muted-foreground" />
                <input
                  type="text"
                  placeholder="Filter by host, path, status, method..."
                  value={filterQuery}
                  onChange={(e) => setFilterQuery(e.target.value)}
                  className="w-full bg-transparent font-mono text-xs text-foreground outline-none placeholder:text-muted-foreground"
                />
              </div>

              <div className="flex items-center gap-3">
                <label className="flex items-center gap-1.5 text-xs font-mono text-muted-foreground cursor-pointer hover:text-foreground">
                  <input
                    type="checkbox"
                    checked={inScopeOnly}
                    onChange={(e) => setInScopeOnly(e.target.checked)}
                    className="accent-primary"
                  />
                  <span>In-Scope Only</span>
                </label>

                <button
                  type="button"
                  onClick={fetchTraffic}
                  disabled={loadingHistory}
                  className="flex items-center gap-1 rounded-md border border-border bg-background px-2.5 py-1 font-mono text-[11px] text-muted-foreground hover:text-foreground transition-colors"
                >
                  <RefreshCw className={`size-3 ${loadingHistory ? "animate-spin" : ""}`} />
                  <span>Refresh</span>
                </button>
              </div>
            </div>

            {/* Split View: Table on top, Inspector on bottom */}
            <div className="grid h-full min-h-0 grid-rows-[45%_55%] divide-y divide-border">
              {/* Traffic Table */}
              <div className="overflow-y-auto bg-card">
                <table className="w-full text-left font-mono text-xs">
                  <thead className="sticky top-0 bg-muted/80 text-[10px] text-muted-foreground uppercase tracking-wider backdrop-blur-xs border-b border-border">
                    <tr>
                      <th className="px-3 py-1.5">#</th>
                      <th className="px-3 py-1.5">Method</th>
                      <th className="px-3 py-1.5">Host</th>
                      <th className="px-3 py-1.5">Path</th>
                      <th className="px-3 py-1.5">Status</th>
                      <th className="px-3 py-1.5">Duration</th>
                      <th className="px-3 py-1.5">Scope</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-border/60">
                    {filteredTraffic.map((t, idx) => {
                      const isSelected = selectedExchange?.id === t.id;
                      const isBlocked = t.status === 403;
                      return (
                        <tr
                          key={t.id || idx}
                          onClick={() => setSelectedExchange(t)}
                          className={`cursor-pointer transition-colors ${
                            isSelected
                              ? "bg-primary/15 text-foreground font-medium"
                              : "hover:bg-muted/50 text-foreground"
                          }`}
                        >
                          <td className="px-3 py-1.5 text-muted-foreground">{idx + 1}</td>
                          <td className="px-3 py-1.5">
                            <span
                              className={`rounded px-1.5 py-0.5 text-[10px] font-bold ${
                                t.method === "GET"
                                  ? "bg-blue-500/15 text-blue-600 dark:text-blue-400"
                                  : t.method === "POST"
                                    ? "bg-emerald-500/15 text-emerald-600 dark:text-emerald-400"
                                    : t.method === "PUT"
                                      ? "bg-amber-500/15 text-amber-600 dark:text-amber-400"
                                      : "bg-red-500/15 text-red-600 dark:text-red-400"
                              }`}
                            >
                              {t.method}
                            </span>
                          </td>
                          <td className="px-3 py-1.5 font-medium">{t.host}</td>
                          <td className="px-3 py-1.5 max-w-[220px] truncate text-muted-foreground">
                            {t.path || t.url || "/"}
                          </td>
                          <td className="px-3 py-1.5">
                            <span
                              className={`rounded px-1.5 py-0.5 text-[10px] font-semibold ${
                                t.status < 300
                                  ? "text-emerald-600 dark:text-emerald-400"
                                  : t.status < 400
                                    ? "text-blue-600 dark:text-blue-400"
                                    : isBlocked
                                      ? "text-red-600 dark:text-red-400 font-bold"
                                      : "text-amber-600 dark:text-amber-400"
                              }`}
                            >
                              {t.status}
                            </span>
                          </td>
                          <td className="px-3 py-1.5 text-muted-foreground">{t.duration_ms ?? 0}ms</td>
                          <td className="px-3 py-1.5">
                            {isBlocked ? (
                              <span className="flex items-center gap-1 text-[10px] text-red-600 dark:text-red-400 font-semibold">
                                <ShieldAlert className="size-3" /> BLOCKED
                              </span>
                            ) : (
                              <span className="flex items-center gap-1 text-[10px] text-emerald-600 dark:text-emerald-400 font-semibold">
                                <CheckCircle2 className="size-3" /> IN-SCOPE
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
              <div className="flex h-full min-h-0 flex-col bg-background">
                {/* Inspector Header Actions */}
                <div className="flex min-h-8 shrink-0 flex-wrap items-center justify-between gap-1.5 border-b border-border bg-muted/30 px-3 py-1">
                  <span className="font-mono text-[11px] text-muted-foreground truncate max-w-[400px]">
                    {selectedExchange
                      ? `${selectedExchange.method} ${selectedExchange.url || `${selectedExchange.scheme || "http"}://${selectedExchange.host}${selectedExchange.path || ""}`}`
                      : "Select a request from history"}
                  </span>

                  {selectedExchange && (
                    <div className="flex flex-wrap items-center gap-1.5">
                      <button
                        type="button"
                        onClick={() => sendToRepeater(selectedExchange, selectedDetail)}
                        className="flex items-center gap-1 rounded-md border border-border bg-card px-2.5 py-1 font-mono text-[11px] text-foreground hover:bg-primary/10 hover:text-primary transition-colors"
                        title="Send this request to Repeater tab"
                      >
                        <Zap className="size-3 text-primary" />
                        <span>Send to Repeater</span>
                      </button>

                      <button
                        type="button"
                        onClick={() => sendToAgent(selectedExchange, selectedDetail)}
                        className="flex items-center gap-1 rounded-md border border-primary/30 bg-primary/10 px-2.5 py-1 font-mono text-[11px] text-primary hover:bg-primary/20 transition-colors"
                        title="Analyze request & response with AI Agent"
                      >
                        <Bot className="size-3" />
                        <span>AI Vulnerability Audit</span>
                      </button>

                      {onNavigateBrowser && (
                        <button
                          type="button"
                          onClick={() =>
                            onNavigateBrowser(
                              selectedExchange.url ||
                                `${selectedExchange.scheme || "http"}://${selectedExchange.host}${selectedExchange.path || ""}`,
                            )
                          }
                          className="flex items-center gap-1 rounded-md border border-border bg-card px-2.5 py-1 font-mono text-[11px] text-muted-foreground hover:text-foreground transition-colors"
                          title="Open URL in proxied browser"
                        >
                          <Globe className="size-3" />
                          <span>Browser</span>
                        </button>
                      )}
                    </div>
                  )}
                </div>

                {/* Split Request / Response Panes */}
                <div className="grid h-full min-h-0 grid-cols-1 md:grid-cols-2 divide-y md:divide-y-0 md:divide-x divide-border font-mono text-xs">
                  {/* Left: Request */}
                  <div className="flex h-full min-h-0 flex-col overflow-y-auto p-3 bg-card">
                    <div className="mb-2 text-[10px] font-bold uppercase tracking-wider text-muted-foreground">
                      HTTP Request Headers & Body
                    </div>
                    {loadingDetail ? (
                      <div className="flex h-32 items-center justify-center text-muted-foreground">
                        <Loader2 className="size-4 animate-spin" />
                      </div>
                    ) : selectedDetail ? (
                      <pre className="whitespace-pre-wrap text-foreground font-mono leading-relaxed">
                        {selectedDetail.req ||
                          `${selectedDetail.method || "GET"} ${selectedDetail.path || "/"} HTTP/1.1\n` +
                            Object.entries(selectedDetail.request_headers || {})
                              .map(([k, v]) => `${k}: ${v}`)
                              .join("\n") +
                            (selectedDetail.request_body ? `\n\n${selectedDetail.request_body}` : "")}
                      </pre>
                    ) : (
                      <div className="text-muted-foreground">No request selected</div>
                    )}
                  </div>

                  {/* Right: Response */}
                  <div className="flex h-full min-h-0 flex-col overflow-y-auto p-3 bg-card">
                    <div className="mb-2 flex items-center justify-between text-[10px] font-bold uppercase tracking-wider text-muted-foreground">
                      <span>HTTP Response</span>
                      {selectedDetail && (
                        <span className="text-emerald-600 dark:text-emerald-400 font-semibold">
                          Status {selectedDetail.status ?? 200} ({selectedDetail.duration_ms ?? 0}ms)
                        </span>
                      )}
                    </div>
                    {loadingDetail ? (
                      <div className="flex h-32 items-center justify-center text-muted-foreground">
                        <Loader2 className="size-4 animate-spin" />
                      </div>
                    ) : selectedDetail ? (
                      <pre className="whitespace-pre-wrap text-foreground font-mono leading-relaxed">
                        {selectedDetail.resp ||
                          `HTTP/1.1 ${selectedDetail.status || 200}\n` +
                            Object.entries(selectedDetail.response_headers || {})
                              .map(([k, v]) => `${k}: ${v}`)
                              .join("\n") +
                            (selectedDetail.response_body ? `\n\n${selectedDetail.response_body}` : "")}
                      </pre>
                    ) : (
                      <div className="text-muted-foreground">No response available</div>
                    )}
                  </div>
                </div>
              </div>
            </div>
          </div>
        )}

        {/* ========================================================= */}
        {/* TAB 2: REPEATER (Burp Suite-style Raw Stream)             */}
        {/* ========================================================= */}
        {activeTab === "repeater" && (
          <div className="flex h-full min-h-0 flex-col bg-background">
            {/* Repeater Target Bar (Two-way Synced) */}
            <div className="flex min-h-11 shrink-0 flex-wrap items-center gap-2 border-b border-border bg-muted/40 px-3 py-1.5 shadow-2xs">
              <select
                value={repMethod}
                onChange={(e) => handleRepMethodChange(e.target.value)}
                className="h-8 rounded-md border border-border bg-background px-2.5 font-mono text-xs font-bold text-foreground outline-none focus:border-primary shadow-xs"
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
                onChange={(e) => handleRepUrlChange(e.target.value)}
                placeholder="http://127.0.0.1:8790/api/health"
                className="h-8 min-w-[220px] flex-1 rounded-md border border-border bg-background px-3 font-mono text-xs text-foreground outline-none focus:border-primary shadow-xs"
              />

              <button
                type="button"
                onClick={handleExecuteRepeater}
                disabled={repLoading}
                className="flex h-8 items-center gap-1.5 rounded-md bg-primary px-4 font-mono text-xs font-semibold text-primary-foreground hover:bg-primary/90 transition-colors disabled:opacity-50 shadow-xs"
              >
                {repLoading ? <Loader2 className="size-3.5 animate-spin" /> : <Play className="size-3.5" />}
                <span>Send</span>
              </button>

              {repResponse && (
                <button
                  type="button"
                  onClick={() => {
                    const prompt = `[REPEATER PAYLOAD AUDIT]\nMethod: ${repMethod}\nURL: ${repUrl}\nStatus: ${repResponse.status}\nRequest:\n\`\`\`http\n${repRaw}\n\`\`\`\nResponse Body:\n\`\`\`\n${repResponse.body.slice(0, 1500)}\n\`\`\`\nAnalyze if the target application accepted the payload or exposed any flaw.`;
                    if (onSendToAgent) onSendToAgent(prompt);
                  }}
                  className="flex h-8 items-center gap-1 rounded-md border border-primary/30 bg-primary/10 px-3 font-mono text-xs text-primary hover:bg-primary/20 transition-colors"
                >
                  <Bot className="size-3.5" />
                  <span>Audit with AI</span>
                </button>
              )}
            </div>

            {/* Split View: Raw Request Editor (Left) & Response (Right) */}
            <div className="grid h-full min-h-0 grid-cols-1 lg:grid-cols-2 divide-y lg:divide-y-0 lg:divide-x divide-border">
              {/* Left: Burp-Style Raw Request Editor */}
              <div className="flex h-full min-h-0 flex-col bg-card">
                <div className="flex items-center justify-between border-b border-border bg-muted/30 px-3 py-1.5 text-[11px] font-semibold uppercase tracking-wider text-muted-foreground">
                  <span>Raw Request (Editable · Headers + Body)</span>
                  <span className="font-mono text-[10px] text-muted-foreground">
                    {repRaw.split("\n").length} lines · {repRaw.length} bytes
                  </span>
                </div>
                <textarea
                  value={repRaw}
                  onChange={(e) => handleRepRawChange(e.target.value)}
                  placeholder="GET /api/health HTTP/1.1\nHost: 127.0.0.1:8790\n\n"
                  spellCheck={false}
                  className="flex-1 w-full resize-none bg-background p-3 font-mono text-xs leading-relaxed text-foreground outline-none border-0"
                />
              </div>

              {/* Right: Response Viewer */}
              <div className="flex h-full min-h-0 flex-col bg-card overflow-y-auto">
                <div className="flex items-center justify-between border-b border-border bg-muted/30 px-3 py-1.5 text-[11px] font-semibold uppercase tracking-wider text-muted-foreground">
                  <span>Response</span>
                  {repResponse && (
                    <span
                      className={`font-semibold ${
                        repResponse.status < 400
                          ? "text-emerald-600 dark:text-emerald-400"
                          : "text-amber-600 dark:text-amber-400"
                      }`}
                    >
                      {repResponse.status} {repResponse.statusText} ({repResponse.durationMs}ms)
                    </span>
                  )}
                </div>

                <div className="flex-1 p-3 overflow-y-auto">
                  {repLoading ? (
                    <div className="flex h-64 items-center justify-center text-muted-foreground">
                      <Loader2 className="size-6 animate-spin" />
                    </div>
                  ) : repResponse ? (
                    <pre className="whitespace-pre-wrap font-mono text-xs leading-relaxed text-foreground">
                      {`HTTP/1.1 ${repResponse.status} ${repResponse.statusText}\n`}
                      {Object.entries(repResponse.headers)
                        .map(([k, v]) => `${k}: ${v}`)
                        .join("\n")}
                      {`\n\n${repResponse.body}`}
                    </pre>
                  ) : (
                    <div className="flex h-64 items-center justify-center font-mono text-xs text-muted-foreground">
                      Click [Send] to execute request
                    </div>
                  )}
                </div>
              </div>
            </div>
          </div>
        )}

        {/* ========================================================= */}
        {/* TAB 3: SCOPE GATE                                         */}
        {/* ========================================================= */}
        {activeTab === "scope" && (
          <div className="flex h-full min-h-0 flex-col p-6 max-w-4xl mx-auto space-y-6 overflow-y-auto bg-background text-foreground">
            <div>
              <h2 className="text-sm font-bold text-foreground flex items-center gap-2">
                <ShieldCheck className="size-4 text-primary" />
                Hard Scope Gate Boundary
              </h2>
              <p className="mt-1 text-xs text-muted-foreground leading-relaxed">
                VirusAI enforces fail-closed scope rules directly inside the proxy (
                <code className="text-foreground">traffic/scope_gate.go</code>). Any request to a host outside the
                authorized boundary is immediately blocked with HTTP 403 before any socket dial or data egress occurs.
              </p>
            </div>

            {/* Scope Entry Form */}
            <div className="rounded-lg border border-border bg-card p-4 shadow-xs">
              <div className="text-xs font-semibold text-foreground mb-2">Add Target Root or Allowed Subnet</div>
              <div className="flex gap-2">
                <input
                  type="text"
                  placeholder="e.g. localhost or 127.0.0.1/24"
                  value={newDomain}
                  onChange={(e) => setNewDomain(e.target.value)}
                  className="flex-1 rounded-md border border-border bg-background px-3 py-1.5 font-mono text-xs text-foreground outline-none focus:border-primary shadow-xs"
                />
                <button
                  type="button"
                  onClick={() => {
                    if (newDomain.trim() && !scopeDomains.includes(newDomain.trim())) {
                      setScopeDomains((prev) => [...prev, newDomain.trim()]);
                      setNewDomain("");
                    }
                  }}
                  className="rounded-md bg-primary px-4 py-1.5 font-mono text-xs font-semibold text-primary-foreground hover:bg-primary/90 transition-colors shadow-xs"
                >
                  Add Scope
                </button>
              </div>
            </div>

            {/* Active Allowed Roots List */}
            <div className="rounded-lg border border-border bg-card p-4 shadow-xs">
              <div className="text-xs font-semibold text-foreground mb-3">
                Enforced Scope Targets ({scopeDomains.length})
              </div>
              <div className="space-y-2">
                {scopeDomains.map((dom) => (
                  <div
                    key={dom}
                    className="flex items-center justify-between rounded-md border border-border bg-muted/40 px-3 py-2 font-mono text-xs"
                  >
                    <div className="flex items-center gap-2 text-foreground">
                      <CheckCircle2 className="size-3.5 text-emerald-600 dark:text-emerald-400" />
                      <span>{dom}</span>
                    </div>
                    <button
                      type="button"
                      onClick={() => setScopeDomains((prev) => prev.filter((d) => d !== dom))}
                      className="text-muted-foreground hover:text-destructive transition-colors"
                      title="Remove domain from scope"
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

"use client";

import * as React from "react";
import Link from "next/link";
import {
  Bot,
  ExternalLink,
  FolderOpen,
  Globe,
  Plus,
  SquareTerminal,
  X,
} from "lucide-react";
import { Group as PanelGroup, Panel, Separator as PanelResizeHandle } from "react-resizable-panels";

import { AgentPane } from "@/components/ide/agent-pane";
import { BrowserPane } from "@/components/ide/browser-pane";
import { FilesPane } from "@/components/ide/files-pane";
import { FindingsHub } from "@/components/ide/findings-hub";
import { TerminalView } from "@/components/ide/terminal-pane";
import { ProjectSwitcher } from "@/components/project/project-switcher";
import { useOmniAgentStore } from "@/stores/omni-agent-store";
import { api as backendApi } from "@/lib/api";
import { bridge, type AppInfo } from "@/lib/virusai";
import type { Finding, Task } from "@/lib/types";

type PlatformView = "ide" | "findings" | "tasks" | "dashboard";

function detach(kind: string, extra: string): void {
  const url = `${window.location.pathname}?pane=${kind}${extra ? `&${extra}` : ""}`;
  window.open(url, "_blank", "width=1100,height=800");
}

export function IdeShell() {
  const api = bridge();
  const [info, setInfo] = React.useState<AppInfo | null>(null);
  const [standalone, setStandalone] = React.useState<string>("");

  // Platform View (Unifying IDE & Console in one shell)
  const [activePlatformView, setActivePlatformView] = React.useState<PlatformView>("ide");

  // Workspace Pane Visibility Toggles (Files, Terminal, Browser, AI Agent)
  const [showFiles, setShowFiles] = React.useState(true);
  const [showTerminal, setShowTerminal] = React.useState(false);
  const [showBrowser, setShowBrowser] = React.useState(false);
  const [showAgent, setShowAgent] = React.useState(false);

  // Terminal & Browser Tabs State
  const [terminalTabs, setTerminalTabs] = React.useState<{ id: string; profile: string; label: string }[]>([
    { id: "term-1", profile: "powershell", label: "PowerShell" },
  ]);
  const [activeTerminalTab, setActiveTerminalTab] = React.useState("term-1");
  const [pendingTerminalCmd, setPendingTerminalCmd] = React.useState("");

  const [browserTabs, setBrowserTabs] = React.useState<{ id: string; url: string; label: string }[]>([
    { id: "browser-1", url: "http://127.0.0.1:8791", label: "Proxy Gateway" },
  ]);
  const [activeBrowserTab, setActiveBrowserTab] = React.useState("browser-1");

  // Quick Console Bottom Drawer inside IDE
  const [showConsoleDrawer, setShowConsoleDrawer] = React.useState(false);

  // Theme Management (Light / Dark Mode toggle)
  const [isDark, setIsDark] = React.useState(true);

  React.useEffect(() => {
    if (typeof document !== "undefined") {
      const hasDark = document.documentElement.classList.contains("dark");
      setIsDark(hasDark);
    }
  }, []);

  const toggleTheme = () => {
    const nextDark = !isDark;
    setIsDark(nextDark);
    if (typeof document !== "undefined") {
      document.documentElement.classList.toggle("dark", nextDark);
      document.documentElement.setAttribute("data-theme-mode", nextDark ? "dark" : "light");
      document.documentElement.style.colorScheme = nextDark ? "dark" : "light";
      try {
        localStorage.setItem("theme_mode", nextDark ? "dark" : "light");
        document.cookie = `theme_mode=${nextDark ? "dark" : "light"}; path=/; max-age=31536000`;
      } catch {
        // silent
      }
    }
  };

  // Cross-pane & Inter-component Context
  const [activeFilePath, setActiveFilePath] = React.useState("");
  const [activeFileContent, setActiveFileContent] = React.useState("");
  const [activeBrowserUrl, setActiveBrowserUrl] = React.useState("http://127.0.0.1:8791");
  const [terminalBuffer, setTerminalBuffer] = React.useState("");
  const [agentInjectedPrompt, setAgentInjectedPrompt] = React.useState("");

  // One-way push to Omni Agent store (no subscriber loop)
  React.useEffect(() => {
    useOmniAgentStore.getState().setTerminalBuffer(terminalBuffer);
  }, [terminalBuffer]);

  React.useEffect(() => {
    useOmniAgentStore.getState().setBrowserContext(activeBrowserUrl);
  }, [activeBrowserUrl]);

  React.useEffect(() => {
    useOmniAgentStore.getState().setFileContext(activeFilePath, activeFileContent);
  }, [activeFilePath, activeFileContent]);

  // Durable Project / Task Management
  const [tasks, setTasks] = React.useState<Task[]>([]);
  const [activeTaskId, setActiveTaskId] = React.useState<string>("");

  React.useEffect(() => {
    void backendApi
      .tasks()
      .then((res) => {
        if (res?.tasks) {
          setTasks(res.tasks);
          setActiveTaskId(res.active || (res.tasks[0]?.id ? String(res.tasks[0].id) : ""));
        }
      })
      .catch(() => undefined);
  }, []);

  const handleSwitchProject = async (newId: string) => {
    setActiveTaskId(newId);
    try {
      await backendApi.setActive(newId);
    } catch {
      // silent
    }
  };

  // A detached window renders exactly one pane.
  React.useEffect(() => {
    const params = new URLSearchParams(window.location.search);
    setStandalone(params.get("pane") ?? "");
  }, []);

  React.useEffect(() => {
    if (!api) return;
    void api.app.info().then(setInfo);
  }, [api]);

  // Keyboard Shortcuts for Toggles & Views
  React.useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      // Platform Views: Ctrl+1 (IDE), Ctrl+2 (Findings), Ctrl+3 (Tasks), Ctrl+4 (Dashboard)
      if ((e.ctrlKey || e.metaKey) && e.key === "1") {
        e.preventDefault();
        setActivePlatformView("ide");
      } else if ((e.ctrlKey || e.metaKey) && e.key === "2") {
        e.preventDefault();
        setActivePlatformView("findings");
      } else if ((e.ctrlKey || e.metaKey) && e.key === "3") {
        e.preventDefault();
        setActivePlatformView("tasks");
      } else if ((e.ctrlKey || e.metaKey) && e.key === "4") {
        e.preventDefault();
        setActivePlatformView("dashboard");
      }
      // Pane Toggles
      else if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === "b" && !e.shiftKey) {
        e.preventDefault();
        togglePane("files");
      } else if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === "j") {
        e.preventDefault();
        togglePane("terminal");
      } else if ((e.ctrlKey || e.metaKey) && e.shiftKey && e.key.toLowerCase() === "b") {
        e.preventDefault();
        togglePane("browser");
      } else if ((e.ctrlKey || e.metaKey) && e.shiftKey && e.key.toLowerCase() === "a") {
        e.preventDefault();
        togglePane("agent");
      } else if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === "h") {
        e.preventDefault();
        setShowConsoleDrawer((v) => !v);
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  });

  const togglePane = (pane: "files" | "terminal" | "browser" | "agent") => {
    const activeCount =
      (showFiles ? 1 : 0) +
      (showTerminal ? 1 : 0) +
      (showBrowser ? 1 : 0) +
      (showAgent ? 1 : 0);

    if (pane === "files") {
      if (showFiles && activeCount <= 1) return;
      setShowFiles((v) => !v);
    } else if (pane === "terminal") {
      if (showTerminal && activeCount <= 1) return;
      setShowTerminal((v) => !v);
      if (!showTerminal && terminalTabs.length === 0) {
        setTerminalTabs([{ id: "term-1", profile: "powershell", label: "PowerShell" }]);
        setActiveTerminalTab("term-1");
      }
    } else if (pane === "browser") {
      if (showBrowser && activeCount <= 1) return;
      setShowBrowser((v) => !v);
      if (!showBrowser && browserTabs.length === 0) {
        setBrowserTabs([{ id: "browser-1", url: "http://127.0.0.1:8791", label: "Proxy Gateway" }]);
        setActiveBrowserTab("browser-1");
      }
    } else if (pane === "agent") {
      if (showAgent && activeCount <= 1) return;
      setShowAgent((v) => !v);
    }
  };

  const handleRunInTerminal = React.useCallback((cmd: string) => {
    setActivePlatformView("ide");
    setShowTerminal(true);
    setPendingTerminalCmd(cmd);
    const handler = useOmniAgentStore.getState().runTerminalHandler;
    if (handler) {
      handler(cmd);
    }
  }, []);

  const handleNavigateBrowser = React.useCallback(
    (targetUrl: string) => {
      setActivePlatformView("ide");
      setShowBrowser(true);
      setActiveBrowserUrl(targetUrl);
      setBrowserTabs((prev) => {
        const exists = prev.find((t) => t.id === activeBrowserTab);
        if (exists) {
          return prev.map((t) =>
            t.id === activeBrowserTab
              ? { ...t, url: targetUrl, label: targetUrl.replace(/^https?:\/\//i, "").slice(0, 16) || "Browser" }
              : t,
          );
        }
        return [
          ...prev,
          {
            id: `browser-${Date.now()}`,
            url: targetUrl,
            label: targetUrl.replace(/^https?:\/\//i, "").slice(0, 16) || "Browser",
          },
        ];
      });
      const handler = useOmniAgentStore.getState().navigateBrowserHandler;
      if (handler) {
        handler(targetUrl);
      }
    },
    [activeBrowserTab],
  );

  const handleSendToAgent = (promptText: string) => {
    setActivePlatformView("ide");
    setShowAgent(true);
    setAgentInjectedPrompt(promptText);
  };

  const handleCreatePocNote = async (finding: Finding) => {
    if (!api) return;
    const findingName = finding.name || finding.vulnclass || "finding";
    const safeName = findingName.replace(/[^a-zA-Z0-9_-]/g, "_").toLowerCase().slice(0, 30);
    const notePath = `notes/findings/poc-${safeName}.md`;
    const noteContent = `# Proof of Concept: ${findingName}\n\n**Severity:** ${finding.severity.toUpperCase()}\n**Target Domain:** \`${
      finding.domain || "target.com"
    }\`\n**Target URL:** \`${finding.url || ""}\`\n**Discovered:** ${new Date().toLocaleDateString()}\n\n## 1. Vulnerability Summary\n${
      finding.description || "Describe the vulnerability here."
    }\n\n## 2. Exploitation Steps\n\`\`\`http\n${
      finding.poc || "GET / HTTP/1.1\nHost: target.com"
    }\n\`\`\`\n\n## 3. Impact Assessment\n- Unauthorized data access or manipulation.\n\n## 4. Remediation Guidance\n- Validate and sanitize input.\n- Implement strict access controls.\n`;

    try {
      await api.fs.write(notePath, noteContent);
      setActiveFilePath(notePath);
      setActiveFileContent(noteContent);
      setActivePlatformView("ide");
      setShowFiles(true);
    } catch {
      setActivePlatformView("ide");
      setShowFiles(true);
    }
  };

  // 1. Files & Editor Pane
  const filesPane = (
    <Pane
      title="files & editor"
      actions={
        <IconButton title="Open in its own window" onClick={() => detach("files", "")}>
          <ExternalLink className="h-3 w-3" />
        </IconButton>
      }
      tabs={[]}
      activeTab=""
      onSelect={() => undefined}
    >
      <FilesPane
        onRunInTerminal={handleRunInTerminal}
        onActiveFileChange={(path, content) => {
          setActiveFilePath(path);
          setActiveFileContent(content);
        }}
      />
    </Pane>
  );

  // 2. Terminal Pane
  const addTerminalTab = (profile = "powershell") => {
    const id = `term-${Date.now()}`;
    setTerminalTabs((prev) => [...prev, { id, profile, label: profile === "powershell" ? "PowerShell" : profile }]);
    setActiveTerminalTab(id);
  };

  const closeTerminalTab = (id: string) => {
    if (terminalTabs.length <= 1) {
      setShowTerminal(false);
      return;
    }
    const next = terminalTabs.filter((t) => t.id !== id);
    setTerminalTabs(next);
    if (activeTerminalTab === id) {
      setActiveTerminalTab(next[next.length - 1].id);
    }
  };

  const terminalPane = (
    <Pane
      title="Terminal"
      actions={
        <>
          <IconButton title="New Terminal Tab" onClick={() => addTerminalTab()}>
            <Plus className="h-3 w-3" />
          </IconButton>
          <IconButton title="Open in its own window" onClick={() => detach("terminal", "")}>
            <ExternalLink className="h-3 w-3" />
          </IconButton>
        </>
      }
      tabs={terminalTabs.map((t) => ({
        id: t.id,
        label: t.label,
        onClose: () => closeTerminalTab(t.id),
      }))}
      activeTab={activeTerminalTab}
      onSelect={setActiveTerminalTab}
    >
      <div className="relative h-full w-full">
        {terminalTabs.map((tab) => (
          <div key={tab.id} className={activeTerminalTab === tab.id ? "h-full w-full" : "hidden"}>
            <TerminalView
              profile={tab.profile}
              pendingCommand={pendingTerminalCmd}
              onCommandExecuted={() => setPendingTerminalCmd("")}
            />
          </div>
        ))}
        {terminalTabs.length === 0 && (
          <div className="flex h-full items-center justify-center text-xs text-muted-foreground">
            No terminal session open
          </div>
        )}
      </div>
    </Pane>
  );

  // 3. Security Browser Pane (Proxied on :8791)
  const addBrowserTab = () => {
    const id = `browser-${Date.now()}`;
    const newTab = { id, url: "http://127.0.0.1:8791", label: "Proxy Gateway" };
    setBrowserTabs((prev) => [...prev, newTab]);
    setActiveBrowserTab(id);
  };

  const closeBrowserTab = (id: string) => {
    if (browserTabs.length <= 1) {
      setShowBrowser(false);
      return;
    }
    const next = browserTabs.filter((t) => t.id !== id);
    setBrowserTabs(next);
    if (activeBrowserTab === id) {
      setActiveBrowserTab(next[next.length - 1].id);
    }
  };

  const browserPane = (
    <Pane
      title="Browser (:8791)"
      actions={
        <>
          <IconButton title="New Browser Tab" onClick={addBrowserTab}>
            <Plus className="h-3 w-3" />
          </IconButton>
          <IconButton title="Open in its own window" onClick={() => detach("browser", "")}>
            <ExternalLink className="h-3 w-3" />
          </IconButton>
        </>
      }
      tabs={browserTabs.map((t) => ({
        id: t.id,
        label: t.label,
        onClose: () => closeBrowserTab(t.id),
      }))}
      activeTab={activeBrowserTab}
      onSelect={setActiveBrowserTab}
    >
      <div className="relative h-full w-full">
        {browserTabs.map((tab) => (
          <div key={tab.id} className={activeBrowserTab === tab.id ? "h-full w-full" : "hidden"}>
            <BrowserPane
              tabId={tab.id}
              active={activeBrowserTab === tab.id}
              initialUrl={tab.url}
              visible={showBrowser && activePlatformView === "ide"}
              onUrlChange={(url) => {
                setActiveBrowserUrl(url);
                setBrowserTabs((prev) =>
                  prev.map((t) =>
                    t.id === tab.id
                      ? { ...t, url, label: url.replace(/^https?:\/\//i, "").slice(0, 16) || "Browser" }
                      : t,
                  ),
                );
              }}
            />
          </div>
        ))}
        {browserTabs.length === 0 && (
          <div className="flex h-full items-center justify-center text-xs text-muted-foreground">
            No browser tab open
          </div>
        )}
      </div>
    </Pane>
  );

  // 4. AI Attack Agent Pane
  const agentPane = (
    <Pane
      title="AI Attack Agent"
      actions={
        <IconButton title="Open in its own window" onClick={() => detach("agent", "")}>
          <ExternalLink className="h-3 w-3" />
        </IconButton>
      }
      tabs={[]}
      activeTab=""
      onSelect={() => undefined}
    >
      <AgentPane
        terminalBuffer={terminalBuffer}
        activeBrowserUrl={activeBrowserUrl}
        activeFilePath={activeFilePath}
        activeFileContent={activeFileContent}
        injectedPrompt={agentInjectedPrompt}
        activeTaskId={activeTaskId}
        onRunTerminalCommand={handleRunInTerminal}
        onNavigateBrowser={handleNavigateBrowser}
      />
    </Pane>
  );

  // Active Panes (Files, Terminal, Browser, AI Agent)
  const activePanes = [
    showFiles && { id: "files", pane: filesPane },
    showTerminal && { id: "terminal", pane: terminalPane },
    showBrowser && { id: "browser", pane: browserPane },
    showAgent && { id: "agent", pane: agentPane },
  ].filter(Boolean) as { id: string; pane: React.ReactNode }[];

  const paneCount = activePanes.length;
  const defaultSize = `${Math.floor(100 / Math.max(1, paneCount))}%`;
  const minSize = `${Math.max(15, Math.floor(80 / Math.max(1, paneCount)))}%`;

  return (
    <div className="flex h-full w-full flex-col bg-background text-foreground transition-colors duration-150">
      {/* ============================================================== */}
      {/* UNIFIED WORKSPACE TOOLBAR (FOCUSED SEC IDE)                    */}
      {/* ============================================================== */}
      <header className="flex h-10 shrink-0 items-center justify-between border-b border-border bg-card/60 backdrop-blur-xs px-3">
        <div className="flex items-center gap-2">
          {/* Active Project Switcher */}
          <ProjectSwitcher onProjectChange={(p) => setActiveTaskId(String(p.id))} />

          {/* Panes Toggles */}
          <div className="flex items-center gap-1 border-l border-border pl-2">
            <span className="text-[10px] font-mono uppercase tracking-wider text-muted-foreground mr-1">Panes:</span>

            {/* Pane 1: Files */}
            <button
              type="button"
              onClick={() => togglePane("files")}
              className={`flex items-center gap-1 rounded px-2 py-0.5 font-mono text-[10px] transition-all ${
                showFiles
                  ? "bg-primary/20 text-foreground font-semibold border border-primary/50"
                  : "text-muted-foreground hover:text-foreground"
              }`}
              title="Toggle Files & Editor (Ctrl+B)"
            >
              <FolderOpen className="h-3 w-3" />
              <span>Files</span>
            </button>

            {/* Pane 2: Terminal */}
            <button
              type="button"
              onClick={() => togglePane("terminal")}
              className={`flex items-center gap-1 rounded px-2 py-0.5 font-mono text-[10px] transition-all ${
                showTerminal
                  ? "bg-primary/20 text-foreground font-semibold border border-primary/50"
                  : "text-muted-foreground hover:text-foreground"
              }`}
              title="Toggle Terminal (Ctrl+J)"
            >
              <SquareTerminal className="h-3 w-3" />
              <span>Terminal</span>
            </button>

            {/* Pane 3: Browser */}
            <button
              type="button"
              onClick={() => togglePane("browser")}
              className={`flex items-center gap-1 rounded px-2 py-0.5 font-mono text-[10px] transition-all ${
                showBrowser
                  ? "bg-primary/20 text-foreground font-semibold border border-primary/50"
                  : "text-muted-foreground hover:text-foreground"
              }`}
              title="Toggle Security Browser (Ctrl+Shift+B)"
            >
              <Globe className="h-3 w-3 text-blue-400" />
              <span>Browser</span>
            </button>

            {/* Pane 4: AI Agent */}
            <button
              type="button"
              onClick={() => togglePane("agent")}
              className={`flex items-center gap-1 rounded px-2 py-0.5 font-mono text-[10px] transition-all ${
                showAgent
                  ? "bg-primary/20 text-foreground font-semibold border border-primary/50"
                  : "text-muted-foreground hover:text-foreground"
              }`}
              title="Toggle In-IDE AI Agent (Ctrl+Shift+A)"
            >
              <Bot className="h-3 w-3 text-[#ff667a]" />
              <span>AI Agent</span>
            </button>
          </div>
        </div>

        {/* Right Actions: Status & Ports */}
        <div className="flex items-center gap-2">
          <span
            className={`flex items-center gap-1.5 font-mono text-[10px] ${
              api ? "text-emerald-500" : "text-amber-500"
            }`}
          >
            <span className={`h-1.5 w-1.5 rounded-full bg-current ${api ? "shadow-[0_0_6px_#10b981]" : ""}`} />
            {api ? "8790" : "WEB"}
          </span>

          <span className="font-mono text-[10px] text-muted-foreground border-l border-border pl-2">
            Proxy: 8791
          </span>
        </div>
      </header>

      {/* ============================================================== */}
      {/* MAIN CONTENT AREA: WORKSPACE OR UNIFIED CONSOLE PAGES          */}
      {/* ============================================================== */}
      <div className="relative min-h-0 flex-1">
        {standalone ? (
          <div className="h-full">
            {standalone === "files" ? filesPane : null}
            {standalone === "terminal" ? terminalPane : null}
            {standalone === "browser" ? browserPane : null}
            {standalone === "agent" ? agentPane : null}
          </div>
        ) : activePlatformView === "findings" ? (
          <FindingsHub
            activeTaskId={activeTaskId}
            onCreatePocNote={handleCreatePocNote}
            onSendToAgent={handleSendToAgent}
          />
        ) : activePlatformView === "tasks" ? (
          <div className="h-full overflow-y-auto p-6 bg-background">
            <div className="max-w-5xl mx-auto space-y-4">
              <div className="flex items-center justify-between">
                <div>
                  <h1 className="text-lg font-bold text-foreground">Engagements & Tasks</h1>
                  <p className="text-xs text-muted-foreground">
                    Active task scopes are enforced in real-time by the proxy scope gate.
                  </p>
                </div>
                <Link
                  href="/function/tasks"
                  className="rounded border border-primary/50 bg-primary/20 px-3 py-1 font-mono text-xs text-primary hover:bg-primary/30"
                >
                  Full Tasks Console ↗
                </Link>
              </div>

              <div className="grid gap-3">
                {tasks.map((t) => (
                  <div
                    key={t.id}
                    onClick={() => void handleSwitchProject(t.id)}
                    className={`cursor-pointer rounded-lg border p-4 transition-all ${
                      activeTaskId === t.id
                        ? "border-primary bg-primary/10 shadow-xs"
                        : "border-border bg-card hover:border-primary/40"
                    }`}
                  >
                    <div className="flex items-center justify-between">
                      <span className="font-mono text-xs font-bold text-foreground">
                        {t.name || `Task #${t.id}`}
                      </span>
                      {activeTaskId === t.id && (
                        <span className="rounded bg-primary px-2 py-0.5 font-mono text-[9px] font-bold text-white">
                          ACTIVE SCOPE
                        </span>
                      )}
                    </div>
                    {t.description && <p className="mt-1 text-xs text-muted-foreground">{t.description}</p>}
                  </div>
                ))}
              </div>
            </div>
          </div>
        ) : activePlatformView === "dashboard" ? (
          <div className="h-full overflow-y-auto p-6 bg-background">
            <div className="max-w-5xl mx-auto space-y-4">
              <div className="flex items-center justify-between">
                <h1 className="text-lg font-bold text-foreground">Security Operations Dashboard</h1>
                <Link
                  href="/dashboard"
                  className="rounded border border-primary/50 bg-primary/20 px-3 py-1 font-mono text-xs text-primary hover:bg-primary/30"
                >
                  Full Dashboard Console ↗
                </Link>
              </div>
              <div className="grid grid-cols-3 gap-4 font-mono">
                <div className="rounded-lg border border-border bg-card p-4">
                  <div className="text-[10px] text-muted-foreground uppercase">Proxy Status</div>
                  <div className="text-lg font-bold text-emerald-500 mt-1">127.0.0.1:8791</div>
                  <div className="text-[10px] text-muted-foreground mt-1">Scope Gate Active</div>
                </div>
                <div className="rounded-lg border border-border bg-card p-4">
                  <div className="text-[10px] text-muted-foreground uppercase">Active Project</div>
                  <div className="text-lg font-bold text-foreground mt-1">
                    {tasks.find((t) => t.id === activeTaskId)?.name || "Default Project"}
                  </div>
                  <div className="text-[10px] text-muted-foreground mt-1">ID #{activeTaskId || "1"}</div>
                </div>
                <div className="rounded-lg border border-border bg-card p-4">
                  <div className="text-[10px] text-muted-foreground uppercase">Engine Supervisor</div>
                  <div className="text-lg font-bold text-foreground mt-1">Port 8790</div>
                  <div className="text-[10px] text-muted-foreground mt-1">PostgreSQL 8792</div>
                </div>
              </div>
            </div>
          </div>
        ) : activePanes.length === 1 ? (
          /* Single Pane Full Screen (100%) */
          <div className="h-full w-full">{activePanes[0].pane}</div>
        ) : (
          /* Dynamic Multi-Pane Layout (Side-by-Side!) */
          <PanelGroup orientation="horizontal" className="h-full">
            {activePanes.map((p, idx) => (
              <React.Fragment key={p.id}>
                <Panel defaultSize={defaultSize} minSize={minSize} className="min-w-0">
                  {p.pane}
                </Panel>
                {idx < activePanes.length - 1 && (
                  <PanelResizeHandle className="relative w-[4px] bg-border transition-colors hover:bg-primary cursor-col-resize active:bg-primary before:absolute before:inset-y-0 before:-left-1.5 before:-right-1.5 before:z-20" />
                )}
              </React.Fragment>
            ))}
          </PanelGroup>
        )}

        {/* ============================================================== */}
        {/* IN-APP CONSOLE HUB DRAWER (Quick Access to Findings & Tasks)   */}
        {/* ============================================================== */}
        {showConsoleDrawer && activePlatformView === "ide" && (
          <div className="absolute bottom-0 left-0 right-0 z-30 h-72 border-t-2 border-primary bg-card/95 shadow-2xl backdrop-blur-md transition-all">
            <div className="flex h-7 items-center justify-between border-b border-border bg-muted/50 px-3">
              <span className="font-mono text-[10px] font-bold uppercase tracking-wider text-foreground">
                In-App Console Hub (Findings & Project Context)
              </span>
              <button
                type="button"
                onClick={() => setShowConsoleDrawer(false)}
                className="text-muted-foreground hover:text-foreground"
              >
                <X className="size-3.5" />
              </button>
            </div>
            <div className="h-[calc(100%-28px)] overflow-hidden">
              <FindingsHub
                activeTaskId={activeTaskId}
                onCreatePocNote={handleCreatePocNote}
                onSendToAgent={handleSendToAgent}
              />
            </div>
          </div>
        )}
      </div>
    </div>
  );
}

function IconButton({
  title,
  onClick,
  children,
}: {
  title: string;
  onClick: () => void;
  children: React.ReactNode;
}) {
  return (
    <button
      type="button"
      title={title}
      onClick={onClick}
      className="rounded p-1 text-muted-foreground hover:bg-muted hover:text-foreground transition-colors"
    >
      {children}
    </button>
  );
}

function Pane({
  title,
  actions,
  tabs,
  activeTab,
  onSelect,
  children,
}: {
  title: string;
  actions?: React.ReactNode;
  tabs: { id: string; label: string; onClose: () => void }[];
  activeTab: string;
  onSelect: (id: string) => void;
  children: React.ReactNode;
}) {
  return (
    <section className="flex h-full min-h-0 flex-col border border-border bg-card">
      <div className="flex h-7 shrink-0 items-center gap-1 border-b border-border bg-muted/40 px-1.5">
        <span className="mr-1 text-[10px] font-mono uppercase tracking-wider text-muted-foreground">{title}</span>
        <div className="flex min-w-0 flex-1 items-center gap-0.5 overflow-x-auto">
          {tabs.map((tab) => (
            <div
              key={tab.id}
              className={`group flex max-w-[14ch] items-center gap-1 rounded-t px-2 py-[2px] font-mono text-[11px] transition-all ${
                activeTab === tab.id
                  ? "border-b-2 border-primary bg-background text-foreground font-medium"
                  : "text-muted-foreground hover:bg-muted/50 hover:text-foreground"
              }`}
            >
              <button type="button" className="truncate" onClick={() => onSelect(tab.id)}>
                {tab.label}
              </button>
              <button
                type="button"
                className="opacity-0 transition-opacity group-hover:opacity-100 hover:text-primary"
                onClick={tab.onClose}
                title="Close"
              >
                <X className="h-3 w-3" />
              </button>
            </div>
          ))}
        </div>
        <div className="flex shrink-0 items-center gap-0.5">{actions}</div>
      </div>
      <div className="min-h-0 flex-1">{children}</div>
    </section>
  );
}

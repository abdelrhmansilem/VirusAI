"use client";

import * as React from "react";
import {
  Activity,
  Bot,
  Bug,
  ExternalLink,
  FolderOpen,
  Globe,
  LayoutGrid,
  Plus,
  Shield,
  SquareTerminal,
  Target,
  X,
} from "lucide-react";
import { Group as PanelGroup, Panel, Separator as PanelResizeHandle } from "react-resizable-panels";

import { AgentPane } from "@/components/ide/agent-pane";
import { BrowserPane } from "@/components/ide/browser-pane";
import { BurpWorkbench } from "@/components/ide/burp-workbench";
import { FilesPane } from "@/components/ide/files-pane";
import { FindingsHub } from "@/components/ide/findings-hub";
import { TerminalView } from "@/components/ide/terminal-pane";
import { api as backendApi } from "@/lib/api";
import { auth } from "@/lib/auth";
import { bridge, type AppInfo } from "@/lib/virusai";
import type { Finding, Task } from "@/lib/types";

type Profile = { id: string; label: string; default?: boolean };
type TerminalTab = { id: string; profile: string; label: string };
type BrowserTab = { id: string; url: string; label: string };
type HubView = "ide" | "burp" | "findings";

const uid = () => (crypto.randomUUID ? crypto.randomUUID() : Math.random().toString(36).slice(2));

function useProfiles(): Profile[] {
  const [profiles, setProfiles] = React.useState<Profile[]>([{ id: "powershell", label: "PowerShell", default: true }]);
  React.useEffect(() => {
    const token = auth.getToken();
    void fetch("/api/pty/profiles", {
      headers: token ? { Authorization: `Bearer ${token}` } : undefined,
    })
      .then((res) => (res.ok ? res.json() : null))
      .then((data: { profiles?: Profile[] } | null) => {
        if (data?.profiles?.length) setProfiles(data.profiles);
      })
      .catch(() => undefined);
  }, []);
  return profiles;
}

function detach(kind: string, extra: string): void {
  const url = `${window.location.pathname}?pane=${kind}${extra ? `&${extra}` : ""}`;
  window.open(url, "_blank", "width=1100,height=800");
}

export function IdeShell() {
  const api = bridge();
  const profiles = useProfiles();
  const [info, setInfo] = React.useState<AppInfo | null>(null);
  const [standalone, setStandalone] = React.useState<string>("");

  // Primary Hub View: IDE Workspace vs Burp Workbench vs Findings
  const [view, setView] = React.useState<HubView>("ide");

  // Pane Visibility Toggles (for IDE View)
  const [showFiles, setShowFiles] = React.useState(true);
  const [showTerminal, setShowTerminal] = React.useState(true);
  const [showBrowser, setShowBrowser] = React.useState(true);
  const [showAgent, setShowAgent] = React.useState(true);

  // Cross-pane & Inter-component Context
  const [activeFilePath, setActiveFilePath] = React.useState("");
  const [activeFileContent, setActiveFileContent] = React.useState("");
  const [activeBrowserUrl, setActiveBrowserUrl] = React.useState("https://www.google.com/");
  const [terminalBuffer, setTerminalBuffer] = React.useState("");
  const [pendingCmd, setPendingCmd] = React.useState("");
  const [agentInjectedPrompt, setAgentInjectedPrompt] = React.useState("");

  // Durable Project / Task Management (Phase 004)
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

  const [terminals, setTerminals] = React.useState<TerminalTab[]>([]);
  const [activeTerminal, setActiveTerminal] = React.useState("");
  const [browsers, setBrowsers] = React.useState<BrowserTab[]>([]);
  const [activeBrowser, setActiveBrowser] = React.useState("");

  // A detached window renders exactly one pane.
  React.useEffect(() => {
    const params = new URLSearchParams(window.location.search);
    setStandalone(params.get("pane") ?? "");
  }, []);

  React.useEffect(() => {
    if (!api) return;
    void api.app.info().then(setInfo);
  }, [api]);

  // first terminal + first browser tab
  React.useEffect(() => {
    if (standalone === "browser" && browsers.length === 0) {
      const tab = { id: uid(), url: "about:blank", label: "browser" };
      setBrowsers([tab]);
      setActiveBrowser(tab.id);
      return;
    }
    if (standalone) return;
    if (terminals.length === 0) {
      const preferred = profiles.find((p) => p.default)?.id ?? profiles[0]?.id ?? "powershell";
      const tab = { id: uid(), profile: preferred, label: preferred };
      setTerminals([tab]);
      setActiveTerminal(tab.id);
    }
    if (browsers.length === 0) {
      const tab = { id: uid(), url: "about:blank", label: "browser" };
      setBrowsers([tab]);
      setActiveBrowser(tab.id);
    }
  }, [profiles, standalone, terminals.length, browsers.length]);

  // Keyboard Shortcuts for Toggles & Views
  React.useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      // Views: Ctrl+1 (IDE), Ctrl+2 (Burp), Ctrl+3 (Findings)
      if ((e.ctrlKey || e.metaKey) && e.key === "1") {
        e.preventDefault();
        setView("ide");
      } else if ((e.ctrlKey || e.metaKey) && e.key === "2") {
        e.preventDefault();
        setView("burp");
      } else if ((e.ctrlKey || e.metaKey) && e.key === "3") {
        e.preventDefault();
        setView("findings");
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
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  });

  const togglePane = (pane: "files" | "terminal" | "browser" | "agent") => {
    const activeCount = (showFiles ? 1 : 0) + (showTerminal ? 1 : 0) + (showBrowser ? 1 : 0) + (showAgent ? 1 : 0);
    if (pane === "files") {
      if (showFiles && activeCount <= 1) return;
      setShowFiles((v) => !v);
    } else if (pane === "terminal") {
      if (showTerminal && activeCount <= 1) return;
      setShowTerminal((v) => !v);
    } else if (pane === "browser") {
      if (showBrowser && activeCount <= 1) return;
      setShowBrowser((v) => !v);
    } else if (pane === "agent") {
      if (showAgent && activeCount <= 1) return;
      setShowAgent((v) => !v);
    }
  };

  const handleRunInTerminal = (cmd: string) => {
    setView("ide");
    setShowTerminal(true);
    setPendingCmd(cmd);
  };

  const handleNavigateBrowser = (targetUrl: string) => {
    setView("ide");
    setShowBrowser(true);
    setActiveBrowserUrl(targetUrl);
    if (activeBrowser) {
      if (api) {
        void api.browser.navigate(activeBrowser, targetUrl);
      }
      setBrowsers((prev) =>
        prev.map((b) => (b.id === activeBrowser ? { ...b, url: targetUrl } : b)),
      );
    } else {
      const tab = { id: uid(), url: targetUrl, label: "browser" };
      setBrowsers([tab]);
      setActiveBrowser(tab.id);
    }
  };

  const handleSendToAgent = (promptText: string) => {
    setView("ide");
    setShowAgent(true);
    setAgentInjectedPrompt(promptText);
  };

  const handleCreatePocNote = async (finding: Finding) => {
    if (!api) return;
    const safeName = finding.name.replace(/[^a-zA-Z0-9_-]/g, "_").toLowerCase().slice(0, 30);
    const notePath = `notes/findings/poc-${safeName}.md`;
    const noteContent = `# Proof of Concept: ${finding.name}\n\n**Severity:** ${finding.severity.toUpperCase()}\n**Target Domain:** \`${finding.domain || "target.com"}\`\n**Target URL:** \`${finding.url || ""}\`\n**Discovered:** ${new Date().toLocaleDateString()}\n\n## 1. Vulnerability Summary\n${finding.description || "Describe the vulnerability here."}\n\n## 2. Exploitation Steps\n\`\`\`http\n${finding.poc || "GET / HTTP/1.1\nHost: target.com"}\n\`\`\`\n\n## 3. Impact Assessment\n- Unauthorized data access or manipulation.\n\n## 4. Remediation Guidance\n- Validate and sanitize input.\n- Implement strict access controls.\n`;

    try {
      await api.fs.write(notePath, noteContent);
      setActiveFilePath(notePath);
      setActiveFileContent(noteContent);
      setView("ide");
      setShowFiles(true);
    } catch {
      setView("ide");
      setShowFiles(true);
    }
  };

  const addTerminal = (profile: string) => {
    const label = profiles.find((p) => p.id === profile)?.label ?? profile;
    const tab = { id: uid(), profile, label };
    setTerminals((prev) => [...prev, tab]);
    setActiveTerminal(tab.id);
  };

  const addBrowser = () => {
    const tab = { id: uid(), url: "about:blank", label: "browser" };
    setBrowsers((prev) => [...prev, tab]);
    setActiveBrowser(tab.id);
  };

  const terminalPane = (
    <Pane
      title="terminal"
      actions={
        <>
          <select
            className="rounded border border-white/10 bg-black/40 px-1 py-0.5 text-[11px] text-zinc-300 outline-none"
            value={terminals.find((t) => t.id === activeTerminal)?.profile ?? profiles[0]?.id ?? "powershell"}
            onChange={(event) => addTerminal(event.target.value)}
          >
            {profiles.map((profile) => (
              <option key={profile.id} value={profile.id}>
                {profile.label}
              </option>
            ))}
          </select>
          <IconButton title="New terminal" onClick={() => addTerminal(profiles[0]?.id ?? "powershell")}>
            <Plus className="h-3.5 w-3.5" />
          </IconButton>
          <IconButton title="Open in its own window" onClick={() => detach("terminal", "")}>
            <ExternalLink className="h-3 w-3" />
          </IconButton>
        </>
      }
      tabs={terminals.map((tab) => ({
        id: tab.id,
        label: tab.label,
        onClose: () => {
          setTerminals((prev) => prev.filter((t) => t.id !== tab.id));
          if (activeTerminal === tab.id) {
            const next = terminals.find((t) => t.id !== tab.id);
            setActiveTerminal(next?.id ?? "");
          }
        },
      }))}
      activeTab={activeTerminal}
      onSelect={setActiveTerminal}
    >
      <div className="relative h-full">
        {terminals.map((tab) => (
          <div key={tab.id} className={activeTerminal === tab.id ? "h-full" : "hidden"}>
            <TerminalView
              profile={tab.profile}
              pendingCommand={activeTerminal === tab.id ? pendingCmd : undefined}
              onCommandExecuted={() => setPendingCmd("")}
            />
          </div>
        ))}
        {terminals.length === 0 ? (
          <div className="flex h-full items-center justify-center gap-2 text-xs text-[#8A8D93]">
            <SquareTerminal className="h-4 w-4" /> no terminal session
          </div>
        ) : null}
      </div>
    </Pane>
  );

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

  const browserPane = (
    <Pane
      title="browser"
      actions={
        <>
          <IconButton title="New browser tab" onClick={addBrowser}>
            <Plus className="h-3.5 w-3.5" />
          </IconButton>
          <IconButton title="Open in its own window" onClick={() => detach("browser", "")}>
            <ExternalLink className="h-3 w-3" />
          </IconButton>
        </>
      }
      tabs={browsers.map((tab) => ({
        id: tab.id,
        label: tab.label,
        onClose: () => {
          setBrowsers((prev) => prev.filter((t) => t.id !== tab.id));
          if (activeBrowser === tab.id) {
            const next = browsers.find((t) => t.id !== tab.id);
            setActiveBrowser(next?.id ?? "");
          }
        },
      }))}
      activeTab={activeBrowser}
      onSelect={setActiveBrowser}
    >
      <div className="relative h-full">
        {browsers.map((tab) => (
          <div key={tab.id} className={activeBrowser === tab.id ? "h-full" : "hidden"}>
            <BrowserPane
              tabId={tab.id}
              active={activeBrowser === tab.id}
              initialUrl={tab.url}
              visible={showBrowser && view === "ide"}
              onUrlChange={(url) => setActiveBrowserUrl(url)}
            />
          </div>
        ))}
        {browsers.length === 0 ? (
          <div className="flex h-full items-center justify-center text-xs text-[#8A8D93]">no browser tab</div>
        ) : null}
      </div>
    </Pane>
  );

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
        onRunTerminalCommand={handleRunInTerminal}
        onNavigateBrowser={handleNavigateBrowser}
      />
    </Pane>
  );

  // Dynamic Sizing calculation
  const activeCount = (showFiles ? 1 : 0) + (showTerminal ? 1 : 0) + (showBrowser ? 1 : 0) + (showAgent ? 1 : 0);

  // Proportions when 4 panes are visible
  const filesSize = activeCount === 4 ? "20%" : activeCount === 3 ? "24%" : "30%";
  const terminalSize = activeCount === 4 ? "32%" : activeCount === 3 ? "40%" : "50%";
  const browserSize = activeCount === 4 ? "26%" : activeCount === 3 ? "36%" : "50%";
  const agentSize = activeCount === 4 ? "22%" : activeCount === 3 ? "30%" : "40%";

  return (
    <div className="flex h-screen w-full flex-col bg-[#0B0B0C] text-zinc-200">
      {/* Top Header */}
      <header className="flex h-9 shrink-0 items-center justify-between gap-3 border-b border-white/[0.08] bg-[#0B0B0C] px-3">
        {/* Brand & Workspace root */}
        <div className="flex items-center gap-2">
          <span className="text-[12px] font-bold tracking-[0.16em] text-white">
            VIRUS<span className="text-[#C8102E]">AI</span>
          </span>
          <span className="rounded bg-white/[0.05] px-1.5 py-0.5 text-[9px] font-mono uppercase tracking-wider text-[#8A8D93]">
            v2.0
          </span>

          {/* Project / Engagement Switcher (Phase 004) */}
          <div className="flex items-center gap-1.5 border-l border-white/10 pl-2">
            <Target className="size-3 text-[#C8102E]" />
            <select
              value={activeTaskId}
              onChange={(e) => void handleSwitchProject(e.target.value)}
              className="h-6 max-w-[150px] truncate rounded border border-white/10 bg-black/60 px-1.5 font-mono text-[10px] text-zinc-200 outline-none hover:border-white/20 focus:border-[#C8102E]"
              title="Current Active Target Project / Engagement"
            >
              {tasks.map((t) => (
                <option key={t.id} value={t.id}>
                  {t.name || `Project #${t.id}`}
                </option>
              ))}
              {tasks.length === 0 && <option value="">Default Project</option>}
            </select>
          </div>

          {info?.workspaceRoot ? (
            <span className="max-w-[18ch] truncate font-mono text-[10px] text-[#8A8D93]" title={info.workspaceRoot}>
              {info.workspaceRoot}
            </span>
          ) : null}
        </div>

        {/* Center-Left: Primary Hub Views (IDE vs Burp vs Findings) */}
        <div className="flex items-center rounded-lg border border-white/10 bg-black/60 p-0.5 shadow-inner">
          <button
            type="button"
            onClick={() => setView("ide")}
            className={`flex items-center gap-1.5 rounded px-2.5 py-0.5 font-mono text-[11px] transition-all ${
              view === "ide"
                ? "bg-[#C8102E]/20 text-white font-semibold border border-[#C8102E]/50 shadow-[0_0_8px_rgba(200,16,46,0.25)]"
                : "text-[#8A8D93] hover:text-white"
            }`}
            title="IDE Workspace (Ctrl+1)"
          >
            <LayoutGrid className="size-3" />
            <span>Workspace IDE</span>
          </button>

          <button
            type="button"
            onClick={() => setView("burp")}
            className={`flex items-center gap-1.5 rounded px-2.5 py-0.5 font-mono text-[11px] transition-all ${
              view === "burp"
                ? "bg-[#C8102E]/20 text-white font-semibold border border-[#C8102E]/50 shadow-[0_0_8px_rgba(200,16,46,0.25)]"
                : "text-[#8A8D93] hover:text-white"
            }`}
            title="In-App Burp Workbench: Proxy 8791, Repeater & Scope (Ctrl+2)"
          >
            <Shield className="size-3 text-[#C8102E]" />
            <span>Burp Workbench</span>
          </button>

          <button
            type="button"
            onClick={() => setView("findings")}
            className={`flex items-center gap-1.5 rounded px-2.5 py-0.5 font-mono text-[11px] transition-all ${
              view === "findings"
                ? "bg-[#C8102E]/20 text-white font-semibold border border-[#C8102E]/50 shadow-[0_0_8px_rgba(200,16,46,0.25)]"
                : "text-[#8A8D93] hover:text-white"
            }`}
            title="Target Findings & Vulnerability Tracker (Ctrl+3)"
          >
            <Bug className="size-3 text-amber-400" />
            <span>Findings</span>
          </button>
        </div>

        {/* Center: Segmented Pane Toggles (Visible when in IDE mode) */}
        {view === "ide" && (
          <div className="flex items-center rounded-lg border border-white/10 bg-black/60 p-0.5 shadow-inner">
            <button
              type="button"
              onClick={() => togglePane("files")}
              className={`flex items-center gap-1.5 rounded px-2 py-0.5 font-mono text-[10px] transition-all ${
                showFiles
                  ? "bg-[#C8102E]/20 text-white font-semibold border border-[#C8102E]/50 shadow-[0_0_8px_rgba(200,16,46,0.25)]"
                  : "text-[#8A8D93] hover:text-white"
              }`}
              title="Toggle Files & Editor (Ctrl+B)"
            >
              <FolderOpen className="h-3 w-3" />
              <span>Files</span>
            </button>

            <button
              type="button"
              onClick={() => togglePane("terminal")}
              className={`flex items-center gap-1.5 rounded px-2 py-0.5 font-mono text-[10px] transition-all ${
                showTerminal
                  ? "bg-[#C8102E]/20 text-white font-semibold border border-[#C8102E]/50 shadow-[0_0_8px_rgba(200,16,46,0.25)]"
                  : "text-[#8A8D93] hover:text-white"
              }`}
              title="Toggle Multi-Terminal (Ctrl+J)"
            >
              <SquareTerminal className="h-3 w-3" />
              <span>Terminal</span>
            </button>

            <button
              type="button"
              onClick={() => togglePane("browser")}
              className={`flex items-center gap-1.5 rounded px-2 py-0.5 font-mono text-[10px] transition-all ${
                showBrowser
                  ? "bg-[#C8102E]/20 text-white font-semibold border border-[#C8102E]/50 shadow-[0_0_8px_rgba(200,16,46,0.25)]"
                  : "text-[#8A8D93] hover:text-white"
              }`}
              title="Toggle Proxied Browser (Ctrl+Shift+B)"
            >
              <Globe className="h-3 w-3" />
              <span>Browser</span>
            </button>

            <button
              type="button"
              onClick={() => togglePane("agent")}
              className={`flex items-center gap-1.5 rounded px-2 py-0.5 font-mono text-[10px] transition-all ${
                showAgent
                  ? "bg-[#C8102E]/20 text-white font-semibold border border-[#C8102E]/50 shadow-[0_0_8px_rgba(200,16,46,0.25)]"
                  : "text-[#8A8D93] hover:text-white"
              }`}
              title="Toggle AI Attack Agent (Ctrl+Shift+A)"
            >
              <Bot className="h-3 w-3 text-[#ff667a]" />
              <span>AI Agent</span>
            </button>
          </div>
        )}

        {/* Right meta & status */}
        <div className="flex items-center gap-2.5 text-[11px] text-[#8A8D93]">
          <span className={`flex items-center gap-1.5 font-mono text-[10px] ${api ? "text-emerald-400" : "text-amber-400"}`}>
            <span className={`h-1.5 w-1.5 rounded-full bg-current ${api ? "shadow-[0_0_6px_#10b981]" : ""}`} />
            {api ? "ENGINE 8790" : "BROWSER MODE"}
          </span>

          <a
            className="rounded border border-white/10 bg-white/[0.03] px-2 py-0.5 font-mono text-[10px] text-zinc-300 transition-colors hover:border-[#C8102E]/50 hover:bg-[#C8102E]/10 hover:text-white"
            href="/function/tasks"
          >
            Tasks
          </a>

          <a
            className="rounded border border-white/10 bg-white/[0.03] px-2 py-0.5 font-mono text-[10px] text-zinc-300 transition-colors hover:border-[#C8102E]/50 hover:bg-[#C8102E]/10 hover:text-white"
            href="/dashboard"
          >
            Console
          </a>
        </div>
      </header>

      {/* Workspace Body */}
      <div className="min-h-0 flex-1">
        {standalone ? (
          <div className="h-full">
            {standalone === "terminal" ? terminalPane : null}
            {standalone === "files" ? filesPane : null}
            {standalone === "browser" ? browserPane : null}
            {standalone === "agent" ? agentPane : null}
          </div>
        ) : view === "burp" ? (
          <BurpWorkbench
            activeTaskId={activeTaskId}
            onSendToAgent={handleSendToAgent}
            onNavigateBrowser={handleNavigateBrowser}
          />
        ) : view === "findings" ? (
          <FindingsHub
            activeTaskId={activeTaskId}
            onCreatePocNote={handleCreatePocNote}
            onSendToAgent={handleSendToAgent}
          />
        ) : activeCount === 1 ? (
          <div className="h-full w-full">
            {showFiles && filesPane}
            {showTerminal && terminalPane}
            {showBrowser && browserPane}
            {showAgent && agentPane}
          </div>
        ) : (
          <PanelGroup id="virusai-ide-dynamic-4pane" orientation="horizontal" className="h-full">
            {showFiles && (
              <>
                <Panel defaultSize={filesSize} minSize="12%" className="min-w-0">
                  {filesPane}
                </Panel>
                <PanelResizeHandle className="w-[3px] bg-white/[0.06] transition-colors hover:bg-[#C8102E]" />
              </>
            )}

            {showTerminal && (
              <>
                <Panel defaultSize={terminalSize} minSize="20%" className="min-w-0">
                  {terminalPane}
                </Panel>
                {(showBrowser || showAgent) && (
                  <PanelResizeHandle className="w-[3px] bg-white/[0.06] transition-colors hover:bg-[#C8102E]" />
                )}
              </>
            )}

            {showBrowser && (
              <>
                <Panel defaultSize={browserSize} minSize="18%" className="min-w-0">
                  {browserPane}
                </Panel>
                {showAgent && (
                  <PanelResizeHandle className="w-[3px] bg-white/[0.06] transition-colors hover:bg-[#C8102E]" />
                )}
              </>
            )}

            {showAgent && (
              <Panel defaultSize={agentSize} minSize="18%" className="min-w-0">
                {agentPane}
              </Panel>
            )}
          </PanelGroup>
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
      className="rounded p-1 text-[#8A8D93] hover:bg-white/10 hover:text-white transition-colors"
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
    <section className="flex h-full min-h-0 flex-col border border-white/[0.06] bg-[#0B0B0C]">
      <div className="flex h-7 shrink-0 items-center gap-1 border-b border-white/[0.08] bg-[#0E0F12] px-1.5">
        <span className="mr-1 text-[10px] font-mono uppercase tracking-wider text-[#8A8D93]">{title}</span>
        <div className="flex min-w-0 flex-1 items-center gap-0.5 overflow-x-auto">
          {tabs.map((tab) => (
            <div
              key={tab.id}
              className={`group flex max-w-[14ch] items-center gap-1 rounded-t px-2 py-[2px] font-mono text-[11px] transition-all ${
                activeTab === tab.id
                  ? "border-b-2 border-[#C8102E] bg-white/[0.07] text-white font-medium"
                  : "text-[#8A8D93] hover:bg-white/[0.03] hover:text-white"
              }`}
            >
              <button type="button" className="truncate" onClick={() => onSelect(tab.id)}>
                {tab.label}
              </button>
              <button
                type="button"
                className="opacity-0 transition-opacity group-hover:opacity-100 hover:text-[#C8102E]"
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

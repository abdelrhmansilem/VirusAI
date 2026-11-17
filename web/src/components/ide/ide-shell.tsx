"use client";

import * as React from "react";
import Link from "next/link";
import {
  Activity,
  Bot,
  Bug,
  ChevronDown,
  ChevronUp,
  ExternalLink,
  FolderOpen,
  Globe,
  LayoutDashboard,
  LayoutGrid,
  Moon,
  Network,
  Plus,
  Radio,
  Settings,
  Shield,
  SquareTerminal,
  Sun,
  Target,
  Terminal,
  X,
} from "lucide-react";
import { Group as PanelGroup, Panel, Separator as PanelResizeHandle } from "react-resizable-panels";

import { AgentPane } from "@/components/ide/agent-pane";
import { BrowserPane } from "@/components/ide/browser-pane";
import { BurpWorkbench } from "@/components/ide/burp-workbench";
import { FilesPane } from "@/components/ide/files-pane";
import { FindingsHub } from "@/components/ide/findings-hub";
import { TerminalView } from "@/components/ide/terminal-pane";
import { VirusAiLogo } from "@/components/brand/logo";
import { GlobalOmniAgent } from "@/components/agent/global-omni-agent";
import { useOmniAgentStore } from "@/stores/omni-agent-store";
import { api as backendApi } from "@/lib/api";
import { auth } from "@/lib/auth";
import { bridge, type AppInfo } from "@/lib/virusai";
import type { Finding, Task } from "@/lib/types";

type Profile = { id: string; label: string; default?: boolean };
type TerminalTab = { id: string; profile: string; label: string };
type BrowserTab = { id: string; url: string; label: string };
type PlatformView = "ide" | "findings" | "tasks" | "dashboard";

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

  // Platform View (Unifying IDE & Console in one shell)
  const [activePlatformView, setActivePlatformView] = React.useState<PlatformView>("ide");

  // 5 Workspace Pane Visibility Toggles (Side-by-side flexibility!)
  const [showFiles, setShowFiles] = React.useState(true);
  const [showTerminal, setShowTerminal] = React.useState(true);
  const [showBrowser, setShowBrowser] = React.useState(true);
  const [showBurp, setShowBurp] = React.useState(true); // Burp Proxy side-by-side with browser!
  const [showAgent, setShowAgent] = React.useState(false); // Can be toggled on demand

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
  const [activeBrowserUrl, setActiveBrowserUrl] = React.useState("https://www.google.com/");
  const [terminalBuffer, setTerminalBuffer] = React.useState("");
  const [pendingCmd, setPendingCmd] = React.useState("");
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
      } else if ((e.ctrlKey || e.metaKey) && e.shiftKey && e.key.toLowerCase() === "p") {
        e.preventDefault();
        togglePane("burp");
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

  const togglePane = (pane: "files" | "terminal" | "browser" | "burp" | "agent") => {
    const activeCount =
      (showFiles ? 1 : 0) +
      (showTerminal ? 1 : 0) +
      (showBrowser ? 1 : 0) +
      (showBurp ? 1 : 0) +
      (showAgent ? 1 : 0);

    if (pane === "files") {
      if (showFiles && activeCount <= 1) return;
      setShowFiles((v) => !v);
    } else if (pane === "terminal") {
      if (showTerminal && activeCount <= 1) return;
      setShowTerminal((v) => !v);
    } else if (pane === "browser") {
      if (showBrowser && activeCount <= 1) return;
      setShowBrowser((v) => !v);
    } else if (pane === "burp") {
      if (showBurp && activeCount <= 1) return;
      setShowBurp((v) => !v);
    } else if (pane === "agent") {
      if (showAgent && activeCount <= 1) return;
      setShowAgent((v) => !v);
    }
  };

  const handleRunInTerminal = React.useCallback((cmd: string) => {
    setActivePlatformView("ide");
    setShowTerminal(true);
    setPendingCmd(cmd);
  }, []);

  const handleNavigateBrowser = React.useCallback((targetUrl: string) => {
    setActivePlatformView("ide");
    setShowBrowser(true);
    setActiveBrowserUrl(targetUrl);
    if (activeBrowser) {
      if (api) {
        void api.browser.navigate(activeBrowser, targetUrl);
      }
      setBrowsers((prev) => prev.map((b) => (b.id === activeBrowser ? { ...b, url: targetUrl } : b)));
    } else {
      const tab = { id: uid(), url: targetUrl, label: "browser" };
      setBrowsers([tab]);
      setActiveBrowser(tab.id);
    }
  }, [activeBrowser]);

  const handleSendToAgent = (promptText: string) => {
    setActivePlatformView("ide");
    setShowAgent(true);
    setAgentInjectedPrompt(promptText);
  };

  const handleCreatePocNote = async (finding: Finding) => {
    if (!api) return;
    const safeName = finding.name.replace(/[^a-zA-Z0-9_-]/g, "_").toLowerCase().slice(0, 30);
    const notePath = `notes/findings/poc-${safeName}.md`;
    const noteContent = `# Proof of Concept: ${finding.name}\n\n**Severity:** ${finding.severity.toUpperCase()}\n**Target Domain:** \`${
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

  // 1. Terminal Pane Component
  const terminalPane = (
    <Pane
      title="terminal"
      actions={
        <>
          <select
            className="rounded border border-border bg-background/80 px-1 py-0.5 text-[11px] text-foreground outline-none"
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
          <div className="flex h-full items-center justify-center gap-2 text-xs text-muted-foreground">
            <SquareTerminal className="h-4 w-4" /> no terminal session
          </div>
        ) : null}
      </div>
    </Pane>
  );

  // 2. Files & Editor Pane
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

  // 3. Browser Pane (Embedded Proxied Chromium)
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
              visible={showBrowser && activePlatformView === "ide"}
              onUrlChange={(url) => setActiveBrowserUrl(url)}
            />
          </div>
        ))}
        {browsers.length === 0 ? (
          <div className="flex h-full items-center justify-center text-xs text-muted-foreground">no browser tab</div>
        ) : null}
      </div>
    </Pane>
  );

  // 4. Burp Proxy & Workbench Pane (SIDE-BY-SIDE WITH BROWSER!)
  const burpPane = (
    <Pane
      title="Burp Proxy & Workbench"
      actions={
        <IconButton title="Open in its own window" onClick={() => detach("burp", "")}>
          <ExternalLink className="h-3 w-3" />
        </IconButton>
      }
      tabs={[]}
      activeTab=""
      onSelect={() => undefined}
    >
      <BurpWorkbench
        activeTaskId={activeTaskId}
        onSendToAgent={handleSendToAgent}
        onNavigateBrowser={handleNavigateBrowser}
      />
    </Pane>
  );

  // 5. AI Attack Agent Pane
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

  // Active Panes Count
  const activePanes = [
    showFiles && { id: "files", pane: filesPane, min: "12%", def: "20%" },
    showTerminal && { id: "terminal", pane: terminalPane, min: "15%", def: "24%" },
    showBrowser && { id: "browser", pane: browserPane, min: "18%", def: "28%" },
    showBurp && { id: "burp", pane: burpPane, min: "18%", def: "28%" },
    showAgent && { id: "agent", pane: agentPane, min: "15%", def: "20%" },
  ].filter(Boolean) as { id: string; pane: React.ReactNode; min: string; def: string }[];

  return (
    <div className="flex h-screen w-full flex-col bg-background text-foreground transition-colors duration-150">
      {/* ============================================================== */}
      {/* GLOBAL PLATFORM HEADER (UNIFYING IDE & CONSOLE IN ONE SYSTEM)  */}
      {/* ============================================================== */}
      <header className="flex h-10 shrink-0 items-center justify-between gap-2 border-b border-border bg-card/60 backdrop-blur-sm px-3">
        {/* Brand & Project Switcher */}
        <div className="flex items-center gap-2.5">
          <Link href="/ide" className="flex items-center gap-2 hover:opacity-85 transition-opacity">
            <VirusAiLogo size={24} glow={false} />
            <div className="flex items-baseline gap-1 font-bold tracking-wider text-xs">
              <span>VIRUS</span>
              <span className="text-[#C8102E]">AI</span>
            </div>
          </Link>

          {/* Project & Engagement Selector */}
          <div className="flex items-center gap-1.5 border-l border-border pl-2.5">
            <Target className="size-3 text-[#C8102E]" />
            <select
              value={activeTaskId}
              onChange={(e) => void handleSwitchProject(e.target.value)}
              className="h-6 max-w-[150px] truncate rounded border border-border bg-background px-1.5 font-mono text-[10px] text-foreground outline-none hover:border-primary/50 focus:border-primary"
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
        </div>

        {/* Center: Omni-Platform Navigation (Seamless Transit between IDE & Console) */}
        <div className="flex items-center rounded-lg border border-border bg-background/80 p-0.5 shadow-xs">
          <button
            type="button"
            onClick={() => setActivePlatformView("ide")}
            className={`flex items-center gap-1.5 rounded px-2.5 py-0.5 font-mono text-[11px] font-semibold transition-all ${
              activePlatformView === "ide"
                ? "bg-[#C8102E]/20 text-[#ff4d6a] border border-[#C8102E]/50 shadow-[0_0_8px_rgba(200,16,46,0.25)]"
                : "text-muted-foreground hover:text-foreground"
            }`}
            title="Offensive Security 5-Pane IDE (Ctrl+1)"
          >
            <LayoutGrid className="size-3" />
            <span>Workspace IDE</span>
          </button>

          <button
            type="button"
            onClick={() => setActivePlatformView("dashboard")}
            className={`flex items-center gap-1.5 rounded px-2.5 py-0.5 font-mono text-[11px] transition-all ${
              activePlatformView === "dashboard"
                ? "bg-[#C8102E]/20 text-[#ff4d6a] border border-[#C8102E]/50"
                : "text-muted-foreground hover:text-foreground"
            }`}
            title="Security Overview Dashboard (Ctrl+4)"
          >
            <LayoutDashboard className="size-3" />
            <span>Dashboard</span>
          </button>

          <button
            type="button"
            onClick={() => setActivePlatformView("tasks")}
            className={`flex items-center gap-1.5 rounded px-2.5 py-0.5 font-mono text-[11px] transition-all ${
              activePlatformView === "tasks"
                ? "bg-[#C8102E]/20 text-[#ff4d6a] border border-[#C8102E]/50"
                : "text-muted-foreground hover:text-foreground"
            }`}
            title="Targets & Tasks (Ctrl+3)"
          >
            <Target className="size-3" />
            <span>Tasks</span>
          </button>

          <button
            type="button"
            onClick={() => setActivePlatformView("findings")}
            className={`flex items-center gap-1.5 rounded px-2.5 py-0.5 font-mono text-[11px] transition-all ${
              activePlatformView === "findings"
                ? "bg-[#C8102E]/20 text-[#ff4d6a] border border-[#C8102E]/50"
                : "text-muted-foreground hover:text-foreground"
            }`}
            title="Vulnerability Findings & PoCs (Ctrl+2)"
          >
            <Bug className="size-3 text-amber-500" />
            <span>Findings</span>
          </button>

          <Link
            href="/function/assets"
            className="flex items-center gap-1.5 rounded px-2.5 py-0.5 font-mono text-[11px] text-muted-foreground hover:text-foreground transition-colors"
          >
            <Network className="size-3" />
            <span>Assets</span>
          </Link>
        </div>

        {/* Right Actions: Theme Toggle, Quick Console Drawer, Status */}
        <div className="flex items-center gap-2">
          {/* Light / Dark Mode Switcher (Fixed and fully dynamic!) */}
          <button
            type="button"
            onClick={toggleTheme}
            className="flex items-center gap-1 rounded border border-border bg-background px-2 py-0.5 font-mono text-[10px] text-foreground hover:bg-muted transition-colors"
            title={`Switch to ${isDark ? "Light" : "Dark"} Mode`}
          >
            {isDark ? <Sun className="size-3 text-amber-400" /> : <Moon className="size-3 text-indigo-500" />}
            <span className="capitalize">{isDark ? "Light" : "Dark"}</span>
          </button>

          {/* Quick Console Drawer Toggle */}
          <button
            type="button"
            onClick={() => setShowConsoleDrawer((v) => !v)}
            className={`flex items-center gap-1 rounded border px-2 py-0.5 font-mono text-[10px] transition-colors ${
              showConsoleDrawer
                ? "border-primary bg-primary/20 text-primary font-bold"
                : "border-border bg-background text-muted-foreground hover:text-foreground"
            }`}
            title="Toggle Console Hub Drawer (Ctrl+H)"
          >
            <span>Hub</span>
            {showConsoleDrawer ? <ChevronDown className="size-2.5" /> : <ChevronUp className="size-2.5" />}
          </button>

          <span
            className={`flex items-center gap-1.5 font-mono text-[10px] ${
              api ? "text-emerald-500" : "text-amber-500"
            }`}
          >
            <span className={`h-1.5 w-1.5 rounded-full bg-current ${api ? "shadow-[0_0_6px_#10b981]" : ""}`} />
            {api ? "8790" : "WEB"}
          </span>
        </div>
      </header>

      {/* ============================================================== */}
      {/* WORKSPACE SUB-HEADER: 5 PANE TOGGLES (SIDE-BY-SIDE FLEXIBILITY) */}
      {/* ============================================================== */}
      {activePlatformView === "ide" && (
        <div className="flex h-8 shrink-0 items-center justify-between border-b border-border bg-card/40 px-3">
          <div className="flex items-center gap-1.5">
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
              title="Toggle Multi-Terminal (Ctrl+J)"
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
              title="Toggle Proxied Chromium Browser (Ctrl+Shift+B)"
            >
              <Globe className="h-3 w-3 text-blue-400" />
              <span>Browser</span>
            </button>

            {/* Pane 4: Burp Proxy (SIDE-BY-SIDE WITH BROWSER!) */}
            <button
              type="button"
              onClick={() => togglePane("burp")}
              className={`flex items-center gap-1 rounded px-2.5 py-0.5 font-mono text-[10px] transition-all ${
                showBurp
                  ? "bg-[#C8102E]/25 text-[#ff4d6a] font-bold border border-[#C8102E]/60 shadow-[0_0_8px_rgba(200,16,46,0.3)]"
                  : "text-muted-foreground hover:text-foreground"
              }`}
              title="Toggle Burp Proxy & Workbench (Ctrl+Shift+P) — Opens side-by-side with Browser!"
            >
              <Shield className="h-3 w-3 text-[#C8102E]" />
              <span>Burp Proxy</span>
            </button>

            {/* Pane 5: AI Agent */}
            <button
              type="button"
              onClick={() => togglePane("agent")}
              className={`flex items-center gap-1 rounded px-2 py-0.5 font-mono text-[10px] transition-all ${
                showAgent
                  ? "bg-primary/20 text-foreground font-semibold border border-primary/50"
                  : "text-muted-foreground hover:text-foreground"
              }`}
              title="Toggle AI Attack Agent (Ctrl+Shift+A)"
            >
              <Bot className="h-3 w-3 text-[#ff667a]" />
              <span>AI Agent</span>
            </button>
          </div>

          <div className="flex items-center gap-3 font-mono text-[10px] text-muted-foreground">
            <span>Proxy: 127.0.0.1:8791</span>
            {info?.workspaceRoot && (
              <span className="max-w-[25ch] truncate" title={info.workspaceRoot}>
                {info.workspaceRoot}
              </span>
            )}
          </div>
        </div>
      )}

      {/* ============================================================== */}
      {/* MAIN CONTENT AREA: WORKSPACE OR UNIFIED CONSOLE PAGES          */}
      {/* ============================================================== */}
      <div className="relative min-h-0 flex-1">
        {standalone ? (
          <div className="h-full">
            {standalone === "terminal" ? terminalPane : null}
            {standalone === "files" ? filesPane : null}
            {standalone === "browser" ? browserPane : null}
            {standalone === "burp" ? burpPane : null}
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
          <PanelGroup id="virusai-ide-dynamic-panes" orientation="horizontal" className="h-full">
            {activePanes.map((p, idx) => (
              <React.Fragment key={p.id}>
                <Panel defaultSize={p.def} minSize={p.min} className="min-w-0">
                  {p.pane}
                </Panel>
                {idx < activePanes.length - 1 && (
                  <PanelResizeHandle className="w-[3px] bg-border transition-colors hover:bg-primary" />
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

      {/* Global Floating Omni Agent & Hotkey HUD (Ctrl+Space) */}
      <GlobalOmniAgent />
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

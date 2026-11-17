"use client";

import * as React from "react";
import {
  Activity as ActivityIcon,
  Bot,
  Brain,
  ChevronRight,
  Code2,
  ExternalLink,
  Globe,
  Layers,
  Maximize2,
  Minimize2,
  Radio,
  Shield,
  ShieldAlert,
  Sparkles,
  SquareTerminal,
  Target,
  X,
  Zap,
} from "lucide-react";
import { useOmniAgentStore } from "@/stores/omni-agent-store";
import { AgentPane } from "@/components/ide/agent-pane";
import { api } from "@/lib/api";

export function GlobalOmniAgent() {
  const store = useOmniAgentStore();
  const [stats, setStats] = React.useState<{
    activeTask?: string;
    tasksCount: number;
    findingsCount: number;
    trafficCount: number;
  }>({ tasksCount: 0, findingsCount: 0, trafficCount: 0 });

  const [expanded, setExpanded] = React.useState(false);

  // Poll system perception metrics periodically for the header status bar
  React.useEffect(() => {
    let active = true;

    const fetchMetrics = async () => {
      try {
        const [tasksRes, findingsRes, trafficRes] = await Promise.allSettled([
          api.tasks(),
          api.findings(),
          api.traffic(0, 5),
        ]);

        if (active) {
          const tName =
            tasksRes.status === "fulfilled" && tasksRes.value?.tasks?.length
              ? tasksRes.value.tasks.find((t) => String(t.id) === tasksRes.value.active)?.name ||
                tasksRes.value.tasks[0]?.name
              : "Global Scope";

          const tCount = tasksRes.status === "fulfilled" ? tasksRes.value?.tasks?.length || 0 : 0;
          const fCount = findingsRes.status === "fulfilled" ? findingsRes.value?.length || 0 : 0;
          const trCount = trafficRes.status === "fulfilled" ? trafficRes.value?.items?.length || 0 : 0;

          setStats({
            activeTask: tName,
            tasksCount: tCount,
            findingsCount: fCount,
            trafficCount: trCount,
          });
        }
      } catch {
        // silent
      }
    };

    void fetchMetrics();
    const interval = setInterval(fetchMetrics, 8000);
    return () => {
      active = false;
      clearInterval(interval);
    };
  }, []);

  // Global hotkey listener: Ctrl+Space or Ctrl+Shift+A
  React.useEffect(() => {
    const handleKeyDown = (e: KeyboardEvent) => {
      if ((e.ctrlKey || e.metaKey) && e.code === "Space") {
        e.preventDefault();
        store.toggleOpen();
      } else if ((e.ctrlKey || e.metaKey) && e.shiftKey && (e.key === "A" || e.key === "a")) {
        e.preventDefault();
        store.toggleOpen();
      }
    };

    window.addEventListener("keydown", handleKeyDown);
    return () => window.removeEventListener("keydown", handleKeyDown);
  }, [store]);

  return (
    <>
      {/* Floating Cyber Launcher Badge (Visible when drawer is closed) */}
      {!store.isOpen && (
        <div className="fixed bottom-4 right-4 z-50 flex items-center gap-2">
          <button
            type="button"
            onClick={() => store.setOpen(true)}
            className="group flex items-center gap-2.5 rounded-full border border-[#C8102E]/60 bg-[#0E0F12]/95 px-3.5 py-2 text-white shadow-2xl backdrop-blur-md transition-all hover:scale-105 hover:border-[#C8102E] hover:bg-[#181A20] hover:shadow-[0_0_20px_rgba(200,16,46,0.35)]"
            title="Open VirusAI Main Agent Copilot (Ctrl+Space)"
          >
            <div className="relative flex size-6 items-center justify-center rounded-full bg-[#C8102E] text-white shadow-md">
              <Zap className="size-3.5 fill-current animate-pulse" />
              <span className="absolute -top-1 -right-1 flex size-2.5">
                <span className="absolute inline-flex h-full w-full animate-ping rounded-full bg-emerald-400 opacity-75"></span>
                <span className="relative inline-flex size-2.5 rounded-full bg-emerald-500"></span>
              </span>
            </div>

            <div className="flex flex-col text-left">
              <div className="flex items-center gap-1.5 font-mono text-[11px] font-bold tracking-wider">
                <span>VIRUS<span className="text-[#C8102E]">AI</span> AGENT</span>
                <span className="rounded bg-white/10 px-1 py-0.2 text-[8px] text-zinc-400">Ctrl+Space</span>
              </div>
              <div className="flex items-center gap-2 text-[9px] text-[#8A8D93]">
                <span className="truncate max-w-[120px] text-zinc-300">
                  {stats.activeTask || "Target Engagement"}
                </span>
                <span>•</span>
                <span className="text-[#ff667a]">{stats.findingsCount} Vulns</span>
              </div>
            </div>
          </button>
        </div>
      )}

      {/* Global Slide-Out HUD Drawer */}
      {store.isOpen && (
        <div className="fixed inset-y-0 right-0 z-50 flex shadow-2xl animate-in slide-in-from-right duration-200">
          <div
            className={`flex flex-col border-l border-white/10 bg-[#0B0B0C] text-zinc-200 backdrop-blur-xl transition-all duration-300 ${
              expanded ? "w-[90vw] md:w-[75vw] lg:w-[60vw]" : "w-[95vw] sm:w-[480px] md:w-[540px]"
            }`}
          >
            {/* Drawer Header with Universal Telemetry */}
            <div className="flex shrink-0 items-center justify-between border-b border-white/[0.08] bg-[#0E0F12] px-3 py-2">
              <div className="flex items-center gap-2">
                <div className="flex size-7 items-center justify-center rounded-lg bg-[#C8102E]/20 text-[#C8102E] border border-[#C8102E]/40">
                  <Bot className="size-4" />
                </div>
                <div className="flex flex-col">
                  <div className="flex items-center gap-2">
                    <span className="font-bold text-xs tracking-wider text-white">
                      VIRUS<span className="text-[#C8102E]">AI</span> MAIN AGENT
                    </span>
                    <span className="rounded bg-emerald-500/20 border border-emerald-500/40 px-1.5 py-0.2 font-mono text-[8px] font-semibold text-emerald-400">
                      LIVE OMNI COPILOT
                    </span>
                  </div>
                  <span className="text-[10px] text-[#8A8D93]">
                    Connected to Terminal, Browser, Burp Proxy & Database
                  </span>
                </div>
              </div>

              {/* Window Controls */}
              <div className="flex items-center gap-1">
                <button
                  type="button"
                  onClick={() => setExpanded(!expanded)}
                  className="rounded p-1 text-zinc-400 hover:bg-white/5 hover:text-white transition-colors"
                  title={expanded ? "Restore drawer size" : "Expand drawer"}
                >
                  {expanded ? <Minimize2 className="size-3.5" /> : <Maximize2 className="size-3.5" />}
                </button>
                <button
                  type="button"
                  onClick={() => store.setOpen(false)}
                  className="rounded p-1 text-zinc-400 hover:bg-white/5 hover:text-white transition-colors"
                  title="Close Agent Drawer (Esc or Ctrl+Space)"
                >
                  <X className="size-4" />
                </button>
              </div>
            </div>

            {/* Omni Telemetry Status Bar */}
            <div className="flex items-center justify-between gap-1 overflow-x-auto border-b border-white/[0.06] bg-black/60 px-3 py-1 font-mono text-[9px] text-[#8A8D93]">
              <div className="flex items-center gap-3 shrink-0">
                <div className="flex items-center gap-1 text-zinc-300">
                  <Target className="size-2.5 text-[#C8102E]" />
                  <span className="text-zinc-400">Task:</span>
                  <span className="font-semibold text-white">{stats.activeTask || "Default"}</span>
                </div>

                <div className="flex items-center gap-1">
                  <Radio className="size-2.5 text-emerald-400" />
                  <span className="text-zinc-400">Proxy:</span>
                  <span className="text-emerald-400">8791 (Enforced)</span>
                </div>

                <div className="flex items-center gap-1">
                  <ShieldAlert className="size-2.5 text-[#ff667a]" />
                  <span className="text-zinc-400">Vulns:</span>
                  <span className="font-bold text-[#ff667a]">{stats.findingsCount}</span>
                </div>
              </div>

              <div className="text-[8px] text-zinc-500 shrink-0">
                Hotkey: <kbd className="rounded bg-white/10 px-1 text-zinc-300">Ctrl+Space</kbd>
              </div>
            </div>

            {/* Embedded Agent Workspace */}
            <div className="min-h-0 flex-1">
              <AgentPane
                terminalBuffer={store.terminalBuffer}
                activeBrowserUrl={store.activeBrowserUrl}
                activeBrowserTitle={store.activeBrowserTitle}
                activeFilePath={store.activeFilePath}
                activeFileContent={store.activeFileContent}
                injectedPrompt={store.injectedPrompt}
                onRunTerminalCommand={store.runTerminalHandler || undefined}
                onNavigateBrowser={store.navigateBrowserHandler || undefined}
              />
            </div>
          </div>
        </div>
      )}
    </>
  );
}

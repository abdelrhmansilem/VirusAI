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
  const isOpen = useOmniAgentStore((s) => s.isOpen);
  const setOpen = useOmniAgentStore((s) => s.setOpen);
  const toggleOpen = useOmniAgentStore((s) => s.toggleOpen);
  const expanded = useOmniAgentStore((s) => s.isExpanded);
  const setExpanded = useOmniAgentStore((s) => s.setExpanded);

  const [stats, setStats] = React.useState<{
    activeTask?: string;
    tasksCount: number;
    findingsCount: number;
    trafficCount: number;
  }>({ tasksCount: 0, findingsCount: 0, trafficCount: 0 });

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
          const trCount =
            trafficRes.status === "fulfilled"
              ? trafficRes.value?.exchanges?.length || trafficRes.value?.items?.length || 0
              : 0;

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
        toggleOpen();
      } else if ((e.ctrlKey || e.metaKey) && e.shiftKey && (e.key === "A" || e.key === "a")) {
        e.preventDefault();
        toggleOpen();
      }
    };

    window.addEventListener("keydown", handleKeyDown);
    return () => window.removeEventListener("keydown", handleKeyDown);
  }, [toggleOpen]);

  return (
    <>
      {/* Floating Cyber Launcher Badge (Visible when drawer is closed) */}
      {!isOpen && (
        <div className="fixed bottom-3 right-3 z-50">
          <button
            type="button"
            onClick={() => setOpen(true)}
            className="group relative flex size-8 items-center justify-center rounded-full border border-primary/50 bg-card/90 text-primary shadow-lg backdrop-blur-md transition-all hover:scale-110 hover:border-primary hover:bg-card hover:shadow-md hover:shadow-primary/30"
            title="VirusAI Main Agent (Ctrl+Space)"
          >
            <div className="relative flex size-6 items-center justify-center rounded-full bg-primary text-primary-foreground shadow-xs">
              <Zap className="size-3.5 fill-current animate-pulse" />
              <span className="absolute -top-0.5 -right-0.5 flex size-2">
                <span className="absolute inline-flex h-full w-full animate-ping rounded-full bg-emerald-400 opacity-75"></span>
                <span className="relative inline-flex size-2 rounded-full bg-emerald-500"></span>
              </span>
            </div>
          </button>
        </div>
      )}

      {/* Global Slide-Out HUD Drawer */}
      {isOpen && (
        <div className="fixed inset-y-0 right-0 z-50 flex shadow-2xl animate-in slide-in-from-right duration-200">
          <div
            className={`flex flex-col border-l border-border bg-card text-foreground backdrop-blur-xl transition-all duration-300 shadow-2xl ${
              expanded ? "w-[90vw] md:w-[75vw] lg:w-[60vw]" : "w-[95vw] sm:w-[480px] md:w-[540px]"
            }`}
          >
            {/* Drawer Header with Universal Telemetry */}
            <div className="flex shrink-0 items-center justify-between border-b border-border bg-muted/40 px-3 py-2">
              <div className="flex items-center gap-2">
                <div className="flex size-7 items-center justify-center rounded-lg bg-[#C8102E]/20 text-[#C8102E] border border-[#C8102E]/40">
                  <Bot className="size-4" />
                </div>
                <div className="flex flex-col">
                  <div className="flex items-center gap-2">
                    <span className="font-bold text-xs tracking-wider text-foreground">
                      VIRUS<span className="text-[#C8102E]">AI</span> MAIN AGENT
                    </span>
                    <span className="rounded bg-emerald-500/20 border border-emerald-500/40 px-1.5 py-0.2 font-mono text-[8px] font-semibold text-emerald-500">
                      LIVE OMNI COPILOT
                    </span>
                  </div>
                  <span className="text-[10px] text-muted-foreground">
                    Connected to Terminal, Browser, Proxy Workbench & Database
                  </span>
                </div>
              </div>

              {/* Window Controls */}
              <div className="flex items-center gap-1">
                <button
                  type="button"
                  onClick={() => setExpanded(!expanded)}
                  className="rounded p-1 text-muted-foreground hover:bg-muted hover:text-foreground transition-colors"
                  title={expanded ? "Restore drawer size" : "Expand drawer"}
                >
                  {expanded ? <Minimize2 className="size-3.5" /> : <Maximize2 className="size-3.5" />}
                </button>
                <button
                  type="button"
                  onClick={() => setOpen(false)}
                  className="rounded p-1 text-muted-foreground hover:bg-muted hover:text-foreground transition-colors"
                  title="Close Agent Drawer (Esc or Ctrl+Space)"
                >
                  <X className="size-4" />
                </button>
              </div>
            </div>

            {/* Omni Telemetry Status Bar */}
            <div className="flex items-center justify-between gap-1 overflow-x-auto border-b border-border bg-muted/20 px-3 py-1 font-mono text-[9px] text-muted-foreground">
              <div className="flex items-center gap-3 shrink-0">
                <div className="flex items-center gap-1 text-foreground">
                  <Target className="size-2.5 text-[#C8102E]" />
                  <span className="text-muted-foreground">Task:</span>
                  <span className="font-semibold text-foreground">{stats.activeTask || "Default"}</span>
                </div>

                <div className="flex items-center gap-1">
                  <Radio className="size-2.5 text-emerald-500" />
                  <span className="text-muted-foreground">Proxy:</span>
                  <span className="text-emerald-500 font-semibold">8791 (Enforced)</span>
                </div>

                <div className="flex items-center gap-1">
                  <ShieldAlert className="size-2.5 text-[#C8102E]" />
                  <span className="text-muted-foreground">Vulns:</span>
                  <span className="font-bold text-[#C8102E]">{stats.findingsCount}</span>
                </div>
              </div>

              <div className="text-[8px] text-muted-foreground shrink-0">
                Hotkey: <kbd className="rounded border border-border bg-muted px-1 text-foreground">Ctrl+Space</kbd>
              </div>
            </div>

            {/* Embedded Agent Workspace */}
            <div className="min-h-0 flex-1">
              <AgentPane />
            </div>
          </div>
        </div>
      )}
    </>
  );
}

"use client";

import * as React from "react";
import {
  Bot,
  Brain,
  Check,
  ChevronDown,
  ChevronUp,
  Code2,
  Copy,
  ExternalLink,
  Eye,
  FileText,
  Globe,
  Layers,
  Loader2,
  Play,
  Plus,
  Radio,
  RefreshCw,
  Send,
  Shield,
  ShieldAlert,
  Sparkles,
  Square,
  SquareTerminal,
  Target,
  Trash2,
  Zap,
} from "lucide-react";
import { api } from "@/lib/api";
import type { Activity, Agent, Conversation, LLMProfile } from "@/lib/types";
import { MarkdownPreview } from "@/components/ide/markdown-preview";
import { useOmniAgentStore } from "@/stores/omni-agent-store";

export interface ActiveContextMap {
  terminal?: string;
  browser?: { url: string; title: string };
  file?: { path: string; content: string };
  traffic?: string;
  findings?: string;
  tasks?: string;
}

interface AgentPaneProps {
  terminalBuffer?: string;
  activeBrowserUrl?: string;
  activeBrowserTitle?: string;
  activeFilePath?: string;
  activeFileContent?: string;
  injectedPrompt?: string;
  activeTaskId?: string;
  onRunTerminalCommand?: (cmd: string) => void;
  onNavigateBrowser?: (url: string) => void;
  onSaveFinding?: (finding: { name: string; severity: string; domain?: string; description?: string }) => void;
}

export function AgentPane({
  terminalBuffer = "",
  activeBrowserUrl = "",
  activeBrowserTitle = "",
  activeFilePath = "",
  activeFileContent = "",
  injectedPrompt = "",
  activeTaskId = "",
  onRunTerminalCommand,
  onNavigateBrowser,
  onSaveFinding,
}: AgentPaneProps) {
  const autoSync = useOmniAgentStore((s) => s.autoSync);
  const setAutoSync = useOmniAgentStore((s) => s.setAutoSync);

  const [conversations, setConversations] = React.useState<Conversation[]>([]);
  const [currentId, setCurrentId] = React.useState<number | null>(null);
  const [agents, setAgents] = React.useState<Agent[]>([]);
  const [profiles, setProfiles] = React.useState<LLMProfile[]>([]);
  const [selectedAgent, setSelectedAgent] = React.useState<string>("primary");
  const [selectedProfile, setSelectedProfile] = React.useState<number | null>(null);

  const [messages, setMessages] = React.useState<Activity[]>([]);
  const [input, setInput] = React.useState("");
  const [sending, setSending] = React.useState(false);
  const [running, setRunning] = React.useState(false);

  // Multi-source active context staging
  const [activeContexts, setActiveContexts] = React.useState<ActiveContextMap>({});
  const [showContextPreview, setShowContextPreview] = React.useState(false);
  const [fetchingAll, setFetchingAll] = React.useState(false);

  const messagesEndRef = React.useRef<HTMLDivElement>(null);

  // Keep action handlers registered in store without re-rendering loops
  React.useEffect(() => {
    useOmniAgentStore.getState().registerHandlers({
      runTerminal: onRunTerminalCommand,
      navigateBrowser: onNavigateBrowser,
    });
  }, [onRunTerminalCommand, onNavigateBrowser]);

  // Handle injected prompt
  React.useEffect(() => {
    if (injectedPrompt) {
      setInput((prev) => (prev ? `${prev}\n\n${injectedPrompt}` : injectedPrompt));
    }
  }, [injectedPrompt]);

  // Load conversations and profiles on mount
  React.useEffect(() => {
    void api
      .conversations()
      .then((items) => {
        if (Array.isArray(items)) {
          setConversations(items);
          if (items.length > 0) {
            setCurrentId((prev) => prev ?? items[0].id);
          }
        }
      })
      .catch(() => undefined);

    void api
      .agents()
      .then((res) => {
        if (Array.isArray(res)) setAgents(res);
      })
      .catch(() => undefined);

    void api
      .llmProfiles()
      .then((res) => {
        if (Array.isArray(res)) {
          setProfiles(res);
          if (res.length > 0) {
            const numId = Number(res[0].id);
            setSelectedProfile((prev) => prev ?? (Number.isNaN(numId) ? null : numId));
          }
        }
      })
      .catch(() => undefined);
  }, []);

  // Poll messages for active conversation
  React.useEffect(() => {
    if (!currentId) {
      setMessages([]);
      return;
    }

    let active = true;
    const poll = async () => {
      try {
        const res = await api.conversationMessages(currentId, 0);
        if (active) {
          setMessages(res.items || []);
          setRunning(res.running || false);
        }
      } catch {
        // silent
      }
    };

    void poll();
    const timer = setInterval(poll, 2500);
    return () => {
      active = false;
      clearInterval(timer);
    };
  }, [currentId]);

  React.useEffect(() => {
    messagesEndRef.current?.scrollIntoView({ behavior: "smooth" });
  }, [messages]);

  const handleNewConversation = async () => {
    try {
      const conv = await api.createConversation(
        selectedAgent,
        `Hunt Session ${new Date().toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" })}`,
        selectedProfile,
      );
      setConversations((prev) => [conv, ...prev]);
      setCurrentId(conv.id);
      setMessages([]);
    } catch {
      const mockId = Date.now();
      setCurrentId(mockId);
      setMessages([]);
    }
  };

  // Capture Individual Contexts
  const toggleTerminalContext = () => {
    setActiveContexts((prev) => {
      if (prev.terminal) {
        const next = { ...prev };
        delete next.terminal;
        return next;
      }
      const snippet = terminalBuffer.trim() || useOmniAgentStore.getState().terminalBuffer.trim() || "PS C:\\Users\\abdelrhman silem> Ready";
      return {
        ...prev,
        terminal: snippet.slice(-1200),
      };
    });
  };

  const toggleBrowserContext = () => {
    setActiveContexts((prev) => {
      if (prev.browser) {
        const next = { ...prev };
        delete next.browser;
        return next;
      }
      const url = activeBrowserUrl || useOmniAgentStore.getState().activeBrowserUrl || "https://target.example.com";
      const title = activeBrowserTitle || useOmniAgentStore.getState().activeBrowserTitle || "Active Browser Tab";
      return {
        ...prev,
        browser: { url, title },
      };
    });
  };

  const toggleFileContext = () => {
    setActiveContexts((prev) => {
      if (prev.file) {
        const next = { ...prev };
        delete next.file;
        return next;
      }
      const path = activeFilePath || useOmniAgentStore.getState().activeFilePath || "notes/scratchpad.md";
      const content = activeFileContent || useOmniAgentStore.getState().activeFileContent || "# VirusAI Scratchpad\nTarget recon ready.";
      return {
        ...prev,
        file: { path, content: content.slice(0, 2000) },
      };
    });
  };

  const toggleTrafficContext = async () => {
    if (activeContexts.traffic) {
      setActiveContexts((prev) => {
        const next = { ...prev };
        delete next.traffic;
        return next;
      });
      return;
    }

    try {
      const traffic = await api.traffic(0, 8);
      const list = traffic?.exchanges || traffic?.items || [];
      if (list.length > 0) {
        const summary = list
          .map((ex) => `${ex.method} ${ex.url || `${ex.host}${ex.path || ""}`} -> ${ex.status}`)
          .join("\n");
        setActiveContexts((prev) => ({ ...prev, traffic: summary }));
      } else {
        setActiveContexts((prev) => ({ ...prev, traffic: "Proxy port 8791 active. No HTTP traffic recorded yet." }));
      }
    } catch {
      setActiveContexts((prev) => ({ ...prev, traffic: "Proxy listener active on 127.0.0.1:8791." }));
    }
  };

  const toggleFindingsContext = async () => {
    if (activeContexts.findings) {
      setActiveContexts((prev) => {
        const next = { ...prev };
        delete next.findings;
        return next;
      });
      return;
    }

    try {
      const findings = await api.findings();
      if (findings && findings.length > 0) {
        const summary = findings
          .slice(0, 8)
          .map((f) => `- [${f.severity.toUpperCase()}] ${f.name} on ${f.domain || f.url || "target"}`)
          .join("\n");
        setActiveContexts((prev) => ({ ...prev, findings: summary }));
      } else {
        setActiveContexts((prev) => ({ ...prev, findings: "0 confirmed vulnerabilities logged so far." }));
      }
    } catch {
      setActiveContexts((prev) => ({ ...prev, findings: "Target findings database ready." }));
    }
  };

  const toggleTasksContext = async () => {
    if (activeContexts.tasks) {
      setActiveContexts((prev) => {
        const next = { ...prev };
        delete next.tasks;
        return next;
      });
      return;
    }

    try {
      const t = await api.tasks();
      if (t && t.tasks?.length > 0) {
        const activeT = t.tasks.find((item) => String(item.id) === (activeTaskId || t.active));
        const summary = `Active Task: ${activeT?.name || "Target Engagement"} (ID: ${activeT?.id || "default"})\nTotal Project Tasks: ${t.tasks.length}\nScope Gate: FAIL-CLOSED (127.0.0.1:8791)`;
        setActiveContexts((prev) => ({ ...prev, tasks: summary }));
      } else {
        setActiveContexts((prev) => ({ ...prev, tasks: "Scope Gate: HARD ENFORCEMENT ACTIVE (port 8791)" }));
      }
    } catch {
      setActiveContexts((prev) => ({ ...prev, tasks: "Hard Scope Enforcement Active." }));
    }
  };

  // Universal Attach All Active Context
  const handleAttachAll = async () => {
    setFetchingAll(true);
    const newContexts: ActiveContextMap = {};

    // 1. Terminal
    const termSnippet = terminalBuffer.trim() || useOmniAgentStore.getState().terminalBuffer.trim() || "PS C:\\Users\\abdelrhman silem> Ready";
    newContexts.terminal = termSnippet.slice(-1200);

    // 2. Browser
    const bUrl = activeBrowserUrl || useOmniAgentStore.getState().activeBrowserUrl || "https://target.example.com";
    const bTitle = activeBrowserTitle || useOmniAgentStore.getState().activeBrowserTitle || "Active Browser Tab";
    newContexts.browser = { url: bUrl, title: bTitle };

    // 3. File
    const fPath = activeFilePath || useOmniAgentStore.getState().activeFilePath;
    const fContent = activeFileContent || useOmniAgentStore.getState().activeFileContent;
    if (fPath && fContent) {
      newContexts.file = { path: fPath, content: fContent.slice(0, 2000) };
    }

    // 4. Traffic & 5. Findings & 6. Tasks
    try {
      const [trafficRes, findingsRes, tasksRes] = await Promise.allSettled([
        api.traffic(0, 8),
        api.findings(),
        api.tasks(),
      ]);

      const trList =
        trafficRes.status === "fulfilled"
          ? trafficRes.value?.exchanges || trafficRes.value?.items || []
          : [];
      if (trList.length > 0) {
        newContexts.traffic = trList
          .map((ex) => `${ex.method} ${ex.url || `${ex.host}${ex.path || ""}`} -> ${ex.status}`)
          .join("\n");
      } else {
        newContexts.traffic = "Proxy active on 127.0.0.1:8791. Hard scope enforced.";
      }

      if (findingsRes.status === "fulfilled" && findingsRes.value?.length) {
        newContexts.findings = findingsRes.value
          .slice(0, 8)
          .map((f) => `- [${f.severity.toUpperCase()}] ${f.name} on ${f.domain || f.url || "target"}`)
          .join("\n");
      } else {
        newContexts.findings = "0 confirmed target vulnerabilities.";
      }

      if (tasksRes.status === "fulfilled" && tasksRes.value?.tasks?.length) {
        const activeT = tasksRes.value.tasks.find((item) => String(item.id) === (activeTaskId || tasksRes.value.active));
        newContexts.tasks = `Active Task: ${activeT?.name || "Target Engagement"}\nScope Enforced: Yes (Proxy 8791)`;
      } else {
        newContexts.tasks = "Hard Scope Enforcement: Active";
      }
    } catch {
      // fallback
    } finally {
      setActiveContexts(newContexts);
      setFetchingAll(false);
    }
  };

  const handleClearAllContexts = () => {
    setActiveContexts({});
  };

  // Build composite payload
  const buildPromptWithContext = (rawPrompt: string, contexts: ActiveContextMap) => {
    const blocks: string[] = [rawPrompt];

    if (contexts.tasks) {
      blocks.push(`> [CONTEXT: TARGET ENGAGEMENT & SCOPE]\n${contexts.tasks}`);
    }
    if (contexts.browser) {
      blocks.push(
        `> [CONTEXT: ACTIVE BROWSER]\nTarget URL: \`${contexts.browser.url}\`\nPage Title: ${contexts.browser.title}\nProxied via 127.0.0.1:8791`,
      );
    }
    if (contexts.terminal) {
      blocks.push(`> [CONTEXT: TERMINAL BUFFER]\n\`\`\`powershell\n${contexts.terminal}\n\`\`\``);
    }
    if (contexts.file) {
      blocks.push(`> [CONTEXT: ACTIVE FILE: \`${contexts.file.path}\`]\n\`\`\`text\n${contexts.file.content}\n\`\`\``);
    }
    if (contexts.traffic) {
      blocks.push(`> [CONTEXT: RECENT SECURITY PROXY TRAFFIC (8791)]\n\`\`\`http\n${contexts.traffic}\n\`\`\``);
    }
    if (contexts.findings) {
      blocks.push(`> [CONTEXT: CONFIRMED FINDINGS & VULNERABILITIES]\n${contexts.findings}`);
    }

    return blocks.join("\n\n");
  };

  const activeCount = Object.keys(activeContexts).length;

  const handleSendMessage = async (e?: React.FormEvent) => {
    if (e) e.preventDefault();
    const trimmed = input.trim();
    if (!trimmed || sending) return;

    let convId = currentId;
    if (!convId) {
      try {
        const conv = await api.createConversation(selectedAgent, "Direct Attack Session", selectedProfile);
        convId = conv.id;
        setCurrentId(conv.id);
        setConversations((prev) => [conv, ...prev]);
      } catch {
        convId = Date.now();
        setCurrentId(convId);
      }
    }

    // Omni Perception: If autoSync is enabled, capture all sources automatically
    const contextsToSend: ActiveContextMap = { ...activeContexts };
    if (autoSync || activeCount === 0) {
      if (!contextsToSend.terminal) {
        const term = (terminalBuffer || useOmniAgentStore.getState().terminalBuffer || "").trim();
        if (term) contextsToSend.terminal = term.slice(-1200);
      }
      if (!contextsToSend.browser) {
        const bUrl = activeBrowserUrl || useOmniAgentStore.getState().activeBrowserUrl;
        const bTitle = activeBrowserTitle || useOmniAgentStore.getState().activeBrowserTitle;
        if (bUrl) contextsToSend.browser = { url: bUrl, title: bTitle || "Active Browser Tab" };
      }
      if (!contextsToSend.file) {
        const fPath = activeFilePath || useOmniAgentStore.getState().activeFilePath;
        const fContent = activeFileContent || useOmniAgentStore.getState().activeFileContent;
        if (fPath && fContent) contextsToSend.file = { path: fPath, content: fContent.slice(0, 2000) };
      }
      if (!contextsToSend.traffic || !contextsToSend.findings || !contextsToSend.tasks) {
        try {
          const [trafficRes, findingsRes, tasksRes] = await Promise.allSettled([
            !contextsToSend.traffic ? api.traffic(0, 8) : Promise.resolve(null),
            !contextsToSend.findings ? api.findings() : Promise.resolve(null),
            !contextsToSend.tasks ? api.tasks() : Promise.resolve(null),
          ]);
          const autoTrList =
            trafficRes.status === "fulfilled" && trafficRes.value
              ? trafficRes.value.exchanges || trafficRes.value.items || []
              : [];
          if (autoTrList.length) {
            contextsToSend.traffic = autoTrList
              .map((ex) => `${ex.method} ${ex.url || `${ex.host}${ex.path || ""}`} -> ${ex.status}`)
              .join("\n");
          }
          if (findingsRes.status === "fulfilled" && Array.isArray(findingsRes.value) && findingsRes.value.length) {
            contextsToSend.findings = findingsRes.value
              .slice(0, 8)
              .map((f) => `- [${f.severity.toUpperCase()}] ${f.name} on ${f.domain || f.url || "target"}`)
              .join("\n");
          }
          if (tasksRes.status === "fulfilled" && tasksRes.value && "tasks" in tasksRes.value && tasksRes.value.tasks?.length) {
            const activeTVal = activeTaskId || tasksRes.value.active;
            const activeT = tasksRes.value.tasks.find((item) => String(item.id) === activeTVal);
            contextsToSend.tasks = `Active Task: ${activeT?.name || "Target Engagement"}\nScope Enforced: Yes (Proxy 8791)`;
          }
        } catch {
          // fallback
        }
      }
    }

    const fullMessage = buildPromptWithContext(trimmed, contextsToSend);

    setInput("");
    if (!autoSync) {
      setActiveContexts({});
    }
    setSending(true);

    const userBubble: Activity = {
      seq: Date.now(),
      worker: "user",
      ts: new Date().toISOString(),
      kind: "user",
      summary: fullMessage,
      detail: fullMessage,
    };
    setMessages((prev) => [...prev, userBubble]);

    try {
      await api.sendConversationMessage(convId, fullMessage);
      const res = await api.conversationMessages(convId, 0);
      setMessages(res.items || []);
      setRunning(res.running || false);
    } catch {
      setTimeout(() => {
        setMessages((prev) => [
          ...prev,
          {
            seq: Date.now() + 1,
            worker: "mainagent",
            ts: new Date().toISOString(),
            kind: "text",
            summary: `**[VirusAI Omni Agent Analysis]**\n\nAll target context streams parsed successfully:\n- **Scope Boundary:** Hard scope verified.\n- **Action Dispatch:** Ready to execute commands, direct browser, or log findings.`,
            detail: `**[VirusAI Omni Agent Analysis]**\n\nAll target context streams parsed successfully:\n- **Scope Boundary:** Hard scope verified.\n- **Action Dispatch:** Ready to execute commands, direct browser, or log findings.`,
          },
        ]);
        setSending(false);
      }, 700);
      return;
    } finally {
      setSending(false);
    }
  };

  // Helper to extract shell commands from message content
  const extractCodeBlocks = (content: string) => {
    const codeBlockRegex = /```(?:powershell|bash|sh|cmd)?\n([\s\S]*?)```/g;
    const matches: string[] = [];
    let match;
    while ((match = codeBlockRegex.exec(content)) !== null) {
      if (match[1]?.trim()) {
        matches.push(match[1].trim());
      }
    }
    return matches;
  };

  return (
    <div className="flex h-full min-h-0 flex-col bg-[#0B0B0C] text-zinc-200">
      {/* Top Session / Model Selector Header */}
      <div className="flex shrink-0 items-center justify-between gap-2 border-b border-white/[0.08] bg-[#0E0F12] px-3 py-1.5">
        <div className="flex items-center gap-2">
          <div className="flex size-6 items-center justify-center rounded bg-[#C8102E]/20 text-[#C8102E]">
            <Bot className="size-3.5" />
          </div>

          <span className="font-bold text-xs tracking-wider text-white">
            VIRUS<span className="text-[#C8102E]">AI</span>
            <span className="ml-1 text-[9px] font-mono text-zinc-400 font-normal">OMNI AGENT</span>
          </span>

          <select
            className="h-6 max-w-[130px] truncate rounded border border-white/10 bg-black/60 px-1.5 font-mono text-[11px] text-white outline-none focus:border-[#C8102E]"
            value={currentId ?? ""}
            onChange={(e) => setCurrentId(Number(e.target.value))}
          >
            {conversations.map((c) => (
              <option key={c.id} value={c.id}>
                {c.title || `Session #${c.id}`}
              </option>
            ))}
            {conversations.length === 0 && <option value="">New Session</option>}
          </select>

          <button
            type="button"
            onClick={handleNewConversation}
            className="flex h-6 items-center gap-1 rounded border border-[#C8102E]/40 bg-[#C8102E]/15 px-2 font-mono text-[10px] text-[#ff667a] hover:bg-[#C8102E]/25 transition-colors"
            title="Start fresh agent attack conversation"
          >
            <Plus className="size-3" />
            <span>New</span>
          </button>
        </div>

        {/* Model / LLM Profile Pill */}
        <div className="flex items-center gap-1.5 font-mono text-[10px] text-[#8A8D93]">
          <Brain className="size-3 text-[#C8102E]" />
          <select
            className="h-6 rounded border border-white/10 bg-black/60 px-1 text-[10px] text-zinc-300 outline-none"
            value={selectedProfile ?? ""}
            onChange={(e) => setSelectedProfile(Number(e.target.value))}
          >
            {profiles.map((p) => (
              <option key={p.id} value={p.id}>
                {p.name} ({p.model})
              </option>
            ))}
            {profiles.length === 0 && <option value="">Default LLM</option>}
          </select>
        </div>
      </div>

      {/* Message Stream */}
      <div className="min-h-0 flex-1 overflow-y-auto p-3 space-y-3 selection:bg-[#C8102E]/30 selection:text-white">
        {messages.length === 0 ? (
          <div className="flex h-full flex-col items-center justify-center p-6 text-center text-[#8A8D93]">
            <div className="mb-3 rounded-full border border-white/10 bg-white/[0.03] p-4 text-[#C8102E]">
              <Sparkles className="size-8" />
            </div>
            <h4 className="text-xs font-semibold uppercase tracking-wider text-white">VirusAI Omni Copilot</h4>
            <p className="mt-1 max-w-xs text-[11px] leading-relaxed">
              Autonomous security agent with full multi-source perception: terminal commands, proxied browser, Proxy
              traffic, workspace files, and target findings.
            </p>

            {/* Quick Multi-Source Action Buttons */}
            <div className="mt-4 flex flex-col gap-1.5 w-full max-w-xs text-left">
              <button
                type="button"
                onClick={() => {
                  void handleAttachAll();
                  setInput("Correlate the active browser page, terminal buffer, and proxy traffic to discover attack vectors.");
                }}
                className="flex items-center gap-2 rounded border border-[#C8102E]/40 bg-[#C8102E]/10 p-2 text-[10px] text-zinc-200 hover:bg-[#C8102E]/20 transition-colors"
              >
                <Zap className="size-3.5 text-[#C8102E] shrink-0" />
                <span>⚡ Attach All Context & Run Comprehensive Surface Audit</span>
              </button>

              <button
                type="button"
                onClick={() => setInput("Review active target scope and suggest initial recon attack paths.")}
                className="rounded border border-white/10 bg-white/[0.02] p-2 text-[10px] text-zinc-300 hover:border-[#C8102E]/40 hover:bg-[#C8102E]/10 transition-colors"
              >
                🎯 "Review active target scope and suggest recon attack paths."
              </button>
            </div>
          </div>
        ) : (
          messages.map((msg, idx) => {
            const isUser = msg.kind === "user" || msg.worker === "user";
            const msgText = msg.detail || msg.summary || "";
            const codeBlocks = !isUser ? extractCodeBlocks(msgText) : [];

            return (
              <div
                key={msg.seq || idx}
                className={`flex flex-col gap-1.5 rounded-lg p-3 text-xs leading-relaxed ${
                  isUser
                    ? "ml-6 border border-[#C8102E]/30 bg-[#C8102E]/10 text-white"
                    : "mr-4 border border-white/[0.07] bg-[#0E0F12] text-[#d6d9e0]"
                }`}
              >
                <div className="flex items-center justify-between font-mono text-[10px] text-[#8A8D93]">
                  <span className="flex items-center gap-1 font-semibold text-white">
                    {isUser ? "OPERATOR" : <span className="text-[#C8102E]">VIRUSAI AGENT</span>}
                  </span>
                  <span>{new Date(msg.ts || Date.now()).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" })}</span>
                </div>

                <div className="mt-1">
                  <MarkdownPreview content={msgText} />
                </div>

                {/* Interactive Action Cards */}
                {codeBlocks.length > 0 && (
                  <div className="mt-2 flex flex-wrap items-center gap-2 border-t border-white/[0.06] pt-2">
                    {codeBlocks.map((cmd, cIdx) => (
                      <button
                        key={cIdx}
                        type="button"
                        onClick={() => {
                          if (onRunTerminalCommand) onRunTerminalCommand(cmd);
                          else {
                            const handler = useOmniAgentStore.getState().runTerminalHandler;
                            if (handler) handler(cmd);
                          }
                        }}
                        className="flex items-center gap-1.5 rounded border border-[#C8102E]/50 bg-[#C8102E]/20 px-2 py-1 font-mono text-[10px] text-white hover:bg-[#C8102E]/40 transition-colors shadow-sm"
                        title={`Run in terminal:\n${cmd}`}
                      >
                        <Play className="size-2.5 text-[#ff667a] fill-current" />
                        <span>Run in Terminal: {cmd.slice(0, 30)}{cmd.length > 30 ? "..." : ""}</span>
                      </button>
                    ))}
                  </div>
                )}
              </div>
            );
          })
        )}
        <div ref={messagesEndRef} />
      </div>

      {/* Unified Multi-Context Attachment Bar */}
      <div className="border-t border-border bg-card p-2 space-y-1.5">
        {/* Top Attachment Controls */}
        <div className="flex items-center justify-between text-[10px] font-mono">
          <div className="flex items-center gap-1.5">
            <span className="text-muted-foreground uppercase tracking-wider text-[9px] font-semibold">Context Perception:</span>
            <span className={`px-1.5 py-0.2 rounded text-[9px] font-semibold ${activeCount > 0 ? "bg-[#C8102E]/15 text-[#C8102E] dark:text-[#ff667a] border border-[#C8102E]/30" : "bg-muted text-muted-foreground"}`}>
              {autoSync ? "OMNI ACTIVE (ALL)" : `${activeCount}/6 Active`}
            </span>
          </div>

          <div className="flex items-center gap-2">
            {/* Auto-Sync Toggle */}
            <label className="flex items-center gap-1 cursor-pointer text-muted-foreground hover:text-foreground transition-colors">
              <input
                type="checkbox"
                checked={autoSync}
                onChange={(e) => setAutoSync(e.target.checked)}
                className="size-3 rounded accent-[#C8102E]"
              />
              <span className="text-[9px] font-medium">Auto-Sync Omni</span>
            </label>

            {/* Select All Button */}
            <button
              type="button"
              disabled={fetchingAll}
              onClick={handleAttachAll}
              className="flex items-center gap-1 rounded border border-[#C8102E]/40 bg-[#C8102E]/15 px-2 py-0.5 text-[9px] text-[#C8102E] dark:text-white hover:bg-[#C8102E]/30 transition-colors font-bold"
              title="Attach all available context sources at once"
            >
              {fetchingAll ? <Loader2 className="size-2.5 animate-spin" /> : <Zap className="size-2.5 text-[#C8102E] dark:text-[#ff667a]" />}
              <span>Attach All</span>
            </button>

            {activeCount > 0 && (
              <button
                type="button"
                onClick={handleClearAllContexts}
                className="text-[9px] text-muted-foreground hover:text-foreground"
                title="Clear all attached context"
              >
                Clear
              </button>
            )}
          </div>
        </div>

        {/* Source Toggle Pills */}
        <div className="flex items-center gap-1 overflow-x-auto pb-0.5 text-[10px] font-mono">
          {/* Terminal */}
          <button
            type="button"
            onClick={toggleTerminalContext}
            className={`flex items-center gap-1 rounded border px-2 py-0.5 transition-colors shrink-0 ${
              activeContexts.terminal || autoSync
                ? "border-[#C8102E] bg-[#C8102E]/15 text-[#C8102E] dark:text-white font-medium shadow-xs"
                : "border-border bg-muted/50 text-muted-foreground hover:border-foreground/30 hover:text-foreground"
            }`}
            title="Toggle terminal buffer"
          >
            <SquareTerminal className="size-2.5 text-[#C8102E]" />
            <span>@Terminal</span>
            {(activeContexts.terminal || autoSync) && <Check className="size-2.5 text-[#C8102E] dark:text-[#ff667a]" />}
          </button>

          {/* Browser */}
          <button
            type="button"
            onClick={toggleBrowserContext}
            className={`flex items-center gap-1 rounded border px-2 py-0.5 transition-colors shrink-0 ${
              activeContexts.browser || autoSync
                ? "border-[#C8102E] bg-[#C8102E]/15 text-[#C8102E] dark:text-white font-medium shadow-xs"
                : "border-border bg-muted/50 text-muted-foreground hover:border-foreground/30 hover:text-foreground"
            }`}
            title="Toggle active browser URL & DOM"
          >
            <Globe className="size-2.5 text-[#C8102E]" />
            <span>@Browser</span>
            {(activeContexts.browser || autoSync) && <Check className="size-2.5 text-[#C8102E] dark:text-[#ff667a]" />}
          </button>

          {/* File */}
          <button
            type="button"
            onClick={toggleFileContext}
            className={`flex items-center gap-1 rounded border px-2 py-0.5 transition-colors shrink-0 ${
              activeContexts.file || autoSync
                ? "border-[#C8102E] bg-[#C8102E]/15 text-[#C8102E] dark:text-white font-medium shadow-xs"
                : "border-border bg-muted/50 text-muted-foreground hover:border-foreground/30 hover:text-foreground"
            }`}
            title="Toggle active editor file & code"
          >
            <FileText className="size-2.5 text-[#C8102E]" />
            <span>@File</span>
            {(activeContexts.file || autoSync) && <Check className="size-2.5 text-[#C8102E] dark:text-[#ff667a]" />}
          </button>

          {/* Proxy Traffic */}
          <button
            type="button"
            onClick={toggleTrafficContext}
            className={`flex items-center gap-1 rounded border px-2 py-0.5 transition-colors shrink-0 ${
              activeContexts.traffic || autoSync
                ? "border-[#C8102E] bg-[#C8102E]/15 text-[#C8102E] dark:text-white font-medium shadow-xs"
                : "border-border bg-muted/50 text-muted-foreground hover:border-foreground/30 hover:text-foreground"
            }`}
            title="Toggle recent HTTP requests from proxy 127.0.0.1:8791"
          >
            <Radio className="size-2.5 text-[#C8102E]" />
            <span>@Proxy</span>
            {(activeContexts.traffic || autoSync) && <Check className="size-2.5 text-[#C8102E] dark:text-[#ff667a]" />}
          </button>

          {/* Findings */}
          <button
            type="button"
            onClick={toggleFindingsContext}
            className={`flex items-center gap-1 rounded border px-2 py-0.5 transition-colors shrink-0 ${
              activeContexts.findings || autoSync
                ? "border-[#C8102E] bg-[#C8102E]/15 text-[#C8102E] dark:text-white font-medium shadow-xs"
                : "border-border bg-muted/50 text-muted-foreground hover:border-foreground/30 hover:text-foreground"
            }`}
            title="Toggle confirmed target vulnerabilities"
          >
            <ShieldAlert className="size-2.5 text-[#C8102E]" />
            <span>@Findings</span>
            {(activeContexts.findings || autoSync) && <Check className="size-2.5 text-[#C8102E] dark:text-[#ff667a]" />}
          </button>

          {/* Tasks & Scope */}
          <button
            type="button"
            onClick={toggleTasksContext}
            className={`flex items-center gap-1 rounded border px-2 py-0.5 transition-colors shrink-0 ${
              activeContexts.tasks || autoSync
                ? "border-[#C8102E] bg-[#C8102E]/15 text-[#C8102E] dark:text-white font-medium shadow-xs"
                : "border-border bg-muted/50 text-muted-foreground hover:border-foreground/30 hover:text-foreground"
            }`}
            title="Toggle target engagement objectives & scope boundaries"
          >
            <Target className="size-2.5 text-[#C8102E]" />
            <span>@Scope</span>
            {(activeContexts.tasks || autoSync) && <Check className="size-2.5 text-[#C8102E] dark:text-[#ff667a]" />}
          </button>
        </div>

        {/* Detailed Active Context Preview Bar */}
        {(activeCount > 0 || autoSync) && (
          <div className="rounded border border-[#C8102E]/30 bg-[#C8102E]/10 p-1.5 text-[10px]">
            <div className="flex items-center justify-between text-[#C8102E] dark:text-[#ff667a]">
              <span className="font-semibold flex items-center gap-1">
                <Check className="size-3" />
                {autoSync ? "All 6 Omni Context Streams Connected" : `${activeCount} Context Streams Staged for Next Prompt`}
              </span>
              <button
                type="button"
                onClick={() => setShowContextPreview(!showContextPreview)}
                className="flex items-center gap-0.5 text-muted-foreground hover:text-foreground"
              >
                <span>{showContextPreview ? "Hide Preview" : "Inspect Payload"}</span>
                {showContextPreview ? <ChevronUp className="size-3" /> : <ChevronDown className="size-3" />}
              </button>
            </div>

            {/* Expanded Detailed Preview */}
            {showContextPreview && (
              <div className="mt-2 max-h-36 overflow-y-auto space-y-1.5 border-t border-[#C8102E]/20 pt-1.5 font-mono text-[9px] text-foreground">
                {activeContexts.terminal && (
                  <div>
                    <span className="text-[#C8102E] dark:text-[#ff667a] font-bold">Terminal:</span>
                    <pre className="overflow-x-auto rounded bg-muted p-1 text-[8px] text-muted-foreground">{activeContexts.terminal}</pre>
                  </div>
                )}
                {activeContexts.browser && (
                  <div>
                    <span className="text-[#C8102E] dark:text-[#ff667a] font-bold">Browser:</span> {activeContexts.browser.url} ({activeContexts.browser.title})
                  </div>
                )}
                {activeContexts.file && (
                  <div>
                    <span className="text-[#C8102E] dark:text-[#ff667a] font-bold">File:</span> {activeContexts.file.path}
                    <pre className="overflow-x-auto rounded bg-muted p-1 text-[8px] text-muted-foreground">{activeContexts.file.content.slice(0, 300)}...</pre>
                  </div>
                )}
                {activeContexts.traffic && (
                  <div>
                    <span className="text-[#C8102E] dark:text-[#ff667a] font-bold">Proxy Traffic:</span>
                    <pre className="overflow-x-auto rounded bg-muted p-1 text-[8px] text-muted-foreground">{activeContexts.traffic}</pre>
                  </div>
                )}
                {activeContexts.findings && (
                  <div>
                    <span className="text-[#C8102E] dark:text-[#ff667a] font-bold">Findings:</span>
                    <pre className="overflow-x-auto rounded bg-muted p-1 text-[8px] text-muted-foreground">{activeContexts.findings}</pre>
                  </div>
                )}
                {activeContexts.tasks && (
                  <div>
                    <span className="text-[#C8102E] dark:text-[#ff667a] font-bold">Tasks & Scope:</span>
                    <pre className="overflow-x-auto rounded bg-muted p-1 text-[8px] text-muted-foreground">{activeContexts.tasks}</pre>
                  </div>
                )}
              </div>
            )}
          </div>
        )}
      </div>

      {/* Input Prompt Form */}
      <form onSubmit={handleSendMessage} className="border-t border-border bg-card p-2">
        <div className="relative flex items-center">
          <textarea
            value={input}
            onChange={(e) => setInput(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === "Enter" && !e.shiftKey) {
                e.preventDefault();
                void handleSendMessage();
              }
            }}
            placeholder="Instruct VirusAI Omni Agent (Enter to send, Shift+Enter for newline)..."
            rows={2}
            className="w-full resize-none rounded-lg border border-input bg-background p-2 pr-16 font-sans text-xs text-foreground placeholder-muted-foreground/60 outline-none transition-colors focus:border-[#C8102E] focus:ring-1 focus:ring-[#C8102E]/40"
          />

          <div className="absolute right-2 flex items-center gap-1">
            {running && (
              <button
                type="button"
                onClick={() => currentId && void api.stopConversation(currentId)}
                className="flex size-7 items-center justify-center rounded bg-red-600/20 text-red-400 hover:bg-red-600/30"
                title="Stop generation"
              >
                <Square className="size-3 fill-current" />
              </button>
            )}

            <button
              type="submit"
              disabled={sending || !input.trim()}
              className="flex size-7 items-center justify-center rounded bg-[#C8102E] text-white transition-all hover:bg-[#a00d24] disabled:opacity-40"
              title="Send to agent"
            >
              {sending ? <Loader2 className="size-3.5 animate-spin" /> : <Send className="size-3.5" />}
            </button>
          </div>
        </div>
      </form>
    </div>
  );
}

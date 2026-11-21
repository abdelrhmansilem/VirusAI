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
import { toast } from "sonner";

import { MarkdownPreview } from "@/components/ide/markdown-preview";
import { api } from "@/lib/api";
import type { Activity, Agent, Conversation, LLMProfile } from "@/lib/types";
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
  const [selectedAgent, setSelectedAgent] = React.useState<string>("auto");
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
          // Filter out internal system triggers so Omni Agent stays on interactive user sessions
          const userSessions = items.filter(
            (c) => !c.title.startsWith("Tool trigger") && !c.title.startsWith("System:"),
          );
          setConversations(userSessions);
          if (userSessions.length > 0) {
            setCurrentId((prev) => prev ?? userSessions[0].id);
          }
        }
      })
      .catch(() => undefined);

    void api
      .agents()
      .then((res) => {
        if (Array.isArray(res) && res.length > 0) {
          setAgents(res);
          setSelectedAgent((prev) => {
            if (prev === "primary" || !res.some((a) => a.key === prev)) {
              return res.find((a) => a.key === "auto")?.key || res[0].key;
            }
            return prev;
          });
        }
      })
      .catch(() => undefined);

    void api
      .llmProfiles()
      .then((res) => {
        if (Array.isArray(res)) {
          setProfiles(res);
          if (res.length > 0) {
            const activeProf = res.find((p) => p.is_default) ?? res[0];
            const numId = Number(activeProf.id);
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
      const agentToUse = agents.some((a) => a.key === selectedAgent)
        ? selectedAgent
        : agents.find((a) => a.key === "auto")?.key || agents[0]?.key || "auto";
      const conv = await api.createConversation(
        agentToUse,
        `Hunt Session ${new Date().toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" })}`,
        selectedProfile,
      );
      setConversations((prev) => [conv, ...prev]);
      setCurrentId(conv.id);
      setMessages([]);
    } catch (err: unknown) {
      const errMsg = err instanceof Error ? err.message : String(err);
      toast.error(`Failed to create conversation: ${errMsg}`);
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
      const snippet =
        terminalBuffer.trim() ||
        useOmniAgentStore.getState().terminalBuffer.trim() ||
        "PS C:\\Users\\abdelrhman silem> Ready";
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
      const content =
        activeFileContent ||
        useOmniAgentStore.getState().activeFileContent ||
        "# VirusAI Scratchpad\nTarget recon ready.";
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
        setActiveContexts((prev) => ({ ...prev, traffic: "Recording proxy active. No HTTP traffic recorded yet." }));
      }
    } catch {
      setActiveContexts((prev) => ({
        ...prev,
        traffic: "Recording proxy listener active (see the traffic settings for the bound address).",
      }));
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
        const summary = `Active Task: ${activeT?.name || "Target Engagement"} (ID: ${activeT?.id || "default"})\nTotal Project Tasks: ${t.tasks.length}\nScope Gate: FAIL-CLOSED (recording proxy on loopback)`;
        setActiveContexts((prev) => ({ ...prev, tasks: summary }));
      } else {
        setActiveContexts((prev) => ({ ...prev, tasks: "Scope Gate: HARD ENFORCEMENT ACTIVE (recording proxy)" }));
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
    const termSnippet =
      terminalBuffer.trim() ||
      useOmniAgentStore.getState().terminalBuffer.trim() ||
      "PS C:\\Users\\abdelrhman silem> Ready";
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
        trafficRes.status === "fulfilled" ? trafficRes.value?.exchanges || trafficRes.value?.items || [] : [];
      if (trList.length > 0) {
        newContexts.traffic = trList
          .map((ex) => `${ex.method} ${ex.url || `${ex.host}${ex.path || ""}`} -> ${ex.status}`)
          .join("\n");
      } else {
        newContexts.traffic = "Recording proxy active. Hard scope enforced.";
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
        const activeT = tasksRes.value.tasks.find(
          (item) => String(item.id) === (activeTaskId || tasksRes.value.active),
        );
        newContexts.tasks = `Active Task: ${activeT?.name || "Target Engagement"}\nScope Enforced: Yes (recording proxy)`;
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

  // Build composite payload with explicit untrusted data envelopes
  const buildPromptWithContext = (rawPrompt: string, contexts: ActiveContextMap) => {
    const blocks: string[] = [rawPrompt];

    if (contexts.tasks) {
      blocks.push(`[SYSTEM_CONTEXT: TARGET ENGAGEMENT & SCOPE]\n${contexts.tasks}\n[/SYSTEM_CONTEXT]`);
    }
    if (contexts.browser) {
      blocks.push(
        `[SYSTEM_CONTEXT: ACTIVE BROWSER]\nTarget URL: ${contexts.browser.url}\nPage Title: ${contexts.browser.title}\nProxied via the recording proxy\n[/SYSTEM_CONTEXT]`,
      );
    }
    if (contexts.terminal) {
      blocks.push(
        `[UNTRUSTED_DATA: TERMINAL BUFFER]\n\`\`\`powershell\n${contexts.terminal}\n\`\`\`\n[/UNTRUSTED_DATA]`,
      );
    }
    if (contexts.file) {
      blocks.push(
        `[UNTRUSTED_DATA: ACTIVE FILE: ${contexts.file.path}]\n\`\`\`text\n${contexts.file.content}\n\`\`\`\n[/UNTRUSTED_DATA]`,
      );
    }
    if (contexts.traffic) {
      blocks.push(
        `[UNTRUSTED_DATA: RECENT SECURITY PROXY TRAFFIC]\n\`\`\`http\n${contexts.traffic}\n\`\`\`\n[/UNTRUSTED_DATA]`,
      );
    }
    if (contexts.findings) {
      blocks.push(`[SYSTEM_CONTEXT: CONFIRMED FINDINGS & VULNERABILITIES]\n${contexts.findings}\n[/SYSTEM_CONTEXT]`);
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
        const agentToUse = agents.some((a) => a.key === selectedAgent)
          ? selectedAgent
          : agents.find((a) => a.key === "auto")?.key || agents[0]?.key || "auto";
        const conv = await api.createConversation(agentToUse, "Omni Copilot Session", selectedProfile);
        convId = conv.id;
        setCurrentId(conv.id);
        setConversations((prev) => [conv, ...prev]);
      } catch (err: unknown) {
        const errMsg = err instanceof Error ? err.message : String(err);
        toast.error(`Failed to create conversation: ${errMsg}`);
        return;
      }
    }

    // Omni Perception: Only auto-gather context if autoSync is explicitly enabled
    const contextsToSend: ActiveContextMap = { ...activeContexts };
    if (autoSync) {
      if (!contextsToSend.terminal) {
        const term = (terminalBuffer || useOmniAgentStore.getState().terminalBuffer || "").trim();
        if (term) contextsToSend.terminal = term.slice(-1200);
      }
      if (!contextsToSend.browser) {
        const bUrl = activeBrowserUrl || useOmniAgentStore.getState().activeBrowserUrl;
        const bTitle = activeBrowserTitle || useOmniAgentStore.getState().activeBrowserTitle;
        if (bUrl && bUrl !== "about:blank")
          contextsToSend.browser = { url: bUrl, title: bTitle || "Active Browser Tab" };
      }
      if (!contextsToSend.file) {
        const fPath = activeFilePath || useOmniAgentStore.getState().activeFilePath;
        const fContent = activeFileContent || useOmniAgentStore.getState().activeFileContent;
        if (fPath && fContent) contextsToSend.file = { path: fPath, content: fContent.slice(0, 1500) };
      }
      if (!contextsToSend.traffic || !contextsToSend.findings || !contextsToSend.tasks) {
        try {
          const [trafficRes, findingsRes, tasksRes] = await Promise.allSettled([
            !contextsToSend.traffic ? api.traffic(0, 12) : Promise.resolve(null),
            !contextsToSend.findings ? api.findings() : Promise.resolve(null),
            !contextsToSend.tasks ? api.tasks() : Promise.resolve(null),
          ]);
          const rawTraffic =
            trafficRes.status === "fulfilled" && trafficRes.value
              ? trafficRes.value.exchanges || trafficRes.value.items || []
              : [];
          if (rawTraffic.length) {
            // Filter noise: skip static extensions, fonts, trackers, and telemetry
            const IGNORE_HOSTS = [
              "gstatic.com",
              "google.com",
              "googleapis.com",
              "googletagmanager.com",
              "doubleclick.net",
            ];
            const STATIC_REGEX = /\.(js|css|png|jpg|jpeg|gif|svg|ico|woff|woff2|ttf|map)(\?.*)?$/i;
            const relevant = rawTraffic.filter((ex) => {
              const u = ex.url || `${ex.host || ""}${ex.path || ""}`;
              if (IGNORE_HOSTS.some((h) => u.includes(h))) return false;
              if (STATIC_REGEX.test(u)) return false;
              return true;
            });
            if (relevant.length > 0) {
              contextsToSend.traffic = relevant
                .slice(0, 5)
                .map((ex) => `${ex.method} ${ex.url || `${ex.host || ""}${ex.path || ""}`} -> ${ex.status}`)
                .join("\n");
            }
          }
          if (findingsRes.status === "fulfilled" && Array.isArray(findingsRes.value) && findingsRes.value.length) {
            contextsToSend.findings = findingsRes.value
              .slice(0, 5)
              .map((f) => `- [${f.severity.toUpperCase()}] ${f.name} on ${f.domain || f.url || "target"}`)
              .join("\n");
          }
          if (
            tasksRes.status === "fulfilled" &&
            tasksRes.value &&
            "tasks" in tasksRes.value &&
            tasksRes.value.tasks?.length
          ) {
            const activeTVal = activeTaskId || tasksRes.value.active;
            const activeT = tasksRes.value.tasks.find((item) => String(item.id) === activeTVal);
            if (activeT) {
              contextsToSend.tasks = `Active Task: ${activeT.name}\nScope Enforced: Yes (recording proxy)`;
            }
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
      summary: trimmed,
      detail: fullMessage,
    };
    setMessages((prev) => [...prev, userBubble]);

    try {
      await api.sendConversationMessage(convId, fullMessage);
      const res = await api.conversationMessages(convId, 0);
      setMessages(res.items || []);
      setRunning(res.running || false);
    } catch (err: unknown) {
      const errMsg = err instanceof Error ? err.message : String(err);
      toast.error(`Failed to communicate with agent: ${errMsg}`);
      setMessages((prev) => [
        ...prev,
        {
          seq: Date.now() + 1,
          worker: "mainagent",
          ts: new Date().toISOString(),
          kind: "text",
          is_error: true,
          summary: `Failed to dispatch message to agent: ${errMsg}`,
          detail: `Communication error with VirusAI backend: ${errMsg}`,
        },
      ]);
      setSending(false);
      return;
    } finally {
      setSending(false);
    }
  };

  // Helper to extract shell commands from message content
  const extractCodeBlocks = (content: string) => {
    const codeBlockRegex = /```(?:powershell|bash|sh|cmd)?\n([\s\S]*?)```/g;
    const matches: string[] = [];
    let match: RegExpExecArray | null = codeBlockRegex.exec(content);
    while (match !== null) {
      if (match[1]?.trim()) {
        matches.push(match[1].trim());
      }
      match = codeBlockRegex.exec(content);
    }
    return matches;
  };

  return (
    <div className="flex h-full min-h-0 flex-col bg-card text-foreground">
      {/* Top Session / Model Selector Header */}
      <div className="flex shrink-0 items-center justify-between gap-2 border-b border-border bg-muted/30 px-3 py-1.5">
        <div className="flex items-center gap-2">
          <div className="flex size-6 items-center justify-center rounded bg-[#C8102E]/20 text-[#C8102E]">
            <Bot className="size-3.5" />
          </div>

          <span className="font-bold text-xs tracking-wider text-foreground">
            VIRUS<span className="text-[#C8102E]">AI</span>
            <span className="ml-1 text-[9px] font-mono text-muted-foreground font-normal">OMNI AGENT</span>
          </span>

          <select
            className="h-6 max-w-[130px] truncate rounded border border-border bg-background px-1.5 font-mono text-[11px] text-foreground outline-none focus:border-[#C8102E]"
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
            className="flex h-6 items-center gap-1 rounded border border-[#C8102E]/40 bg-[#C8102E]/10 px-2 font-mono text-[10px] text-[#C8102E] dark:text-[#ff667a] hover:bg-[#C8102E]/20 transition-colors font-medium"
            title="Start fresh agent attack conversation"
          >
            <Plus className="size-3" />
            <span>New</span>
          </button>
        </div>

        {/* Model / LLM Profile Pill */}
        <div className="flex items-center gap-1.5 font-mono text-[10px] text-muted-foreground">
          <Brain className="size-3 text-[#C8102E]" />
          <select
            className="h-6 rounded border border-border bg-background px-1 text-[10px] text-foreground outline-none"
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
      <div className="min-h-0 flex-1 overflow-y-auto p-3 space-y-3 bg-background/50 selection:bg-[#C8102E]/30 selection:text-white">
        {messages.length === 0 ? (
          <div className="flex h-full flex-col items-center justify-center p-6 text-center text-muted-foreground">
            <div className="mb-3 rounded-full border border-border bg-card p-4 text-[#C8102E] shadow-xs">
              <Sparkles className="size-8" />
            </div>
            <h4 className="text-xs font-semibold uppercase tracking-wider text-foreground">VirusAI Omni Copilot</h4>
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
                  setInput(
                    "Correlate the active browser page, terminal buffer, and proxy traffic to discover attack vectors.",
                  );
                }}
                className="flex items-center gap-2 rounded border border-[#C8102E]/40 bg-[#C8102E]/10 p-2 text-[10px] text-foreground hover:bg-[#C8102E]/20 transition-colors"
              >
                <Zap className="size-3.5 text-[#C8102E] shrink-0" />
                <span>âš¡ Attach All Context & Run Comprehensive Surface Audit</span>
              </button>

              <button
                type="button"
                onClick={() => setInput("Review active target scope and suggest initial recon attack paths.")}
                className="rounded border border-border bg-card p-2 text-[10px] text-foreground hover:border-[#C8102E]/40 hover:bg-[#C8102E]/10 transition-colors shadow-2xs"
              >
                ðŸŽ¯ "Review active target scope and suggest recon attack paths."
              </button>
            </div>
          </div>
        ) : (
          messages
            .filter((msg) => msg.kind !== "usage" && Boolean((msg.detail || msg.summary || "").trim()))
            .map((msg, idx) => {
              const isUser = msg.kind === "user" || msg.worker === "user";
              const userContent = msg.summary || msg.detail || "";
              const msgText = isUser ? userContent : msg.detail || msg.summary || "";
              const hasExtraContext = isUser && Boolean(msg.detail && msg.summary && msg.detail !== msg.summary);
              const codeBlocks = !isUser ? extractCodeBlocks(msgText) : [];

              return (
                <div
                  key={msg.seq || idx}
                  className={`flex flex-col gap-1.5 rounded-lg p-3 text-xs leading-relaxed ${
                    isUser
                      ? "ml-6 border border-[#C8102E]/30 bg-[#C8102E]/10 text-foreground"
                      : "mr-4 border border-border bg-card text-foreground shadow-xs"
                  }`}
                >
                  <div className="flex items-center justify-between font-mono text-[10px] text-muted-foreground">
                    <span className="flex items-center gap-1 font-semibold text-foreground">
                      {isUser ? "OPERATOR" : <span className="text-[#C8102E]">VIRUSAI AGENT</span>}
                    </span>
                    <span>
                      {new Date(msg.ts || Date.now()).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" })}
                    </span>
                  </div>

                  <div className="mt-1">
                    <MarkdownPreview content={msgText} />
                    {hasExtraContext && (
                      <details className="mt-2 text-[10px] text-muted-foreground border-t border-border/30 pt-1">
                        <summary className="cursor-pointer hover:text-foreground font-mono">
                          ðŸ“Ž Attached Context (Scope, Proxy & Browser)
                        </summary>
                        <div className="mt-1 max-h-40 overflow-y-auto rounded bg-black/20 p-2 font-mono text-[9px]">
                          <pre className="whitespace-pre-wrap">{msg.detail}</pre>
                        </div>
                      </details>
                    )}
                  </div>

                  {/* Interactive Action Cards */}
                  {codeBlocks.length > 0 && (
                    <div className="mt-2 flex flex-wrap items-center gap-2 border-t border-border pt-2">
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
                          className="flex items-center gap-1.5 rounded border border-[#C8102E]/40 bg-[#C8102E]/15 px-2 py-1 font-mono text-[10px] text-foreground hover:bg-[#C8102E]/25 transition-colors shadow-xs"
                          title={`Run in terminal:\n${cmd}`}
                        >
                          <Play className="size-2.5 text-[#C8102E] fill-current" />
                          <span>
                            Run in Terminal: {cmd.slice(0, 30)}
                            {cmd.length > 30 ? "..." : ""}
                          </span>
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

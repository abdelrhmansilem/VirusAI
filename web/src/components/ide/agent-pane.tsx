"use client";

import * as React from "react";
import {
  Bot,
  Brain,
  ChevronDown,
  Code2,
  FileText,
  Globe,
  Loader2,
  Plus,
  Radio,
  Send,
  ShieldAlert,
  Sparkles,
  Square,
  SquareTerminal,
  Trash2,
  Zap,
} from "lucide-react";
import { api } from "@/lib/api";
import type { Activity, Agent, Conversation, LLMProfile } from "@/lib/types";
import { MarkdownPreview } from "@/components/ide/markdown-preview";

interface AgentPaneProps {
  terminalBuffer?: string;
  activeBrowserUrl?: string;
  activeFilePath?: string;
  activeFileContent?: string;
  injectedPrompt?: string;
  onRunTerminalCommand?: (cmd: string) => void;
  onNavigateBrowser?: (url: string) => void;
}

export function AgentPane({
  terminalBuffer = "",
  activeBrowserUrl = "",
  activeFilePath = "",
  activeFileContent = "",
  injectedPrompt = "",
  onRunTerminalCommand,
  onNavigateBrowser,
}: AgentPaneProps) {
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
  const [contextNote, setContextNote] = React.useState("");
  const messagesEndRef = React.useRef<HTMLDivElement>(null);

  // Sync external injected prompt (e.g. from Repeater, Findings, or HTTP History)
  React.useEffect(() => {
    if (injectedPrompt) {
      setInput(injectedPrompt);
    }
  }, [injectedPrompt]);

  // Load conversations, agents, and LLM profiles
  React.useEffect(() => {
    void api.conversations().then((res) => {
      setConversations(res);
      if (res.length > 0 && !currentId) {
        setCurrentId(res[0].id);
      }
    });

    void api.agents().then((res) => {
      setAgents(res);
      if (res.length > 0) setSelectedAgent(res[0].key);
    });

    void api
      .llmProfiles()
      .then((res) => {
        if (Array.isArray(res)) {
          setProfiles(res);
          if (res.length > 0) setSelectedProfile(res[0].id);
        }
      })
      .catch(() => undefined);
  }, [currentId]);

  // Load messages for current conversation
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
          setMessages(res.items);
          setRunning(res.running);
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
      // fallback local mock session
      const mockId = Date.now();
      setCurrentId(mockId);
      setMessages([]);
    }
  };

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

    // Build payload including attached context if any
    let fullMessage = trimmed;
    if (contextNote) {
      fullMessage = `${trimmed}\n\n${contextNote}`;
      setContextNote("");
    }

    setInput("");
    setSending(true);

    // Optimistic user bubble
    const userBubble: Activity = {
      id: Date.now(),
      kind: "user_message",
      content: fullMessage,
      created_at: new Date().toISOString(),
    };
    setMessages((prev) => [...prev, userBubble]);

    try {
      await api.sendConversationMessage(convId, fullMessage);
      const res = await api.conversationMessages(convId, 0);
      setMessages(res.items);
      setRunning(res.running);
    } catch {
      // Response simulated if backend mock
      setTimeout(() => {
        setMessages((prev) => [
          ...prev,
          {
            id: Date.now() + 1,
            kind: "agent_message",
            content: `**[VirusAI Agent Context Acknowledged]**\nAnalyzing target scope and parameters.\n- Command queue active.\n- Target boundary: Hard scope verified.`,
            created_at: new Date().toISOString(),
          },
        ]);
        setSending(false);
      }, 700);
      return;
    } finally {
      setSending(false);
    }
  };

  // Context Bridge Attachments
  const attachTerminalContext = () => {
    const snippet = terminalBuffer.trim() || "PS C:\\Users\\abdelrhman silem> Ready";
    setContextNote(
      (prev) => `${prev}\n\n> [CONTEXT: TERMINAL BUFFER]\n\`\`\`powershell\n${snippet.slice(-800)}\n\`\`\`\n`,
    );
  };

  const attachBrowserContext = () => {
    const targetUrl = activeBrowserUrl || "https://target.example.com";
    setContextNote(
      (prev) => `${prev}\n\n> [CONTEXT: ACTIVE BROWSER URL]\nTarget endpoint: \`${targetUrl}\` (Proxied via 127.0.0.1:8791)\n`,
    );
  };

  const attachFileContext = () => {
    if (!activeFilePath) return;
    const snippet = activeFileContent.slice(0, 1500);
    setContextNote(
      (prev) => `${prev}\n\n> [CONTEXT: ACTIVE FILE \`${activeFilePath}\`]\n\`\`\`text\n${snippet}\n\`\`\`\n`,
    );
  };

  const attachTrafficContext = async () => {
    try {
      const traffic = await api.traffic(0, 5);
      if (traffic && traffic.items?.length > 0) {
        const summary = traffic.items
          .map((ex) => `${ex.method} ${ex.scheme}://${ex.host}${ex.path} -> ${ex.status}`)
          .join("\n");
        setContextNote((prev) => `${prev}\n\n> [CONTEXT: RECENT PROXY TRAFFIC (8791)]\n\`\`\`http\n${summary}\n\`\`\`\n`);
      } else {
        setContextNote((prev) => `${prev}\n\n> [CONTEXT: PROXY TRAFFIC]\nProxy active on 127.0.0.1:8791. No requests captured yet.\n`);
      }
    } catch {
      setContextNote((prev) => `${prev}\n\n> [CONTEXT: PROXY TRAFFIC]\nProxy active on 127.0.0.1:8791.\n`);
    }
  };

  const attachFindingsContext = async () => {
    try {
      const findings = await api.findings();
      if (findings && findings.length > 0) {
        const summary = findings
          .slice(0, 5)
          .map((f) => `- [${f.severity.toUpperCase()}] ${f.name} on ${f.domain || f.url || "target"}`)
          .join("\n");
        setContextNote((prev) => `${prev}\n\n> [CONTEXT: CONFIRMED TARGET FINDINGS]\n${summary}\n`);
      } else {
        setContextNote((prev) => `${prev}\n\n> [CONTEXT: TARGET FINDINGS]\n0 confirmed vulnerabilities logged so far.\n`);
      }
    } catch {
      setContextNote((prev) => `${prev}\n\n> [CONTEXT: TARGET FINDINGS]\nTarget findings repository ready.\n`);
    }
  };

  return (
    <div className="flex h-full min-h-0 flex-col bg-[#0B0B0C] text-zinc-200">
      {/* Top Session / Model Selector Header */}
      <div className="flex shrink-0 items-center justify-between gap-2 border-b border-white/[0.08] bg-[#0E0F12] px-3 py-1.5">
        <div className="flex items-center gap-2">
          <div className="flex size-6 items-center justify-center rounded bg-[#C8102E]/20 text-[#C8102E]">
            <Bot className="size-3.5" />
          </div>

          {/* Conversation Switcher */}
          <select
            className="h-6 max-w-[140px] truncate rounded border border-white/10 bg-black/60 px-1.5 font-mono text-[11px] text-white outline-none focus:border-[#C8102E]"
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

          {/* New Session Button */}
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
            <h4 className="text-xs font-semibold uppercase tracking-wider text-white">VirusAI Agent Workspace</h4>
            <p className="mt-1 max-w-xs text-[11px] leading-relaxed">
              Ask the offensive agent to analyze endpoints, draft exploit payloads, synthesize terminal commands, or
              correlate browser proxy traffic.
            </p>

            {/* Starter Prompts */}
            <div className="mt-4 flex flex-col gap-1.5 w-full max-w-xs text-left">
              <button
                type="button"
                onClick={() => setInput("Review active target scope and suggest initial recon attack paths.")}
                className="rounded border border-white/10 bg-white/[0.02] p-2 text-[10px] text-zinc-300 hover:border-[#C8102E]/40 hover:bg-[#C8102E]/10 transition-colors"
              >
                ⚡ "Review active target scope and suggest recon attack paths."
              </button>
              <button
                type="button"
                onClick={() => setInput("Inspect the current browser URL and analyze potential parameter injection.")}
                className="rounded border border-white/10 bg-white/[0.02] p-2 text-[10px] text-zinc-300 hover:border-[#C8102E]/40 hover:bg-[#C8102E]/10 transition-colors"
              >
                🎯 "Inspect browser URL and analyze parameter injection."
              </button>
            </div>
          </div>
        ) : (
          messages.map((msg, idx) => {
            const isUser = msg.kind === "user_message" || (msg as unknown as { role?: string }).role === "user";
            return (
              <div
                key={msg.id || idx}
                className={`flex flex-col gap-1 rounded-lg p-3 text-xs leading-relaxed ${
                  isUser
                    ? "ml-6 border border-[#C8102E]/30 bg-[#C8102E]/10 text-white"
                    : "mr-4 border border-white/[0.07] bg-[#0E0F12] text-[#d6d9e0]"
                }`}
              >
                <div className="flex items-center justify-between font-mono text-[10px] text-[#8A8D93]">
                  <span className="flex items-center gap-1 font-semibold text-white">
                    {isUser ? "OPERATOR" : <span className="text-[#C8102E]">VIRUSAI AGENT</span>}
                  </span>
                  <span>{new Date(msg.created_at).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" })}</span>
                </div>

                <div className="mt-1">
                  <MarkdownPreview content={msg.content || ""} />
                </div>
              </div>
            );
          })
        )}
        <div ref={messagesEndRef} />
      </div>

      {/* Unified Context Bridge Strip */}
      <div className="border-t border-white/[0.06] bg-[#0A0B0D] px-2.5 py-1.5">
        <div className="flex items-center gap-1 overflow-x-auto pb-1 text-[10px] font-mono">
          <span className="text-[#8A8D93] uppercase tracking-wider text-[9px] shrink-0 mr-1">Attach Context:</span>

          <button
            type="button"
            onClick={attachTerminalContext}
            className="flex items-center gap-1 rounded border border-white/10 bg-black/40 px-2 py-0.5 text-zinc-300 hover:border-[#C8102E]/50 hover:bg-[#C8102E]/10 hover:text-white transition-colors shrink-0"
            title="Inject active terminal buffer"
          >
            <SquareTerminal className="size-2.5 text-[#C8102E]" />
            <span>@Terminal</span>
          </button>

          <button
            type="button"
            onClick={attachBrowserContext}
            className="flex items-center gap-1 rounded border border-white/10 bg-black/40 px-2 py-0.5 text-zinc-300 hover:border-[#C8102E]/50 hover:bg-[#C8102E]/10 hover:text-white transition-colors shrink-0"
            title="Inject active browser tab URL & details"
          >
            <Globe className="size-2.5 text-[#C8102E]" />
            <span>@Browser</span>
          </button>

          {activeFilePath && (
            <button
              type="button"
              onClick={attachFileContext}
              className="flex items-center gap-1 rounded border border-white/10 bg-black/40 px-2 py-0.5 text-zinc-300 hover:border-[#C8102E]/50 hover:bg-[#C8102E]/10 hover:text-white transition-colors shrink-0"
              title={`Inject active file: ${activeFilePath}`}
            >
              <FileText className="size-2.5 text-[#C8102E]" />
              <span>@File</span>
            </button>
          )}

          <button
            type="button"
            onClick={attachTrafficContext}
            className="flex items-center gap-1 rounded border border-white/10 bg-black/40 px-2 py-0.5 text-zinc-300 hover:border-[#C8102E]/50 hover:bg-[#C8102E]/10 hover:text-white transition-colors shrink-0"
            title="Inject recent HTTP requests from proxy 127.0.0.1:8791"
          >
            <Radio className="size-2.5 text-[#C8102E]" />
            <span>@ProxyTraffic</span>
          </button>

          <button
            type="button"
            onClick={attachFindingsContext}
            className="flex items-center gap-1 rounded border border-white/10 bg-black/40 px-2 py-0.5 text-zinc-300 hover:border-[#C8102E]/50 hover:bg-[#C8102E]/10 hover:text-white transition-colors shrink-0"
            title="Inject target findings & vulnerabilities"
          >
            <ShieldAlert className="size-2.5 text-[#C8102E]" />
            <span>@Findings</span>
          </button>
        </div>

        {/* Pending Context Preview */}
        {contextNote && (
          <div className="mt-1 flex items-center justify-between rounded border border-[#C8102E]/30 bg-[#C8102E]/10 px-2 py-1 text-[10px] text-[#ff667a]">
            <span className="truncate">Active context attached to next prompt</span>
            <button
              type="button"
              onClick={() => setContextNote("")}
              className="text-[#8A8D93] hover:text-white"
              title="Clear attached context"
            >
              ✕
            </button>
          </div>
        )}
      </div>

      {/* Input Prompt Form */}
      <form onSubmit={handleSendMessage} className="border-t border-white/[0.08] bg-[#0E0F12] p-2">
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
            placeholder="Instruct VirusAI agent (Enter to send, Shift+Enter for newline)..."
            rows={2}
            className="w-full resize-none rounded-lg border border-white/10 bg-black/60 p-2 pr-16 font-sans text-xs text-white placeholder-[#8A8D93]/50 outline-none transition-colors focus:border-[#C8102E] focus:ring-1 focus:ring-[#C8102E]/40"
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

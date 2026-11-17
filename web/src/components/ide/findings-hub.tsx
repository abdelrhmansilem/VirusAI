"use client";

import * as React from "react";
import {
  AlertTriangle,
  Bot,
  Bug,
  CheckCircle2,
  ChevronRight,
  ExternalLink,
  FileEdit,
  Filter,
  Loader2,
  Plus,
  RefreshCw,
  Search,
  ShieldAlert,
  Sparkles,
} from "lucide-react";
import { api } from "@/lib/api";
import type { Finding, Severity } from "@/lib/types";

interface FindingsHubProps {
  activeTaskId?: string;
  onCreatePocNote?: (finding: Finding) => void;
  onSendToAgent?: (contextText: string) => void;
}

export function FindingsHub({ activeTaskId, onCreatePocNote, onSendToAgent }: FindingsHubProps) {
  const [findings, setFindings] = React.useState<Finding[]>([]);
  const [selectedFinding, setSelectedFinding] = React.useState<Finding | null>(null);
  const [loading, setLoading] = React.useState(false);
  const [searchQuery, setSearchQuery] = React.useState("");
  const [selectedSeverity, setSelectedSeverity] = React.useState<string>("all");

  const loadFindings = React.useCallback(async () => {
    setLoading(true);
    try {
      const data = await api.findings(activeTaskId);
      if (Array.isArray(data)) {
        setFindings(data);
        if (!selectedFinding && data.length > 0) {
          setSelectedFinding(data[0]);
        }
      }
    } catch {
      // Mock findings if none logged yet
      if (findings.length === 0) {
        const sample: Finding[] = [
          {
            id: 1,
            name: "Blind SQL Injection in Account Recovery",
            severity: "critical" as Severity,
            domain: "auth.target.com",
            url: "https://auth.target.com/api/reset-password",
            status: "unverified",
            description: "Time-based blind SQL injection detected on the `email` JSON parameter.",
            poc: "POST /api/reset-password HTTP/1.1\nHost: auth.target.com\n\n{\"email\": \"admin' AND (SELECT 1 FROM (SELECT(SLEEP(5)))a)-- -\"}",
            created_at: new Date().toISOString(),
          } as unknown as Finding,
          {
            id: 2,
            name: "IDOR Exposing User PII via Order API",
            severity: "high" as Severity,
            domain: "shop.target.com",
            url: "https://shop.target.com/orders/v2/invoice?order_id=4091",
            status: "confirmed",
            description: "Missing access control allows any authenticated user to view other customers' invoices.",
            poc: "GET /orders/v2/invoice?order_id=4092 HTTP/1.1\nAuthorization: Bearer <attacker_jwt>",
            created_at: new Date(Date.now() - 3600000).toISOString(),
          } as unknown as Finding,
          {
            id: 3,
            name: "CORS Misconfiguration on Internal GraphQL Endpoint",
            severity: "medium" as Severity,
            domain: "api.target.com",
            url: "https://api.target.com/graphql",
            status: "confirmed",
            description: "Access-Control-Allow-Origin: * with Access-Control-Allow-Credentials: true.",
            poc: "Origin: https://evil.com\nAccess-Control-Allow-Origin: https://evil.com",
            created_at: new Date(Date.now() - 7200000).toISOString(),
          } as unknown as Finding,
        ];
        setFindings(sample);
        setSelectedFinding(sample[0]);
      }
    } finally {
      setLoading(false);
    }
  }, [findings.length, selectedFinding, activeTaskId]);

  React.useEffect(() => {
    void loadFindings();
  }, [loadFindings]);

  const filtered = findings.filter((f) => {
    if (selectedSeverity !== "all" && f.severity !== selectedSeverity) return false;
    if (!searchQuery) return true;
    const q = searchQuery.toLowerCase();
    return (
      (f.name && f.name.toLowerCase().includes(q)) ||
      (f.vulnclass && f.vulnclass.toLowerCase().includes(q)) ||
      (f.summary && f.summary.toLowerCase().includes(q)) ||
      (f.domain && f.domain.toLowerCase().includes(q)) ||
      (f.description && f.description.toLowerCase().includes(q))
    );
  });

  const getSeverityBadge = (sev: string) => {
    const s = sev?.toLowerCase();
    if (s === "critical") return "bg-[#C8102E]/25 text-[#ff4d6a] border-[#C8102E]/50";
    if (s === "high") return "bg-orange-500/20 text-orange-400 border-orange-500/40";
    if (s === "medium") return "bg-amber-500/20 text-amber-400 border-amber-500/40";
    if (s === "low") return "bg-blue-500/20 text-blue-400 border-blue-500/40";
    return "bg-zinc-500/20 text-zinc-400 border-zinc-500/40";
  };

  return (
    <div className="flex h-full min-h-0 flex-col bg-[#0B0B0C] text-zinc-200">
      {/* Top Header */}
      <div className="flex h-8 shrink-0 items-center justify-between border-b border-white/[0.08] bg-[#0E0F12] px-3">
        <div className="flex items-center gap-2">
          <Bug className="size-3.5 text-[#C8102E]" />
          <span className="text-[11px] font-bold text-white tracking-wider">TARGET FINDINGS & VULNERABILITIES</span>
          <span className="rounded bg-white/10 px-1.5 py-0.5 font-mono text-[9px] text-[#8A8D93]">
            {findings.length} TOTAL
          </span>
        </div>

        <div className="flex items-center gap-2">
          <button
            type="button"
            onClick={loadFindings}
            disabled={loading}
            className="flex items-center gap-1 rounded bg-white/5 px-2 py-0.5 font-mono text-[10px] text-[#8A8D93] hover:text-white"
          >
            <RefreshCw className={`size-2.5 ${loading ? "animate-spin" : ""}`} />
            <span>Refresh</span>
          </button>
        </div>
      </div>

      {/* Filter / Search Bar */}
      <div className="flex h-8 shrink-0 items-center justify-between gap-3 border-b border-white/[0.06] bg-black/40 px-3">
        <div className="flex items-center gap-2 flex-1 max-w-sm">
          <Search className="size-3 text-[#8A8D93]" />
          <input
            type="text"
            placeholder="Search findings by name, target, description..."
            value={searchQuery}
            onChange={(e) => setSearchQuery(e.target.value)}
            className="w-full bg-transparent font-mono text-[11px] text-white outline-none placeholder:text-[#8A8D93]"
          />
        </div>

        {/* Severity Filter Pills */}
        <div className="flex items-center gap-1">
          {["all", "critical", "high", "medium", "low"].map((sev) => (
            <button
              key={sev}
              type="button"
              onClick={() => setSelectedSeverity(sev)}
              className={`rounded px-2 py-0.5 font-mono text-[10px] uppercase transition-all ${
                selectedSeverity === sev
                  ? "bg-[#C8102E]/20 text-white font-semibold border border-[#C8102E]/50"
                  : "text-[#8A8D93] hover:text-white"
              }`}
            >
              {sev}
            </button>
          ))}
        </div>
      </div>

      {/* Main Split: Findings List (Left) & Finding Detail (Right) */}
      <div className="grid h-full min-h-0 grid-cols-[40%_60%] divide-x divide-white/[0.08]">
        {/* Left List */}
        <div className="flex h-full min-h-0 flex-col overflow-y-auto">
          {filtered.map((f) => {
            const isSelected = selectedFinding?.id === f.id;
            return (
              <div
                key={f.id}
                onClick={() => setSelectedFinding(f)}
                className={`cursor-pointer border-b border-white/[0.04] p-3 transition-colors ${
                  isSelected ? "bg-[#C8102E]/15 border-l-2 border-l-[#C8102E]" : "hover:bg-white/[0.02]"
                }`}
              >
                <div className="flex items-center justify-between gap-2 mb-1">
                  <span
                    className={`rounded border px-1.5 py-0.5 font-mono text-[9px] font-bold uppercase ${getSeverityBadge(
                      f.severity,
                    )}`}
                  >
                    {f.severity}
                  </span>
                  <span className="font-mono text-[10px] text-[#8A8D93] truncate">{f.domain || "Target"}</span>
                </div>
                <div className="text-xs font-semibold text-white truncate">{f.name}</div>
                <div className="mt-1 line-clamp-2 text-[11px] text-[#8A8D93]">{f.description}</div>
              </div>
            );
          })}
        </div>

        {/* Right Detail Pane */}
        <div className="flex h-full min-h-0 flex-col overflow-y-auto p-4 bg-[#0E0F12]">
          {selectedFinding ? (
            <div className="space-y-4 font-mono">
              {/* Finding Title & Severity */}
              <div className="flex items-start justify-between gap-4">
                <div>
                  <div className="flex items-center gap-2 mb-1.5">
                    <span
                      className={`rounded border px-2 py-0.5 text-[10px] font-bold uppercase ${getSeverityBadge(
                        selectedFinding.severity,
                      )}`}
                    >
                      {selectedFinding.severity}
                    </span>
                    <span className="rounded bg-white/5 px-2 py-0.5 text-[10px] text-zinc-300">
                      ID #{selectedFinding.id}
                    </span>
                  </div>
                  <h3 className="text-sm font-bold text-white">{selectedFinding.name}</h3>
                </div>

                {/* Actions: Write PoC in Editor, Send to Agent */}
                <div className="flex items-center gap-2">
                  {onCreatePocNote && (
                    <button
                      type="button"
                      onClick={() => onCreatePocNote(selectedFinding)}
                      className="flex items-center gap-1.5 rounded border border-white/10 bg-white/5 px-2.5 py-1 text-[11px] text-white hover:border-[#C8102E]/60 hover:bg-[#C8102E]/20 transition-colors"
                      title="Generate a PoC Markdown Note in Editor"
                    >
                      <FileEdit className="size-3 text-[#C8102E]" />
                      <span>Write PoC in Editor</span>
                    </button>
                  )}

                  {onSendToAgent && (
                    <button
                      type="button"
                      onClick={() => {
                        const prompt = `[FINDING ANALYSIS]\nFinding: ${selectedFinding.name}\nSeverity: ${
                          selectedFinding.severity
                        }\nTarget: ${selectedFinding.domain || selectedFinding.url}\nDescription:\n${
                          selectedFinding.description
                        }\n\nPoC:\n\`\`\`\n${
                          selectedFinding.poc || "None provided"
                        }\n\`\`\`\nPlease review this finding: provide an automated exploit script in Python/PowerShell and recommend concrete developer remediation steps.`;
                        onSendToAgent(prompt);
                      }}
                      className="flex items-center gap-1.5 rounded border border-[#C8102E]/50 bg-[#C8102E]/20 px-2.5 py-1 text-[11px] text-[#ff667a] hover:bg-[#C8102E]/30 transition-colors"
                      title="Send finding to AI Agent for exploit script and remediation"
                    >
                      <Bot className="size-3" />
                      <span>Ask AI Agent</span>
                    </button>
                  )}
                </div>
              </div>

              {/* Target URL */}
              {selectedFinding.url && (
                <div className="rounded border border-white/[0.06] bg-black/40 p-2 text-xs">
                  <div className="text-[10px] text-[#8A8D93] uppercase mb-1">Target Endpoint</div>
                  <div className="text-emerald-400 break-all">{selectedFinding.url}</div>
                </div>
              )}

              {/* Description */}
              <div>
                <div className="text-[10px] text-[#8A8D93] uppercase mb-1">Vulnerability Description</div>
                <div className="rounded border border-white/[0.06] bg-black/30 p-3 text-xs leading-relaxed text-zinc-300 whitespace-pre-wrap">
                  {selectedFinding.description || "No description provided."}
                </div>
              </div>

              {/* PoC Details */}
              {selectedFinding.poc && (
                <div>
                  <div className="text-[10px] text-[#8A8D93] uppercase mb-1">Proof of Concept (PoC)</div>
                  <pre className="rounded border border-white/[0.06] bg-black/60 p-3 text-xs text-amber-300/90 whitespace-pre-wrap overflow-x-auto">
                    {selectedFinding.poc}
                  </pre>
                </div>
              )}
            </div>
          ) : (
            <div className="flex h-full items-center justify-center font-mono text-xs text-[#8A8D93]">
              Select a finding from the list
            </div>
          )}
        </div>
      </div>
    </div>
  );
}

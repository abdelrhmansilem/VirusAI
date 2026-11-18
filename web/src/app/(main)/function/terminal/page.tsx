"use client";

import * as React from "react";
import { Plus, RefreshCw, SquareTerminal, Terminal as TerminalIcon, X } from "lucide-react";
import { TerminalView } from "@/components/ide/terminal-pane";
import { auth } from "@/lib/auth";

interface ShellProfile {
  id: string;
  label: string;
  default?: boolean;
}

interface Tab {
  id: string;
  profile: string;
  label: string;
}

export default function TerminalPage() {
  const [profiles, setProfiles] = React.useState<ShellProfile[]>([
    { id: "powershell", label: "PowerShell", default: true },
  ]);
  const [tabs, setTabs] = React.useState<Tab[]>([
    { id: "term-1", profile: "powershell", label: "PowerShell" },
  ]);
  const [activeTab, setActiveTab] = React.useState("term-1");

  React.useEffect(() => {
    const token = auth.getToken();
    // Never send "Bearer " with an empty token: extractToken treats that prefix as
    // authoritative and would ignore an otherwise-valid HttpOnly auth cookie.
    void fetch("/api/pty/profiles", {
      headers: token ? { Authorization: `Bearer ${token}` } : {},
    })
      .then((res) => (res.ok ? res.json() : null))
      .then((data: { profiles?: ShellProfile[] } | null) => {
        if (data?.profiles?.length) {
          setProfiles(data.profiles);
        }
      })
      .catch(() => undefined);
  }, []);

  const addTab = (profileId: string) => {
    const p = profiles.find((x) => x.id === profileId);
    const newId = `term-${Date.now()}`;
    const newTab: Tab = {
      id: newId,
      profile: profileId,
      label: p?.label || profileId,
    };
    setTabs((prev) => [...prev, newTab]);
    setActiveTab(newId);
  };

  const closeTab = (id: string) => {
    if (tabs.length <= 1) return;
    const remaining = tabs.filter((t) => t.id !== id);
    setTabs(remaining);
    if (activeTab === id) {
      setActiveTab(remaining[remaining.length - 1].id);
    }
  };

  return (
    <div data-content-padding="false" className="flex h-full w-full flex-col bg-background text-foreground">
      {/* Top Terminal Bar */}
      <div className="flex h-10 shrink-0 items-center justify-between border-b border-border bg-card/60 backdrop-blur-xs px-3">
        <div className="flex items-center gap-2">
          <div className="flex items-center gap-1.5 text-xs font-bold font-mono text-foreground mr-2">
            <SquareTerminal className="size-4 text-[#C8102E]" />
            <span>TERMINAL WORKSPACE</span>
          </div>

          {/* Terminal Tabs */}
          <div className="flex items-center gap-1">
            {tabs.map((tab) => (
              <div
                key={tab.id}
                onClick={() => setActiveTab(tab.id)}
                className={`flex items-center gap-1.5 rounded-t px-3 py-1 font-mono text-[11px] cursor-pointer transition-colors ${
                  activeTab === tab.id
                    ? "bg-accent text-foreground border-b-2 border-[#C8102E] font-semibold"
                    : "text-muted-foreground hover:text-foreground hover:bg-accent/40"
                }`}
              >
                <span>{tab.label}</span>
                {tabs.length > 1 && (
                  <button
                    type="button"
                    onClick={(e) => {
                      e.stopPropagation();
                      closeTab(tab.id);
                    }}
                    className="rounded p-0.5 text-muted-foreground hover:text-foreground hover:bg-muted"
                  >
                    <X className="size-3" />
                  </button>
                )}
              </div>
            ))}
          </div>
        </div>

        {/* Profile Switcher & New Tab */}
        <div className="flex items-center gap-2">
          <select
            className="h-7 rounded border border-border bg-background px-2 font-mono text-[11px] text-foreground outline-none"
            onChange={(e) => addTab(e.target.value)}
            defaultValue=""
          >
            <option value="" disabled>
              + New Shell Session
            </option>
            {profiles.map((p) => (
              <option key={p.id} value={p.id}>
                {p.label}
              </option>
            ))}
            {profiles.length === 0 && (
              <>
                <option value="powershell">PowerShell</option>
                <option value="cmd">Command Prompt</option>
                <option value="wsl">WSL / Bash</option>
              </>
            )}
          </select>
        </div>
      </div>

      {/* Terminal Viewport */}
      <div className="relative min-h-0 flex-1 bg-[#0B0B0C] p-2">
        {tabs.map((tab) => (
          <div key={tab.id} className={activeTab === tab.id ? "h-full w-full" : "hidden"}>
            <TerminalView profile={tab.profile} />
          </div>
        ))}
      </div>
    </div>
  );
}

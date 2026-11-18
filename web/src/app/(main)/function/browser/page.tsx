"use client";

import * as React from "react";
import { Globe, Plus, ShieldCheck, X } from "lucide-react";
import { BrowserPane } from "@/components/ide/browser-pane";

interface Tab {
  id: string;
  url: string;
  label: string;
}

export default function BrowserPage() {
  const [tabs, setTabs] = React.useState<Tab[]>([
    { id: "tab-1", url: "https://www.google.com", label: "Google" },
  ]);
  const [activeTab, setActiveTab] = React.useState("tab-1");

  const addTab = () => {
    const newId = `tab-${Date.now()}`;
    const newTab: Tab = {
      id: newId,
      url: "",
      label: "New Tab",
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
      {/* Top Browser Tabs Header */}
      <div className="flex h-10 shrink-0 items-center justify-between border-b border-border bg-card/60 backdrop-blur-xs px-3">
        <div className="flex items-center gap-2">
          <div className="flex items-center gap-1.5 text-xs font-bold font-mono text-foreground mr-2">
            <Globe className="size-4 text-blue-500" />
            <span>SECURITY BROWSER</span>
          </div>

          <div className="flex items-center gap-1">
            {tabs.map((tab) => (
              <div
                key={tab.id}
                onClick={() => setActiveTab(tab.id)}
                className={`flex items-center gap-1.5 rounded-t px-3 py-1 font-mono text-[11px] cursor-pointer transition-colors ${
                  activeTab === tab.id
                    ? "bg-accent text-foreground border-b-2 border-blue-500 font-semibold"
                    : "text-muted-foreground hover:text-foreground hover:bg-accent/40"
                }`}
              >
                <span className="max-w-[120px] truncate">{tab.label}</span>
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

        <div className="flex items-center gap-2">
          <button
            type="button"
            onClick={addTab}
            className="flex items-center gap-1 rounded border border-border bg-background px-2 py-1 font-mono text-[11px] text-foreground hover:bg-accent transition-colors"
          >
            <Plus className="size-3.5" />
            <span>New Tab</span>
          </button>
          <span className="flex items-center gap-1 font-mono text-[10px] text-emerald-500">
            <ShieldCheck className="size-3" />
            <span>Proxy 8791 Active</span>
          </span>
        </div>
      </div>

      {/* Browser Viewport */}
      <div className="relative min-h-0 flex-1 bg-background">
        {tabs.map((tab) => (
          <div key={tab.id} className={activeTab === tab.id ? "h-full w-full" : "hidden"}>
            <BrowserPane
              tabId={tab.id}
              active={activeTab === tab.id}
              initialUrl={tab.url}
              visible={activeTab === tab.id}
              onUrlChange={(newUrl) => {
                setTabs((prev) =>
                  prev.map((t) => {
                    if (t.id !== tab.id) return t;
                    let label = "Browser";
                    try {
                      const u = new URL(newUrl);
                      label = u.hostname.replace(/^www\./, "");
                    } catch (_) {
                      label = newUrl.slice(0, 16) || "New Tab";
                    }
                    return { ...t, url: newUrl, label };
                  })
                );
              }}
            />
          </div>
        ))}
      </div>
    </div>
  );
}

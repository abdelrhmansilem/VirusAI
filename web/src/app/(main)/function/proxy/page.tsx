"use client";

import * as React from "react";
import { ProxyWorkbench } from "@/components/ide/proxy-workbench";
import { useOmniAgentStore } from "@/stores/omni-agent-store";

export default function ProxyPage() {
  const toggleAgent = useOmniAgentStore((s) => s.toggleOpen);

  const handleSendToAgent = (prompt: string) => {
    useOmniAgentStore.getState().setInjectedPrompt(prompt);
    useOmniAgentStore.getState().setOpen(true);
  };

  return (
    <div className="flex h-[calc(100vh-var(--dashboard-header-height))] w-full flex-col bg-background text-foreground">
      <ProxyWorkbench onSendToAgent={handleSendToAgent} />
    </div>
  );
}

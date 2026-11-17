"use client";

import { IdeShell } from "@/components/ide/ide-shell";

export default function IdePage() {
  return (
    <div className="h-[calc(100vh-var(--dashboard-header-height,3rem))] w-full overflow-hidden">
      <IdeShell />
    </div>
  );
}

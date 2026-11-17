"use client";

import { IdeShell } from "@/components/ide/ide-shell";

export default function IdePage() {
  return (
    <div data-content-padding="false" className="h-full w-full overflow-hidden">
      <IdeShell />
    </div>
  );
}

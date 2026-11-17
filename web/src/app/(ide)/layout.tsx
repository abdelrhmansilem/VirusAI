"use client";

import type { ReactNode } from "react";
import * as React from "react";

import { auth } from "@/lib/auth";

/**
 * Auth gate for the workspace routes.
 *
 * Same rule as the main layout — no token, no render — but without the console
 * sidebar: the IDE owns the full window.
 */
export default function IdeLayout({ children }: Readonly<{ children: ReactNode }>) {
  const [authed, setAuthed] = React.useState(false);

  React.useEffect(() => {
    if (auth.getToken()) {
      setAuthed(true);
      return;
    }
    auth.clearToken();
    window.location.href = "/login";
  }, []);

  if (!authed) return null;
  return <div className="h-screen w-screen overflow-hidden bg-[#0b0d10]">{children}</div>;
}

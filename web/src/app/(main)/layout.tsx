"use client";

import type { ReactNode } from "react";
import * as React from "react";

import { AppSidebar } from "@/app/(main)/_components/sidebar/app-sidebar";
import { GlobalOmniAgent } from "@/components/agent/global-omni-agent";
import { SidebarInset, SidebarProvider } from "@/components/ui/sidebar";
import { auth } from "@/lib/auth";
import { getClientCookie } from "@/lib/cookie.client";
import {
  SIDEBAR_COLLAPSIBLE_VALUES,
  SIDEBAR_VARIANT_VALUES,
  type SidebarCollapsible,
  type SidebarVariant,
} from "@/lib/preferences/layout";
import { PREFERENCE_DEFAULTS } from "@/lib/preferences/preferences-config";
import { cn } from "@/lib/utils";
import { useOmniAgentStore } from "@/stores/omni-agent-store";

import { MainContent } from "./_components/main-content";

// Reads a layout-critical preference from the browser cookie (falls back to the
// default during static-export prerender where document is unavailable). Kept
// fully client-side so the app can be statically exported — no Server Actions /
// next/headers.
function readPref<T extends string>(key: string, allowed: readonly T[], fallback: T): T {
  if (typeof document === "undefined") return fallback;
  const value = getClientCookie(key);
  return value && (allowed as readonly string[]).includes(value) ? (value as T) : fallback;
}

export default function Layout({ children }: Readonly<{ children: ReactNode }>) {
  // Client-side auth gate — replaces the Next proxy/middleware that static export
  // disables. No token → bounce to /login; render nothing until confirmed so no
  // protected UI (or its API calls) flashes for a logged-out visitor.
  const [authed, setAuthed] = React.useState(false);
  React.useEffect(() => {
    if (process.env.NEXT_PUBLIC_MOCK === "1") {
      setAuthed(true);
      return;
    }
    // The JWT lives in an HttpOnly cookie, so on a reload the in-memory token is
    // gone even though the session is valid. Ask the backend to verify the cookie
    // instead of trusting auth.getToken() (which would cause a false redirect loop).
    let active = true;
    void (async () => {
      try {
        const res = await fetch("/api/auth/me", { credentials: "same-origin" });
        if (res.ok) {
          if (active) setAuthed(true);
          return;
        }
      } catch {
        // Network failure is treated as unauthenticated below.
      }
      if (!active) return;
      auth.clearToken();
      window.location.href = "/login";
    })();
    return () => {
      active = false;
    };
  }, []);

  const defaultOpen = typeof document === "undefined" ? true : getClientCookie("sidebar_state") !== "false";
  const variant = readPref<SidebarVariant>(
    "sidebar_variant",
    SIDEBAR_VARIANT_VALUES,
    PREFERENCE_DEFAULTS.sidebar_variant,
  );
  const collapsible = readPref<SidebarCollapsible>(
    "sidebar_collapsible",
    SIDEBAR_COLLAPSIBLE_VALUES,
    PREFERENCE_DEFAULTS.sidebar_collapsible,
  );

  const isAgentOpen = useOmniAgentStore((s) => s.isOpen);
  const isAgentExpanded = useOmniAgentStore((s) => s.isExpanded);

  if (!authed) return null;

  return (
    <SidebarProvider
      defaultOpen={defaultOpen}
      className="h-svh max-h-svh overflow-hidden"
      style={
        {
          "--sidebar-width": "calc(var(--spacing) * 68)",
        } as React.CSSProperties
      }
    >
      <AppSidebar variant={variant} collapsible={collapsible} />
      <SidebarInset
        className={cn(
          "[html[data-content-layout=centered]_&>*]:mx-auto",
          "[html[data-content-layout=centered]_&>*]:w-full",
          "[html[data-content-layout=centered]_&>*]:max-w-screen-2xl",
          "peer-data-[variant=inset]:border",
          "[--dashboard-header-height:--spacing(12)]",
          "h-svh max-h-svh overflow-hidden flex flex-col min-w-0 transition-[margin] duration-300",
          "md:peer-data-[variant=inset]:h-[calc(100svh-1rem)] md:peer-data-[variant=inset]:max-h-[calc(100svh-1rem)]",
          isAgentOpen && (isAgentExpanded ? "mr-0 md:mr-[75vw] lg:mr-[60vw]" : "mr-0 sm:mr-[480px] md:mr-[540px]"),
        )}
      >
        {/* UpdateBanner unmounted for 0.1.0-beta: the updater runs in the main
            process, but no release channel exists yet and the strip rendered an
            empty amber bar on top of the app. Remount when the first tag ships. */}
        <MainContent>{children}</MainContent>
      </SidebarInset>
      <GlobalOmniAgent />
    </SidebarProvider>
  );
}

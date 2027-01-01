"use client";

import * as React from "react";

import { BoxesIcon, CircleAlertIcon, CircleCheckIcon, RefreshCwIcon } from "lucide-react";

import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardAction, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Spinner } from "@/components/ui/spinner";
import { api } from "@/lib/api";
import type { StrixCheck, StrixPreflight } from "@/lib/api/strix";
import { cn } from "@/lib/utils";

// 021 T003: the external engine, shown as what it is - off by default, with the
// check that is standing in the way named and quoted. The task line named
// `web/src/pages/ExternalEngines.tsx`; the app is Next.js App Router and has no
// `src/pages`, and this is a system capability rather than a function page, so
// it lives under /system with the other engine surfaces.
//
// Read-only on purpose: enabling the capability is an explicit operator write.
// A page that enabled it on load would be the opposite of FR-001.
export default function ExternalEnginesPage() {
  const [data, setData] = React.useState<StrixPreflight | null>(null);
  const [loading, setLoading] = React.useState(true);
  const [error, setError] = React.useState("");

  const load = React.useCallback(() => {
    setLoading(true);
    api
      .strixPreflight()
      .then((r) => {
        setData(r);
        setError("");
      })
      .catch((e: unknown) => {
        setData(null);
        setError(e instanceof Error ? e.message : "Could not read the preflight");
      })
      .finally(() => setLoading(false));
  }, []);

  React.useEffect(() => {
    load();
  }, [load]);

  const ready = !!data && data.config.enabled && data.docker.ok && data.binary.ok;

  return (
    <div className="mx-auto flex w-full max-w-4xl flex-col gap-4 p-6">
      <Card>
        <CardHeader>
          <CardTitle className="flex items-center gap-2 text-sm">
            <BoxesIcon className="size-4" /> External engines
          </CardTitle>
          <CardDescription className="text-xs">
            An optional second engine, run as a local process. Off unless an operator turns it on, and fenced to a lab
            allowlist when it is on - its container does not inherit this product&apos;s scope gate.
          </CardDescription>
          <CardAction>
            <Button size="sm" variant="outline" onClick={load} disabled={loading}>
              <RefreshCwIcon /> Refresh
            </Button>
          </CardAction>
        </CardHeader>
        <CardContent className="flex flex-col gap-4">
          {loading && !data ? (
            <div className="flex items-center gap-2 text-xs text-muted-foreground">
              <Spinner /> Reading the preflight…
            </div>
          ) : error ? (
            <div className="rounded-md border border-destructive/40 bg-destructive/10 px-3 py-2 text-xs text-destructive">
              {error}
            </div>
          ) : data ? (
            <>
              <div className="flex flex-wrap items-center gap-2">
                <Badge variant={ready ? "default" : "secondary"}>{ready ? "Ready" : "Off"}</Badge>
                <Badge variant="outline">policy: {data.config.policy}</Badge>
                <Badge variant="outline">max concurrent: {data.config.max_concurrent}</Badge>
                {data.config.provider_profile ? (
                  <Badge variant="outline">profile: {data.config.provider_profile}</Badge>
                ) : null}
              </div>

              {data.disabled_reason ? (
                <div className="rounded-md border border-amber-500/40 bg-amber-500/10 px-3 py-2 text-xs text-amber-700 dark:text-amber-400">
                  {data.disabled_reason}
                </div>
              ) : null}

              <div className="flex flex-col divide-y rounded-md border">
                <CheckRow check={data.docker} label="Docker" />
                <CheckRow check={data.binary} label="Strix" />
              </div>

              <p className="text-[11px] text-muted-foreground">
                Each check runs on its own, so a missing Docker does not hide a present binary. This page never enables
                the engine: turning it on is an explicit settings change, and a scan start refuses until it is on.
              </p>
            </>
          ) : null}
        </CardContent>
      </Card>
    </div>
  );
}

function CheckRow({ check, label }: { check: StrixCheck; label: string }) {
  return (
    <div className="flex items-start gap-3 px-3 py-2">
      {check.ok ? (
        <CircleCheckIcon className="mt-0.5 size-4 shrink-0 text-emerald-600" />
      ) : (
        <CircleAlertIcon className="mt-0.5 size-4 shrink-0 text-amber-600" />
      )}
      <div className="min-w-0">
        <div className="text-xs font-medium">{label}</div>
        <div
          className={cn(
            "font-mono text-[11px] break-words",
            check.ok ? "text-muted-foreground" : "text-amber-700 dark:text-amber-400",
          )}
        >
          {check.detail || (check.ok ? "ok" : "no detail")}
        </div>
      </div>
    </div>
  );
}

"use client";

// 024 T014: the family roster. Nine specialist roles, each owning a closed set of
// vulnerability classes, shown as the engine enforces them. Read-only: the
// manifest is embedded in the binary, so this page reports and never edits.
//
// The point of the page is coverage a reader can check: which family owns which
// class, and how many classes each one carries. A class that appears under two
// families is a documented shared class and is called out as such.

import * as React from "react";

import { Loader2Icon, RefreshCwIcon, UsersIcon } from "lucide-react";

import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { api } from "@/lib/api";
import type { FamilyRoster, FamilyRosterEntry } from "@/lib/types";
import { cn } from "@/lib/utils";

// Acronyms do not survive CSS capitalization, and a roster that reads "Llm
// Security" or "Api" looks like it was generated rather than written.
const FAMILY_LABEL: Record<string, string> = {
  api: "API",
  "llm-security": "LLM security",
  "client-side": "Client-side",
  "access-auth": "Access and auth",
  "request-forgery": "Request forgery",
  "file-path": "File and path",
  "business-logic": "Business logic",
  infra: "Infrastructure",
  injection: "Injection",
};

function familyLabel(family: string): string {
  return FAMILY_LABEL[family] ?? family;
}

function FamilyCard({ entry, shared }: { entry: FamilyRosterEntry; shared: Set<string> }) {
  const [open, setOpen] = React.useState(false);
  return (
    <Card>
      <CardHeader className="pb-3">
        <div className="flex items-start justify-between gap-3">
          <div className="min-w-0">
            <CardTitle className="text-base">{familyLabel(entry.family)}</CardTitle>
            <CardDescription className="font-mono text-xs">{entry.role}</CardDescription>
          </div>
          <Badge variant="secondary">{entry.class_count} classes</Badge>
        </div>
      </CardHeader>
      <CardContent className="space-y-3">
        <button
          type="button"
          className="text-xs text-muted-foreground underline-offset-2 hover:underline"
          onClick={() => setOpen((v) => !v)}
        >
          {open ? "Hide the class list" : "Show the class list"}
        </button>
        {open ? (
          <ul className="flex flex-wrap gap-1">
            {entry.classes.map((c) => (
              <li key={c}>
                <Badge variant={shared.has(c) ? "outline" : "secondary"} className="font-mono text-[11px]">
                  {c}
                </Badge>
              </li>
            ))}
          </ul>
        ) : null}
      </CardContent>
    </Card>
  );
}

export default function FamiliesPage() {
  const [roster, setRoster] = React.useState<FamilyRoster | null>(null);
  const [loading, setLoading] = React.useState(true);
  const [error, setError] = React.useState("");

  const load = React.useCallback(() => {
    setLoading(true);
    setError("");
    api
      .families()
      .then((r) => setRoster(r))
      .catch((err: unknown) => setError(err instanceof Error ? err.message : "failed to load the roster"))
      .finally(() => setLoading(false));
  }, []);

  React.useEffect(() => {
    load();
  }, [load]);

  const shared = React.useMemo(() => new Set((roster?.shared ?? []).map((s) => s.class)), [roster]);

  return (
    <div className="space-y-6 p-6">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <h1 className="flex items-center gap-2 text-xl font-semibold">
            <UsersIcon className="size-5" />
            Agent families
          </h1>
          <p className="mt-1 text-sm text-muted-foreground">
            Nine specialist roles, each owning a closed set of vulnerability classes. A family records candidates only
            for the classes it owns; a class no family owns cannot be marked specialist-validated.
          </p>
        </div>
        <Button variant="outline" size="sm" onClick={load} disabled={loading}>
          <RefreshCwIcon className={cn("size-4", loading && "animate-spin")} />
          Refresh
        </Button>
      </div>

      {error ? (
        <Card className="border-destructive/50">
          <CardContent className="py-4 text-sm text-destructive">{error}</CardContent>
        </Card>
      ) : null}

      {loading && !roster ? (
        <div className="flex items-center gap-2 text-sm text-muted-foreground">
          <Loader2Icon className="size-4 animate-spin" />
          Loading the roster
        </div>
      ) : null}

      {roster ? (
        <>
          <div className="flex flex-wrap items-center gap-2 text-sm text-muted-foreground">
            <Badge variant="secondary">{roster.families.length} families</Badge>
            <Badge variant="secondary">{roster.total_classes} classes</Badge>
            <span className="font-mono text-xs">manifest v{roster.version}</span>
          </div>

          <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-3">
            {roster.families.map((entry) => (
              <FamilyCard key={entry.role} entry={entry} shared={shared} />
            ))}
          </div>

          {roster.shared.length > 0 ? (
            <Card>
              <CardHeader className="pb-2">
                <CardTitle className="text-base">Shared classes</CardTitle>
                <CardDescription>
                  A class two families both own. Each one is declared in the manifest with its reason.
                </CardDescription>
              </CardHeader>
              <CardContent className="space-y-1 text-sm">
                {roster.shared.map((s) => (
                  <div key={s.class} className="flex flex-wrap items-baseline gap-2">
                    <span className="font-mono text-xs">{s.class}</span>
                    <span className="text-muted-foreground">{s.families.join(", ")}</span>
                    <span className="text-xs text-muted-foreground">{s.reason}</span>
                  </div>
                ))}
              </CardContent>
            </Card>
          ) : null}

          <p className="text-xs text-muted-foreground">Taxonomy: {roster.source}</p>
        </>
      ) : null}
    </div>
  );
}

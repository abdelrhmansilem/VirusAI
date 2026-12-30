"use client";

// 024 T023: the candidate ledger, grouped by root cause.
//
// The question this page answers is the manager's: what did we find, and who
// found it twice. A group is one root cause; inside it are the candidates that
// share that wording, each with the actors who submitted it, so a duplicate shows
// up as three names on one candidate rather than three candidates.
//
// Read-only. Candidates arrive through the ledger submit endpoint, which the
// engine's tools call; nothing here writes.

import * as React from "react";

import { ChevronDownIcon, ChevronRightIcon, Loader2Icon, RefreshCwIcon } from "lucide-react";

import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { api } from "@/lib/api";
import type { LedgerCandidate, LedgerGroup, LedgerView } from "@/lib/types";
import { cn } from "@/lib/utils";

function formatTime(value: string): string {
  if (!value) return "";
  const d = new Date(value);
  if (Number.isNaN(d.getTime())) return value;
  return d.toLocaleString();
}

function CandidateRow({ candidate }: { candidate: LedgerCandidate }) {
  return (
    <div className="rounded-md border border-border/60 p-3">
      <div className="flex flex-wrap items-center gap-2">
        <Badge variant="secondary" className="font-mono text-[11px]">
          {candidate.class || "unclassified"}
        </Badge>
        <span className="font-mono text-xs break-all">{candidate.target}</span>
        {candidate.owner_role ? (
          <Badge variant="outline" className="font-mono text-[11px]">
            {candidate.owner_role}
          </Badge>
        ) : (
          // FR-003: a class no family owns is a candidate, and saying so is more
          // useful than leaving the field blank.
          <Badge variant="outline" className="text-[11px]">
            unowned class
          </Badge>
        )}
        <Badge variant="secondary" className="text-[11px]">
          {candidate.state}
        </Badge>
      </div>

      <div className="mt-2 flex flex-wrap items-center gap-2 text-xs text-muted-foreground">
        <span>Submitted by</span>
        {candidate.submissions.length === 0 ? (
          <span className="italic">nobody recorded</span>
        ) : (
          candidate.submissions.map((s, i) => (
            <span key={`${s.actor}-${i}`} className="flex items-center gap-1">
              <span className="font-mono">{s.actor}</span>
              <Badge variant={s.dedup_outcome === "new" ? "secondary" : "outline"} className="text-[10px]">
                {s.dedup_outcome}
              </Badge>
            </span>
          ))
        )}
      </div>

      {candidate.evidence.length > 0 ? (
        <div className="mt-2 flex flex-wrap gap-1 text-[11px] text-muted-foreground">
          {candidate.evidence.map((path) => (
            <span key={path} className="font-mono">
              {path}
            </span>
          ))}
        </div>
      ) : null}

      <div className="mt-1 text-[11px] text-muted-foreground">
        first seen {formatTime(candidate.created_at)}
        {candidate.updated_at !== candidate.created_at ? `, last submitted ${formatTime(candidate.updated_at)}` : ""}
      </div>
    </div>
  );
}

function GroupCard({ group }: { group: LedgerGroup }) {
  const [open, setOpen] = React.useState(true);
  const submissions = group.candidates.reduce((n, c) => n + c.submissions.length, 0);
  return (
    <Card>
      <CardHeader className="pb-3">
        <div className="flex items-start justify-between gap-3">
          <button type="button" className="flex min-w-0 items-start gap-2 text-left" onClick={() => setOpen((v) => !v)}>
            {open ? (
              <ChevronDownIcon className="mt-0.5 size-4 shrink-0 text-muted-foreground" />
            ) : (
              <ChevronRightIcon className="mt-0.5 size-4 shrink-0 text-muted-foreground" />
            )}
            <div className="min-w-0">
              <CardTitle className="text-base break-words">{group.root_cause || "(no root cause recorded)"}</CardTitle>
              <CardDescription>
                {group.candidates.length} candidate{group.candidates.length === 1 ? "" : "s"}, {submissions} submission
                {submissions === 1 ? "" : "s"}
              </CardDescription>
            </div>
          </button>
        </div>
      </CardHeader>
      {open ? (
        <CardContent className="space-y-2">
          {group.candidates.map((c) => (
            <CandidateRow key={c.id} candidate={c} />
          ))}
        </CardContent>
      ) : null}
    </Card>
  );
}

export default function LedgerPage() {
  const [view, setView] = React.useState<LedgerView | null>(null);
  const [loading, setLoading] = React.useState(true);
  const [error, setError] = React.useState("");

  const load = React.useCallback(() => {
    setLoading(true);
    setError("");
    api
      .candidates()
      .then((r) => setView(r))
      .catch((err: unknown) => setError(err instanceof Error ? err.message : "failed to load the ledger"))
      .finally(() => setLoading(false));
  }, []);

  React.useEffect(() => {
    load();
  }, [load]);

  return (
    <div className="space-y-6 p-6">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <h1 className="text-xl font-semibold">Candidate Ledger</h1>
          <p className="mt-1 max-w-3xl text-sm text-muted-foreground">
            Every candidate the squad recorded, grouped by root cause. One candidate with several submissions means
            several agents found the same thing; two candidates in one group are the same cause on different targets,
            and merging them is a reviewer&apos;s call.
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

      {loading && !view ? (
        <div className="flex items-center gap-2 text-sm text-muted-foreground">
          <Loader2Icon className="size-4 animate-spin" />
          Loading the ledger
        </div>
      ) : null}

      {view ? (
        <>
          <div className="flex flex-wrap items-center gap-2 text-sm text-muted-foreground">
            <Badge variant="secondary">{view.groups.length} root causes</Badge>
            <Badge variant="secondary">{view.total_candidates} candidates</Badge>
            <Badge variant="secondary">{view.total_submissions} submissions</Badge>
          </div>

          {view.groups.length === 0 ? (
            <Card>
              <CardContent className="py-8 text-center text-sm text-muted-foreground">
                No candidates in the ledger yet. A hunter records one with add_finding, and it lands here.
              </CardContent>
            </Card>
          ) : (
            <div className="space-y-4">
              {view.groups.map((g) => (
                <GroupCard key={g.root_cause} group={g} />
              ))}
            </div>
          )}
        </>
      ) : null}
    </div>
  );
}

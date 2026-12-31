"use client";

// 019 T025: the coverage ledger as a list, not as a graph. The ledger is the
// source of truth: every row is shown as recorded, and this page never computes
// coverage, derives an outcome, or treats a missing one as "unknown".

import * as React from "react";

import { CircleHelpIcon, ListChecksIcon, RefreshCwIcon, TriangleAlertIcon } from "lucide-react";

import { Button } from "@/components/ui/button";
import { Card, CardAction, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Spinner } from "@/components/ui/spinner";
import { api } from "@/lib/api";
import { cn } from "@/lib/utils";

type Coverage = Awaited<ReturnType<typeof api.taskCoverage>>;
type Entry = NonNullable<Coverage["entries"]>[number];

const OUTCOME_LABEL: Record<string, { label: string; tone: string }> = {
  reported: { label: "Reported", tone: "bg-sky-500/15 text-sky-600" },
  no_issue_found: { label: "No issue found", tone: "bg-emerald-500/15 text-emerald-600" },
  ruled_out: { label: "Ruled out", tone: "bg-slate-500/15 text-slate-500" },
  not_applicable: { label: "Not applicable", tone: "bg-slate-500/15 text-slate-500" },
  needs_follow_up: { label: "Needs follow-up", tone: "bg-amber-500/15 text-amber-600" },
};

// The store refuses a row without one of these five: normalizeCoverageEntry calls
// ValidCoverageOutcome and returns an error for anything else, empty included
// (db/coverage_ledger.go), and the column is NOT NULL with a CHECK over the same
// five (db/schema.sql). So a payload with no outcome cannot come from the ledger;
// it is a malformed payload, and the only honest thing to show for it is what
// arrived - the raw value, or a dash when there is none. Substituting a verdict
// here would print an outcome nobody recorded.
function outcomeOf(e: Entry) {
  const key = (e.outcome ?? "").trim();
  if (!key) return { label: "—", tone: "bg-muted text-muted-foreground" };
  return OUTCOME_LABEL[key] ?? { label: key, tone: "bg-muted text-muted-foreground" };
}

export function CoverageTab({ taskId }: { taskId: string }) {
  const [data, setData] = React.useState<Coverage | null>(null);
  const [loading, setLoading] = React.useState(true);
  const [error, setError] = React.useState("");

  const load = React.useCallback(
    (active: () => boolean) => {
      setLoading(true);
      api
        .taskCoverage(taskId)
        .then((r) => {
          if (!active()) return;
          setData(r);
          setError("");
        })
        .catch((e: unknown) => {
          if (!active()) return;
          setData(null);
          setError(e instanceof Error ? e.message : "Could not load the coverage ledger");
        })
        .finally(() => {
          if (active()) setLoading(false);
        });
    },
    [taskId],
  );

  React.useEffect(() => {
    let live = true;
    load(() => live);
    return () => {
      live = false;
    };
  }, [load]);

  let body: React.ReactNode;
  if (loading) {
    body = (
      <div className="flex items-center justify-center gap-2 rounded-md border border-dashed py-16 text-muted-foreground text-sm">
        <Spinner /> Loading the ledger…
      </div>
    );
  } else if (error) {
    body = (
      <div className="flex flex-col items-center justify-center gap-3 rounded-md border border-dashed py-16 text-center text-muted-foreground text-sm">
        <TriangleAlertIcon className="size-8 opacity-40" />
        <span>{error}</span>
        <Button size="sm" variant="outline" onClick={() => load(() => true)}>
          <RefreshCwIcon /> Retry
        </Button>
      </div>
    );
  } else if (!data || !data.enabled) {
    body = (
      <div className="flex flex-col items-center justify-center gap-2 rounded-md border border-dashed py-16 text-center text-muted-foreground text-sm">
        <ListChecksIcon className="size-8 opacity-40" />
        <span>Asset coverage is off for this task</span>
        <span className="max-w-md text-xs">
          Nothing was recorded, so there is no ledger to show. This is not "no issues found".
        </span>
      </div>
    );
  } else {
    const entries = data.entries ?? [];
    const gaps = data.gaps ?? [];
    const unexamined = data.unexamined ?? [];
    body = (
      <div className="flex flex-col gap-4">
        {data.completeness?.caveat && (
          <div
            className={cn(
              "rounded-md border px-3 py-2 text-xs",
              data.completeness.complete
                ? "border-emerald-500/30 bg-emerald-500/10 text-emerald-700"
                : "border-amber-500/30 bg-amber-500/10 text-amber-700",
            )}
          >
            <span className="font-medium">{data.completeness.complete ? "Complete scan" : "Incomplete run"}</span>
            {" — "}
            {data.completeness.caveat}
          </div>
        )}

        <div className="flex flex-wrap items-center gap-4 text-xs text-muted-foreground">
          <span>
            assets in scope: <span className="tabular-nums text-foreground">{data.denominator}</span>
          </span>
          <span>
            tested: <span className="tabular-nums text-foreground">{data.tested}</span>
          </span>
          <span>
            coverage:{" "}
            <span className="tabular-nums text-foreground">
              {/* pct arrives as a 0..1 fraction (db.Coverage.Pct); formatting it is not computing it. */}
              {data.pct === null ? "—" : `${(data.pct * 100).toFixed(1)}%`}
            </span>
          </span>
          <span>
            ledger rows: <span className="tabular-nums text-foreground">{entries.length}</span>
          </span>
        </div>

        {(gaps.length > 0 || unexamined.length > 0) && (
          <div className="rounded-md border border-amber-500/30 bg-amber-500/5 p-3">
            <div className="mb-2 flex items-center gap-2 text-xs font-medium text-amber-700">
              <TriangleAlertIcon className="size-4" /> Open items
            </div>
            <ul className="flex flex-col gap-1 text-xs">
              {gaps.map((g, i) => (
                <li key={`gap-${i}`} className="text-amber-700">
                  {g.kind}
                  {g.surface ? ` · ${g.surface}` : ""} · {g.risk_area}
                </li>
              ))}
              {unexamined.map((cls) => (
                <li key={`unexamined-${cls}`} className="text-amber-700">
                  unexamined risk class · {cls}
                </li>
              ))}
            </ul>
          </div>
        )}

        {entries.length === 0 ? (
          <div className="flex flex-col items-center justify-center gap-2 rounded-md border border-dashed py-12 text-center text-muted-foreground text-sm">
            <CircleHelpIcon className="size-8 opacity-40" />
            <span>No coverage rows recorded</span>
            <span className="max-w-md text-xs">
              A risk class with no row is unexamined, never clean: nothing here says a class was tested and held.
            </span>
          </div>
        ) : (
          <div className="overflow-x-auto rounded-md border">
            <table className="w-full text-sm">
              <thead className="bg-muted/40 text-muted-foreground text-xs">
                <tr>
                  <th className="px-3 py-2 text-left font-medium">Surface</th>
                  <th className="px-3 py-2 text-left font-medium">Risk class</th>
                  <th className="px-3 py-2 text-left font-medium">Outcome</th>
                  <th className="px-3 py-2 text-left font-medium">Evidence</th>
                  <th className="hidden px-3 py-2 text-left font-medium lg:table-cell">By</th>
                </tr>
              </thead>
              <tbody>
                {entries.map((e, i) => {
                  const o = outcomeOf(e);
                  return (
                    <tr key={`${e.surface}-${e.risk_area}-${i}`} className="border-t align-top">
                      <td className="px-3 py-2 font-mono text-xs">{e.surface}</td>
                      <td className="px-3 py-2 text-xs">{e.risk_area}</td>
                      <td className="px-3 py-2">
                        <span className={cn("whitespace-nowrap rounded px-1.5 py-0.5 text-[11px] font-medium", o.tone)}>
                          {o.label}
                        </span>
                      </td>
                      <td className="max-w-[28rem] px-3 py-2 text-xs text-muted-foreground">
                        {e.evidence || e.reason || "—"}
                      </td>
                      <td className="hidden px-3 py-2 font-mono text-[11px] text-muted-foreground lg:table-cell">
                        {e.worker || "—"}
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
        )}
      </div>
    );
  }

  return (
    <Card>
      <CardHeader>
        <CardTitle className="flex items-center gap-2 text-sm">
          <ListChecksIcon className="size-4" /> Coverage ledger
        </CardTitle>
        <CardDescription className="text-xs">
          What the run recorded, row by row. The ledger is the record: this view does not compute coverage or infer an
          outcome.
        </CardDescription>
        <CardAction>
          <Button size="sm" variant="outline" onClick={() => load(() => true)} disabled={loading}>
            <RefreshCwIcon /> Refresh
          </Button>
        </CardAction>
      </CardHeader>
      <CardContent>{body}</CardContent>
    </Card>
  );
}

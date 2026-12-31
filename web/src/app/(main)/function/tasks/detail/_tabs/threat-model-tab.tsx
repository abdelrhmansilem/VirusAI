"use client";

// 019 T025: the run's threat model, as the operator sees it. Read-only: the
// hunter tools are the only writer, so this view never amends or folds.

import * as React from "react";

import { FileWarningIcon, RefreshCwIcon, ShieldQuestionIcon } from "lucide-react";

import { Markdown } from "@/components/markdown";
import { Button } from "@/components/ui/button";
import { Card, CardAction, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Spinner } from "@/components/ui/spinner";
import { api } from "@/lib/api";
import type { ThreatModelSummary, ThreatModelView } from "@/lib/types";
import { cn } from "@/lib/utils";

function when(iso: string): string {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  return d.toLocaleString();
}

export function ThreatModelTab({ taskId }: { taskId: string }) {
  const [models, setModels] = React.useState<ThreatModelSummary[]>([]);
  const [selected, setSelected] = React.useState("");
  const [view, setView] = React.useState<ThreatModelView | null>(null);
  const [loading, setLoading] = React.useState(true);
  const [detailLoading, setDetailLoading] = React.useState(false);
  const [error, setError] = React.useState("");
  const [detailError, setDetailError] = React.useState("");

  const load = React.useCallback(
    (active: () => boolean) => {
      setLoading(true);
      api
        .threatModels(taskId)
        .then((list) => {
          if (!active()) return;
          setModels(list);
          setError("");
          setSelected((prev) => (prev && list.some((m) => m.target_key === prev) ? prev : (list[0]?.target_key ?? "")));
        })
        .catch((e: unknown) => {
          if (!active()) return;
          setModels([]);
          setError(e instanceof Error ? e.message : "Could not load the threat models");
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

  React.useEffect(() => {
    if (!selected) {
      setView(null);
      return;
    }
    let live = true;
    setDetailLoading(true);
    setDetailError("");
    api
      .threatModel(taskId, selected)
      .then((d) => {
        if (live) setView(d.model);
      })
      .catch((e: unknown) => {
        if (!live) return;
        setView(null);
        setDetailError(e instanceof Error ? e.message : "Could not load this model");
      })
      .finally(() => {
        if (live) setDetailLoading(false);
      });
    return () => {
      live = false;
    };
  }, [taskId, selected]);

  let body: React.ReactNode;
  if (loading) {
    body = (
      <div className="flex items-center justify-center gap-2 rounded-md border border-dashed py-16 text-muted-foreground text-sm">
        <Spinner /> Loading threat models…
      </div>
    );
  } else if (error) {
    body = (
      <div className="flex flex-col items-center justify-center gap-3 rounded-md border border-dashed py-16 text-center text-muted-foreground text-sm">
        <FileWarningIcon className="size-8 opacity-40" />
        <span>{error}</span>
        <Button size="sm" variant="outline" onClick={() => load(() => true)}>
          <RefreshCwIcon /> Retry
        </Button>
      </div>
    );
  } else if (models.length === 0) {
    body = (
      <div className="flex flex-col items-center justify-center gap-2 rounded-md border border-dashed py-16 text-center text-muted-foreground text-sm">
        <ShieldQuestionIcon className="size-8 opacity-40" />
        <span>No threat model for this run yet</span>
        <span className="max-w-md text-xs">
          A hunter writes one with save_threat_model before it starts on a target. This view only reads it.
        </span>
      </div>
    );
  } else {
    body = (
      <div className="grid gap-4 lg:grid-cols-[260px_1fr]">
        <div className="flex flex-col gap-1">
          {models.map((m) => (
            <button
              key={m.id}
              type="button"
              onClick={() => setSelected(m.target_key)}
              className={cn(
                "rounded-md border px-3 py-2 text-left text-sm transition-colors hover:bg-muted/40",
                selected === m.target_key && "border-primary/60 bg-muted/60",
              )}
            >
              <div className="truncate font-mono text-xs" title={m.target_key}>
                {m.target_key}
              </div>
              <div className="mt-1 flex items-center gap-2 text-[11px] text-muted-foreground">
                <span>{m.mode || "no mode"}</span>
                <span>·</span>
                <span>{m.amendments} amendments</span>
                {m.unfolded > 0 && (
                  <span className="rounded bg-amber-500/15 px-1.5 py-0.5 font-medium text-amber-600">
                    {m.unfolded} unfolded
                  </span>
                )}
              </div>
            </button>
          ))}
        </div>
        <div className="min-w-0">
          {detailLoading ? (
            <div className="flex items-center justify-center gap-2 rounded-md border border-dashed py-16 text-muted-foreground text-sm">
              <Spinner /> Loading model…
            </div>
          ) : detailError ? (
            <div className="rounded-md border border-dashed py-16 text-center text-muted-foreground text-sm">
              {detailError}
            </div>
          ) : view ? (
            <div className="flex flex-col gap-4">
              <div className="max-h-[46vh] overflow-auto rounded-md border bg-muted/20 p-4">
                <Markdown text={view.body} />
              </div>
              <div>
                <div className="mb-2 flex items-center gap-2 text-xs text-muted-foreground">
                  Amendments
                  {view.unfolded > 0 && (
                    <span className="rounded bg-amber-500/15 px-1.5 py-0.5 font-medium text-amber-600">
                      {view.unfolded} still unfolded
                    </span>
                  )}
                </div>
                {view.amendments.length === 0 ? (
                  <div className="rounded-md border border-dashed py-6 text-center text-muted-foreground text-sm">
                    No amendments
                  </div>
                ) : (
                  <ul className="flex flex-col gap-2">
                    {view.amendments.map((a) => (
                      <li key={a.id} className="rounded-md border p-3">
                        <div className="mb-1 flex items-center gap-2 text-[11px] text-muted-foreground">
                          <span className="font-mono">{a.agent_id}</span>
                          <span>·</span>
                          <span>{when(a.created_at)}</span>
                          {a.accepted_at ? (
                            <span className="rounded bg-emerald-500/15 px-1.5 py-0.5 font-medium text-emerald-600">
                              folded{a.accepted_reason ? `: ${a.accepted_reason}` : ""}
                            </span>
                          ) : (
                            <span className="rounded bg-amber-500/15 px-1.5 py-0.5 font-medium text-amber-600">
                              unfolded
                            </span>
                          )}
                        </div>
                        <p className="whitespace-pre-wrap text-sm">{a.body}</p>
                      </li>
                    ))}
                  </ul>
                )}
              </div>
            </div>
          ) : null}
        </div>
      </div>
    );
  }

  return (
    <Card>
      <CardHeader>
        <CardTitle className="flex items-center gap-2 text-sm">
          <ShieldQuestionIcon className="size-4" /> Threat model
        </CardTitle>
        <CardDescription className="text-xs">
          Written by the run's hunters, one model per target. Read-only here: amendments are folded by the run, not from
          this page.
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

"use client";

import * as React from "react";

import {
  BoxesIcon,
  CircleAlertIcon,
  CircleCheckIcon,
  FileSearchIcon,
  PlayIcon,
  RefreshCwIcon,
  SquareIcon,
} from "lucide-react";

import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardAction, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Spinner } from "@/components/ui/spinner";
import { Textarea } from "@/components/ui/textarea";
import { api } from "@/lib/api";
import type { StrixCheck, StrixImport, StrixPreflight, StrixScan } from "@/lib/api/strix";
import { cn } from "@/lib/utils";

// 021 T003: the external engine, shown as what it is - off by default, with the
// check that is standing in the way named and quoted. The task line named
// `web/src/pages/ExternalEngines.tsx`; the app is Next.js App Router and has no
// `src/pages`, and this is a system capability rather than a function page, so
// it lives under /system with the other engine surfaces.
//
// Enabling the capability stays an explicit operator write; this page never does
// it. A page that enabled it on load would be the opposite of FR-001.
//
// 021 T027 adds the two lists FR-016 asks for - active scans and imported
// candidates. 021 T032 adds the two writes an operator has: start a scan and stop
// one that is live. Both are a click, never a page load, and both show the
// server's own refusal instead of a generic failure - the gate's reason is the
// useful part ("target is not on the lab allowlist", "no live bridge connection
// for this scan"). A scan is live when its own status says so, not when a
// timestamp looks recent.
export default function ExternalEnginesPage() {
  const [data, setData] = React.useState<StrixPreflight | null>(null);
  const [loading, setLoading] = React.useState(true);
  const [error, setError] = React.useState("");
  const [scans, setScans] = React.useState<StrixScan[]>([]);
  const [imports, setImports] = React.useState<StrixImport[]>([]);
  const [listsError, setListsError] = React.useState("");
  const [taskID, setTaskID] = React.useState("");
  const [targets, setTargets] = React.useState("");
  const [assertion, setAssertion] = React.useState("");
  const [starting, setStarting] = React.useState(false);
  const [startNote, setStartNote] = React.useState("");
  // The stop's answer belongs to the row it is about, so it carries the scan id:
  // a note under the whole list reads as if it were about the list (from the
  // #267 review).
  const [stopNote, setStopNote] = React.useState<{ id: number; text: string } | null>(null);
  const [stopping, setStopping] = React.useState<number | null>(null);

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
    // The two lists load on their own: a preflight that fails must not blank
    // them, and an empty list is an answer rather than an error.
    Promise.all([api.strixScans(), api.strixImports()])
      .then(([scanRes, importRes]) => {
        setScans(scanRes.scans);
        setImports(importRes.imports);
        setListsError("");
      })
      .catch((e: unknown) => setListsError(e instanceof Error ? e.message : "Could not read the scan list"));
  }, []);

  React.useEffect(() => {
    load();
  }, [load]);

  // The targets are one per line, and an empty line is not a target: a stray
  // newline must not reach the gate as an empty entry it then has to refuse.
  const targetList = targets
    .split(/[\n,]/)
    .map((t) => t.trim())
    .filter(Boolean);

  const start = React.useCallback(() => {
    setStarting(true);
    setStartNote("");
    api
      .strixStartScan({
        task_id: Number(taskID),
        targets: targetList,
        scope_assertion: assertion.trim(),
      })
      .then((r) => {
        setStartNote(`Scan #${r.id} is ${r.status} (pid ${r.pid || "not reported"}).`);
        load();
      })
      .catch((e: unknown) => setStartNote(e instanceof Error ? e.message : "The scan was not started"))
      .finally(() => setStarting(false));
  }, [taskID, targetList, assertion, load]);

  const stop = React.useCallback(
    (id: number) => {
      setStopping(id);
      setStopNote(null);
      api
        .strixCancelScan(id)
        .then((r) => {
          setStopNote({
            id: r.id,
            text: r.stopped
              ? `Scan #${r.id} was stopped with ${r.signal}.`
              : `Scan #${r.id} did not stop after ${r.signal}: ${r.reason || "the engine is still running"}`,
          });
          load();
        })
        .catch((e: unknown) => setStopNote({ id, text: e instanceof Error ? e.message : "The scan was not stopped" }))
        .finally(() => setStopping(null));
    },
    [load],
  );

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

      <Card>
        <CardHeader>
          <CardTitle className="flex items-center gap-2 text-sm">
            <PlayIcon className="size-4" /> Start a scan
          </CardTitle>
          <CardDescription className="text-xs">
            A scan runs only when this form is submitted: the target must be on the lab allowlist, and the scope
            assertion is the sentence you would say to justify it. A refusal comes back here in the gate&apos;s own
            words.
          </CardDescription>
        </CardHeader>
        <CardContent className="flex flex-col gap-3">
          <div className="grid gap-3 sm:grid-cols-2">
            <div className="flex flex-col gap-1">
              <Label htmlFor="strix-task" className="text-xs">
                Task id
              </Label>
              <Input
                id="strix-task"
                inputMode="numeric"
                value={taskID}
                onChange={(e) => setTaskID(e.target.value.replace(/[^0-9]/g, ""))}
                placeholder="the task this scan is for"
              />
            </div>
            <div className="flex flex-col gap-1">
              <Label htmlFor="strix-assertion" className="text-xs">
                Scope assertion
              </Label>
              <Input
                id="strix-assertion"
                value={assertion}
                onChange={(e) => setAssertion(e.target.value)}
                placeholder="why this target is in scope"
              />
            </div>
          </div>
          <div className="flex flex-col gap-1">
            <Label htmlFor="strix-targets" className="text-xs">
              Targets
            </Label>
            <Textarea
              id="strix-targets"
              value={targets}
              onChange={(e) => setTargets(e.target.value)}
              placeholder="one per line, e.g. https://lab.example.test/app"
              rows={3}
            />
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <Button
              size="sm"
              onClick={start}
              disabled={!ready || starting || !taskID || targetList.length === 0 || !assertion.trim()}
            >
              {starting ? <Spinner /> : <PlayIcon />} Start scan
            </Button>
            {!ready ? (
              <span className="text-[11px] text-muted-foreground">
                Starting needs the capability on and both checks green.
              </span>
            ) : null}
          </div>
          {startNote ? (
            <div className="rounded-md border border-border bg-muted/40 px-3 py-2 text-xs break-words">{startNote}</div>
          ) : null}
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle className="flex items-center gap-2 text-sm">
            <PlayIcon className="size-4" /> Scans
          </CardTitle>
          <CardDescription className="text-xs">
            Every scan an operator started, newest first, with the policy it ran under - a scan that ran under lab-only
            still reads that way after the setting changes. A live scan can be stopped from here; a scan this server
            process did not start is refused with that reason rather than stopped by its pid.
          </CardDescription>
        </CardHeader>
        <CardContent className="flex flex-col gap-3">
          {listsError ? (
            <div className="rounded-md border border-destructive/40 bg-destructive/10 px-3 py-2 text-xs text-destructive">
              {listsError}
            </div>
          ) : scans.length === 0 ? (
            <p className="text-xs text-muted-foreground">
              No scan has been started. Starting one needs the capability on, Docker present, and a target on the lab
              allowlist.
            </p>
          ) : (
            <div className="flex flex-col divide-y rounded-md border">
              {scans.map((scan) => (
                <div key={scan.id} className="flex flex-col gap-1 px-3 py-2">
                  <div className="flex flex-wrap items-center gap-2">
                    <Badge variant={scan.is_live ? "default" : "secondary"}>{scan.status}</Badge>
                    <span className="font-mono text-[11px] text-muted-foreground">#{scan.id}</span>
                    <Badge variant="outline">policy: {scan.policy}</Badge>
                    <Badge variant="outline">{scan.target_count} target(s)</Badge>
                    <span className="truncate font-mono text-[11px] text-muted-foreground">
                      {scan.targets.join(", ")}
                    </span>
                    <span className="ml-auto text-[11px] text-muted-foreground">{scan.created_at}</span>
                    {scan.is_live ? (
                      <Button
                        size="sm"
                        variant="outline"
                        onClick={() => stop(scan.id)}
                        disabled={stopping === scan.id}
                        aria-label={`Stop scan ${scan.id}`}
                      >
                        {stopping === scan.id ? <Spinner /> : <SquareIcon />} Stop
                      </Button>
                    ) : null}
                  </div>
                  {stopNote?.id === scan.id ? (
                    <div className="rounded-md border border-border bg-muted/40 px-2 py-1 text-[11px] break-words">
                      {stopNote.text}
                    </div>
                  ) : null}
                </div>
              ))}
            </div>
          )}
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle className="flex items-center gap-2 text-sm">
            <FileSearchIcon className="size-4" /> Imported candidates
          </CardTitle>
          <CardDescription className="text-xs">
            What the importer did with each finding a scan produced. Imported rows are candidates awaiting review;
            refused rows keep the reason, because &quot;found nothing&quot; and &quot;dropped what it found&quot; must
            not read the same.
          </CardDescription>
        </CardHeader>
        <CardContent className="flex flex-col gap-3">
          {imports.length === 0 ? (
            <p className="text-xs text-muted-foreground">Nothing has been imported yet.</p>
          ) : (
            <div className="flex flex-col divide-y rounded-md border">
              {imports.map((row) => (
                <div key={row.id} className="flex flex-col gap-1 px-3 py-2">
                  <div className="flex flex-wrap items-center gap-2">
                    <Badge variant={row.status === "imported" ? "default" : "destructive"}>{row.status}</Badge>
                    <span className="font-mono text-[11px]">{row.external_key}</span>
                    <span className="text-xs">{row.finding_name || row.source}</span>
                    {row.severity ? <Badge variant="outline">{row.severity}</Badge> : null}
                    {row.lifecycle_state ? <Badge variant="outline">{row.lifecycle_state}</Badge> : null}
                    <span className="ml-auto text-[11px] text-muted-foreground">{row.created_at}</span>
                  </div>
                  {row.reason ? (
                    <div className="font-mono text-[11px] break-words text-muted-foreground">{row.reason}</div>
                  ) : null}
                </div>
              ))}
            </div>
          )}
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

"use client";

import * as React from "react";

import { GaugeIcon, SaveIcon, ShieldCheckIcon } from "lucide-react";
import { toast } from "sonner";

import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Switch } from "@/components/ui/switch";
import { Textarea } from "@/components/ui/textarea";
import { api } from "@/lib/api";
import type { ExecutionBudgets, HuntingMode, ScopeProfile } from "@/lib/types";

// The six numbers of FR-009, in the order an operator thinks about them.
const budgetFields: { key: keyof ExecutionBudgets; label: string; hint: string }[] = [
  {
    key: "per_host_parallel",
    label: "Parallel requests per host",
    hint: "1 keeps one request in flight per host. Higher is faster and louder.",
  },
  {
    key: "global_parallel",
    label: "Parallel requests overall",
    hint: "The ceiling across every host at once.",
  },
  {
    key: "per_host_rate_per_second",
    label: "Requests per second per host",
    hint: "Paced start to start. 0 turns pacing off.",
  },
  {
    key: "recon_batch_targets",
    label: "Targets per recon batch",
    hint: "How many targets one recon batch covers.",
  },
  {
    key: "strict_per_target_seconds",
    label: "Strict time per target (s)",
    hint: "The limit for one target in a strict batch.",
  },
  {
    key: "batch_window_seconds",
    label: "Batch window (s)",
    hint: "The wall-clock window a batch must finish in.",
  },
];

// BudgetsCard edits the execution budgets. Saved values take effect immediately:
// the engine applies them without a restart.
export function BudgetsCard() {
  const [budgets, setBudgets] = React.useState<ExecutionBudgets | null>(null);
  const [draft, setDraft] = React.useState<Partial<ExecutionBudgets>>({});
  const [saving, setSaving] = React.useState(false);

  React.useEffect(() => {
    api
      .budgets()
      .then(setBudgets)
      .catch((e) => toast.error(`Failed to load the budgets: ${(e as Error).message}`));
  }, []);

  const value = (key: keyof ExecutionBudgets) => String(draft[key] ?? budgets?.[key] ?? "");
  const save = () => {
    setSaving(true);
    api
      .setBudgets(draft)
      .then((next) => {
        setBudgets(next);
        setDraft({});
        toast.success("Budgets saved");
      })
      .catch((e) => toast.error(`Save failed: ${(e as Error).message}`))
      .finally(() => setSaving(false));
  };

  return (
    <Card className="mb-4 break-inside-avoid md:mb-6">
      <CardHeader>
        <CardTitle className="flex items-center gap-2 text-base">
          <GaugeIcon className="size-4" />
          Execution budgets
        </CardTitle>
        <CardDescription>
          How much VirusAI may do at once, and how long it may take. A saved change applies to the next request, with no
          restart; the CLI writes the same values. A budget that would stop a run (parallelism below 1, a batch of no
          targets) is refused with the reason and nothing is changed.
        </CardDescription>
      </CardHeader>
      <CardContent className="flex flex-col gap-3">
        {budgetFields.map((f) => (
          <div key={f.key} className="flex items-center justify-between gap-4">
            <div className="min-w-0">
              <Label htmlFor={`budget-${f.key}`} className="text-sm font-normal">
                {f.label}
              </Label>
              <p className="text-muted-foreground text-xs">{f.hint}</p>
            </div>
            <Input
              id={`budget-${f.key}`}
              type="number"
              min={0}
              className="w-24 shrink-0"
              value={value(f.key)}
              disabled={!budgets || saving}
              onChange={(e) => setDraft((d) => ({ ...d, [f.key]: Number(e.target.value) }))}
            />
          </div>
        ))}
        <div className="flex justify-end">
          <Button size="sm" onClick={save} disabled={!budgets || saving || Object.keys(draft).length === 0}>
            <SaveIcon data-icon="inline-start" />
            Save budgets
          </Button>
        </div>
      </CardContent>
    </Card>
  );
}

// ScopeProfileCard edits one engagement's scope: the exact endpoints it may touch,
// whether it may probe mutating methods, and whether it hunts live or analyses the
// traffic it already captured. An engagement with no profile is live and unlimited
// beyond the host gate, which is what the fields show when nothing is stored.
export function ScopeProfileCard() {
  const [taskId, setTaskId] = React.useState("");
  const [profile, setProfile] = React.useState<ScopeProfile | null>(null);
  const [endpoints, setEndpoints] = React.useState("");
  const [mode, setMode] = React.useState<HuntingMode>("live");
  const [allowMutating, setAllowMutating] = React.useState(false);
  const [saving, setSaving] = React.useState(false);

  const load = () => {
    const id = Number(taskId);
    if (!Number.isInteger(id) || id <= 0) {
      toast.error("Enter the engagement's task id");
      return;
    }
    api
      .scopeProfile(id)
      .then((p) => {
        setProfile(p);
        setEndpoints(p.exact_endpoints.join("\n"));
        setMode(p.hunting_mode);
        setAllowMutating(p.allow_mutating_probes);
      })
      .catch((e) => toast.error(`Failed to load the scope profile: ${(e as Error).message}`));
  };

  const save = () => {
    if (!profile) return;
    setSaving(true);
    api
      .setScopeProfile(Number(taskId), {
        exact_endpoints: endpoints
          .split("\n")
          .map((l) => l.trim())
          .filter(Boolean),
        hunting_mode: mode,
        allow_mutating_probes: allowMutating,
        mutating_probe_methods: profile.mutating_probe_methods,
        cached_evidence: profile.cached_evidence,
      })
      .then((next) => {
        setProfile(next);
        setEndpoints(next.exact_endpoints.join("\n"));
        toast.success("Scope profile saved");
      })
      .catch((e) => toast.error(`Save failed: ${(e as Error).message}`))
      .finally(() => setSaving(false));
  };

  return (
    <Card className="mb-4 break-inside-avoid md:mb-6">
      <CardHeader>
        <CardTitle className="flex items-center gap-2 text-base">
          <ShieldCheckIcon className="size-4" />
          Engagement scope
        </CardTitle>
        <CardDescription>
          Narrows one engagement beyond its host scope. One rule per line, exactly as written: scheme, host, port, path
          and query must all match, so <code>https://app.example.test/api/orders?id=7</code> allows that request and
          nothing else on the host. Leave empty for no exact-endpoint profile. A rule that does not parse rejects the
          whole profile rather than dropping the rule it could not read, and nothing is saved.
        </CardDescription>
      </CardHeader>
      <CardContent className="flex flex-col gap-4">
        <div className="flex items-end gap-2">
          <div className="flex-1">
            <Label htmlFor="scope-task-id" className="text-sm font-normal">
              Engagement (task id)
            </Label>
            <Input
              id="scope-task-id"
              inputMode="numeric"
              placeholder="e.g. 42"
              value={taskId}
              onChange={(e) => setTaskId(e.target.value)}
            />
          </div>
          <Button variant="outline" size="sm" onClick={load}>
            Load
          </Button>
        </div>
        {profile ? (
          <>
            <div>
              <Label htmlFor="scope-endpoints" className="text-sm font-normal">
                Exact endpoints
              </Label>
              <Textarea
                id="scope-endpoints"
                className="mt-1 max-h-64 min-h-24 font-mono text-xs"
                placeholder="https://app.example.test/api/orders?id=7"
                value={endpoints}
                onChange={(e) => setEndpoints(e.target.value)}
              />
              <p className="text-muted-foreground mt-1 text-xs">
                {endpoints.split("\n").filter((l) => l.trim()).length} rule(s). Empty means this engagement has no
                exact-endpoint profile.
              </p>
            </div>
            <div className="flex items-center justify-between gap-4">
              <div>
                <Label htmlFor="scope-mode" className="text-sm font-normal">
                  Hunting mode
                </Label>
                <p className="text-muted-foreground text-xs">
                  {mode === "live"
                    ? "Live: sends real requests to the target."
                    : `Misconfig cached: analyses traffic already captured (${profile.cached_evidence} record(s)), sends nothing new.`}
                </p>
              </div>
              <Select value={mode} onValueChange={(v) => setMode(v as HuntingMode)}>
                <SelectTrigger id="scope-mode" className="w-44 shrink-0">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="live">Live</SelectItem>
                  <SelectItem value="misconfig_cached">Misconfig cached</SelectItem>
                </SelectContent>
              </Select>
            </div>
            <div className="flex items-center justify-between gap-4">
              <div>
                <Label htmlFor="scope-mutating" className="text-sm font-normal text-muted-foreground">
                  {allowMutating ? "Mutating probes allowed" : "No mutating probes"}
                </Label>
                <p className="text-muted-foreground text-xs">
                  Off by default. Only the methods listed on the profile are sent when it is on.
                </p>
              </div>
              <Switch id="scope-mutating" checked={allowMutating} onCheckedChange={setAllowMutating} />
            </div>
            <div className="flex justify-end">
              <Button size="sm" onClick={save} disabled={saving}>
                <SaveIcon data-icon="inline-start" />
                Save scope profile
              </Button>
            </div>
          </>
        ) : (
          <p className="text-muted-foreground text-sm">Load an engagement to see and change its scope.</p>
        )}
      </CardContent>
    </Card>
  );
}

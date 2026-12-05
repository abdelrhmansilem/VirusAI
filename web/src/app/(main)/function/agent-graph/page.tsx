"use client";

import * as React from "react";

import { Bot, Loader2Icon, RefreshCwIcon, SquareIcon } from "lucide-react";
import { toast } from "sonner";

import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { api } from "@/lib/api";
import { setVisibleInterval } from "@/lib/polling";
import type { AgentGraphNode, AgentGraphView, Task } from "@/lib/types";
import { cn } from "@/lib/utils";

// 018 FR-009/T-028: read-only operator view of one task's persistent agent
// squad graph. The only mutation this page can perform is "stop", routed through
// POST /api/tasks/{id}/agent-graph/stop, which the server audits as actor
// "operator" and restricts to nodes of the task in the path. Everything else
// (status badges, counts, open items) is a projection of the API response.

const TERMINAL = new Set(["completed", "stopped", "crashed", "failed"]);

const STATUS_VARIANT: Record<string, "default" | "secondary" | "destructive" | "outline"> = {
  running: "default",
  waiting: "secondary",
  budget_paused: "outline",
  completed: "secondary",
  stopped: "outline",
  crashed: "destructive",
  failed: "destructive",
};

const STATUS_ORDER = ["running", "waiting", "budget_paused", "completed", "stopped", "crashed", "failed"];

function statusVariant(status: string): "default" | "secondary" | "destructive" | "outline" {
  return STATUS_VARIANT[status] ?? "outline";
}

export default function AgentGraphPage() {
  const [tasks, setTasks] = React.useState<Task[]>([]);
  const [taskId, setTaskId] = React.useState("");
  const [view, setView] = React.useState<AgentGraphView | null>(null);
  const [loading, setLoading] = React.useState(false);
  const [error, setError] = React.useState("");
  const [stopping, setStopping] = React.useState("");

  // Task list once: the graph is per task, so the page needs a selector.
  React.useEffect(() => {
    let cancelled = false;
    api
      .tasks()
      .then((r) => {
        if (cancelled) return;
        setTasks(r.tasks);
        setTaskId((current) => current || r.active || r.tasks[0]?.id || "");
      })
      .catch((err: unknown) => {
        if (!cancelled) setError(err instanceof Error ? err.message : "failed to load tasks");
      });
    return () => {
      cancelled = true;
    };
  }, []);

  const load = React.useCallback(async (id: string) => {
    if (!id) {
      setView(null);
      return;
    }
    try {
      const next = await api.agentGraph(id);
      setView(next);
      setError("");
    } catch (err: unknown) {
      setError(err instanceof Error ? err.message : "failed to load agent graph");
    }
  }, []);

  // Poll while the tab is visible; a task switch reloads immediately.
  React.useEffect(() => {
    if (!taskId) return;
    setLoading(true);
    void load(taskId).finally(() => setLoading(false));
    return setVisibleInterval(() => load(taskId), 5000);
  }, [taskId, load]);

  const terminalCount = React.useMemo(() => {
    if (!view) return 0;
    return STATUS_ORDER.filter((s) => TERMINAL.has(s)).reduce((sum, s) => sum + (view.counts?.[s] ?? 0), 0);
  }, [view]);
  const openItems = view ? Math.max(0, view.total - terminalCount) : 0;

  const stopNode = async (node: AgentGraphNode) => {
    if (!taskId) return;
    if (!window.confirm(`Stop agent "${node.name}"? A graceful stop lets its current turn finish and save.`)) return;
    setStopping(node.id);
    try {
      const result = await api.stopAgentNode(taskId, node.id, false, "operator stop from agent graph");
      toast.success(`Stopped ${result.count} agent(s).`);
      await load(taskId);
    } catch (err: unknown) {
      toast.error(err instanceof Error ? err.message : "stop failed");
    } finally {
      setStopping("");
    }
  };

  return (
    <div className="flex flex-col gap-4 p-4">
      <div className="flex flex-wrap items-center gap-3">
        <div className="flex items-center gap-2">
          <Bot className="size-5 text-muted-foreground" />
          <h1 className="text-lg font-semibold">Agent Graph</h1>
        </div>
        <Select value={taskId} onValueChange={setTaskId}>
          <SelectTrigger size="sm" className="w-72">
            <SelectValue placeholder="Select a task" />
          </SelectTrigger>
          <SelectContent>
            {tasks.map((t) => (
              <SelectItem key={t.id} value={t.id}>
                {t.name || t.id}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
        <Button size="sm" variant="outline" disabled={!taskId || loading} onClick={() => void load(taskId)}>
          {loading ? <Loader2Icon className="animate-spin" /> : <RefreshCwIcon />}
          Refresh
        </Button>
      </div>

      {error ? (
        <Card>
          <CardContent className="py-6 text-sm text-destructive">{error}</CardContent>
        </Card>
      ) : null}

      {!taskId ? (
        <Card>
          <CardContent className="py-6 text-sm text-muted-foreground">
            No task selected. Create a task and let its manager spawn a squad to see the graph here.
          </CardContent>
        </Card>
      ) : null}

      {taskId ? (
        <Card>
          <CardHeader>
            <CardTitle className="text-base">Squad</CardTitle>
            <CardDescription>
              {view ? `${view.total} node(s) · ${openItems} open item(s) · ${view.active} active` : "loading…"}
            </CardDescription>
          </CardHeader>
          <CardContent className="flex flex-col gap-3">
            <div className="flex flex-wrap gap-2">
              {STATUS_ORDER.filter((s) => (view?.counts?.[s] ?? 0) > 0).map((s) => (
                <Badge key={s} variant={statusVariant(s)}>
                  {s} {view?.counts?.[s]}
                </Badge>
              ))}
              {view && view.total === 0 ? <span className="text-sm text-muted-foreground">No agents yet.</span> : null}
            </div>

            <div className="flex flex-col gap-1">
              {(view?.tree ?? []).map((node) => (
                <div
                  key={node.id}
                  className="flex items-center gap-2 rounded-md border px-2 py-1.5"
                  style={{ marginLeft: node.depth * 18 }}
                >
                  <span className={cn("text-sm font-medium", node.self && "text-primary")}>
                    {node.name}
                    {node.self ? " (you)" : ""}
                  </span>
                  <Badge variant="outline">{node.role || "no role"}</Badge>
                  <Badge variant={statusVariant(node.status)}>{node.status}</Badge>
                  {node.skills?.length ? (
                    <span className="truncate text-xs text-muted-foreground">skills: {node.skills.join(", ")}</span>
                  ) : null}
                  <span className="min-w-0 flex-1 truncate text-xs text-muted-foreground">{node.task}</span>
                  {!TERMINAL.has(node.status) ? (
                    <Button
                      size="sm"
                      variant="ghost"
                      disabled={stopping === node.id}
                      onClick={() => void stopNode(node)}
                    >
                      {stopping === node.id ? <Loader2Icon className="animate-spin" /> : <SquareIcon />}
                      Stop
                    </Button>
                  ) : null}
                </div>
              ))}
            </div>
          </CardContent>
        </Card>
      ) : null}
    </div>
  );
}

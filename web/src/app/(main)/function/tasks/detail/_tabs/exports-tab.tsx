"use client";

import * as React from "react";

import { CheckIcon, CopyIcon, DownloadIcon, FileArchiveIcon, RefreshCwIcon } from "lucide-react";
import { toast } from "sonner";

import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Spinner } from "@/components/ui/spinner";
import { api } from "@/lib/api";
import type { TaskExportArtifact } from "@/lib/types";
import { copyText } from "@/lib/utils";

function formatBytes(n: number): string {
  if (!Number.isFinite(n) || n < 0) return "—";
  if (n >= 1 << 20) return `${(n / (1 << 20)).toFixed(1)} MB`;
  if (n >= 1 << 10) return `${(n / (1 << 10)).toFixed(1)} KB`;
  return `${n} B`;
}

function kindOf(path: string): string {
  const name = path.split("/").pop() ?? path;
  const dot = name.lastIndexOf(".");
  return dot > 0 ? name.slice(dot + 1).toUpperCase() : "FILE";
}

// 020b T022: the export set for a task. Every row is a file the server measured
// on disk, so the size and hash shown here are the ones that will download.
export function ExportsTab({ taskId }: { taskId: string }) {
  const [artifacts, setArtifacts] = React.useState<TaskExportArtifact[]>([]);
  const [loading, setLoading] = React.useState(true);
  const [error, setError] = React.useState("");
  const [downloading, setDownloading] = React.useState("");
  const [copied, setCopied] = React.useState("");

  const load = React.useCallback(
    (active: () => boolean) => {
      setLoading(true);
      api
        .taskExports(taskId)
        .then((r) => {
          if (!active()) return;
          setArtifacts(r.artifacts);
          setError("");
        })
        .catch((e: unknown) => {
          if (!active()) return;
          setArtifacts([]);
          setError(e instanceof Error ? e.message : "Could not load the export set");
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

  async function download(name: string) {
    setDownloading(name);
    try {
      await api.downloadTaskExport(taskId, name);
    } catch (e: unknown) {
      toast.error(e instanceof Error ? e.message : "Download failed");
    } finally {
      setDownloading("");
    }
  }

  async function copyHash(name: string, hash: string) {
    const ok = await copyText(hash);
    if (ok) {
      setCopied(name);
      toast.success("SHA-256 copied");
      setTimeout(() => setCopied(""), 1500);
    } else {
      toast.error("Copy failed; select the hash and copy it manually");
    }
  }

  let body: React.ReactNode;
  if (loading) {
    body = (
      <div className="flex flex-col items-center justify-center gap-2 rounded-md border border-dashed py-16 text-muted-foreground text-sm">
        <Spinner /> Loading the export set…
      </div>
    );
  } else if (error) {
    body = (
      <div className="flex flex-col items-center justify-center gap-3 rounded-md border border-dashed py-16 text-center text-muted-foreground text-sm">
        <FileArchiveIcon className="size-8 opacity-40" />
        <span>{error}</span>
        <Button size="sm" variant="outline" onClick={() => load(() => true)}>
          <RefreshCwIcon /> Retry
        </Button>
      </div>
    );
  } else if (artifacts.length === 0) {
    body = (
      <div className="flex flex-col items-center justify-center gap-2 rounded-md border border-dashed py-16 text-muted-foreground text-sm">
        <FileArchiveIcon className="size-8 opacity-40" />
        No artifacts yet
      </div>
    );
  } else {
    body = (
      <div className="overflow-hidden rounded-md border">
        <table className="w-full text-sm">
          <thead className="bg-muted/40 text-muted-foreground text-xs">
            <tr>
              <th className="px-3 py-2 text-left font-medium">Artifact</th>
              <th className="px-3 py-2 text-right font-medium">Size</th>
              <th className="hidden px-3 py-2 text-left font-medium lg:table-cell">SHA-256</th>
              <th className="px-3 py-2 text-right font-medium"> </th>
            </tr>
          </thead>
          <tbody>
            {artifacts.map((a) => (
              <tr key={a.path} className="border-t">
                <td className="px-3 py-2">
                  <div className="flex items-center gap-2">
                    <span className="rounded bg-muted px-1.5 py-0.5 font-mono text-[10px] text-muted-foreground">
                      {kindOf(a.path)}
                    </span>
                    <span className="truncate font-mono text-xs" title={a.path}>
                      {a.path}
                    </span>
                  </div>
                </td>
                <td className="whitespace-nowrap px-3 py-2 text-right tabular-nums text-muted-foreground text-xs">
                  {formatBytes(a.bytes)}
                </td>
                <td className="hidden px-3 py-2 lg:table-cell">
                  <button
                    type="button"
                    className="flex items-center gap-1 font-mono text-[11px] text-muted-foreground hover:text-foreground"
                    onClick={() => copyHash(a.path, a.sha256)}
                    title={a.sha256}
                  >
                    {a.sha256.slice(0, 12)}…
                    {copied === a.path ? <CheckIcon className="size-3" /> : <CopyIcon className="size-3" />}
                  </button>
                </td>
                <td className="px-3 py-2 text-right">
                  <Button
                    size="sm"
                    variant="outline"
                    onClick={() => download(a.path)}
                    disabled={downloading === a.path}
                  >
                    {downloading === a.path ? <Spinner /> : <DownloadIcon />} Download
                  </Button>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    );
  }

  return (
    <Card>
      <CardHeader className="flex-row items-center justify-between">
        <div>
          <CardTitle className="flex items-center gap-2 text-sm">
            <FileArchiveIcon className="size-4" /> Export set
          </CardTitle>
          <CardDescription className="text-xs">
            Report, findings, SARIF, coverage and run facts. Size and SHA-256 are measured from the file on disk.
          </CardDescription>
        </div>
        <Button size="sm" variant="outline" onClick={() => load(() => true)} disabled={loading}>
          <RefreshCwIcon /> Refresh
        </Button>
      </CardHeader>
      <CardContent>{body}</CardContent>
    </Card>
  );
}

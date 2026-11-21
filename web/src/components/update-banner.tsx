"use client";

import * as React from "react";

import { Download, RefreshCw, RotateCw } from "lucide-react";

import { bridge, type UpdateStatus } from "@/lib/virusai";

/**
 * Desktop-only update bar. The main process already runs electron-updater in
 * the background (autoDownload=false) and broadcasts `app:updateStatus`; this
 * banner surfaces its state and drives the three IPC actions: check, download,
 * quit-and-install. Hidden in web mode — a browser tab cannot update the
 * engine it is served from.
 */
export function UpdateBanner() {
  const api = React.useMemo(() => bridge(), []);
  const [status, setStatus] = React.useState<UpdateStatus | null>(null);
  const [busy, setBusy] = React.useState(false);

  React.useEffect(() => {
    if (!api?.isDesktop) return;
    let on = true;
    void api.app.checkUpdate().then((s) => {
      if (on) setStatus(s);
    });
    const off = api.app.onUpdateStatus((s) => setStatus(s));
    return () => {
      on = false;
      off();
    };
  }, [api]);

  if (!api?.isDesktop || !status) return null;

  const install = async () => {
    setBusy(true);
    await api.app.installUpdate();
    setBusy(false);
  };

  return (
    <div className="flex items-center justify-between gap-3 border-b border-amber-500/30 bg-amber-500/10 px-4 py-1.5 text-xs">
      {status.downloaded ? (
        <>
          <span className="text-amber-200">
            Update <strong className="font-semibold">{status.latestVersion}</strong> downloaded — restart to install.
          </span>
          <button
            type="button"
            onClick={() => void install()}
            disabled={busy}
            className="flex items-center gap-1.5 rounded bg-amber-500/90 px-2.5 py-1 font-medium text-black hover:bg-amber-400 disabled:opacity-60"
          >
            <RotateCw className={`h-3 w-3 ${busy ? "animate-spin" : ""}`} />
            Restart & install
          </button>
        </>
      ) : status.downloading ? (
        <span className="text-amber-200">
          Downloading update {status.latestVersion ? `(${status.latestVersion}) ` : ""}…
        </span>
      ) : status.available ? (
        <>
          <span className="text-amber-200">
            VirusAI {status.latestVersion ?? "a new version"} is available (current: {status.currentVersion}).
          </span>
          <div className="flex items-center gap-2">
            <button
              type="button"
              onClick={() => {
                setBusy(true);
                void api.app.downloadUpdate().finally(() => setBusy(false));
              }}
              disabled={busy}
              className="flex items-center gap-1.5 rounded bg-amber-500/90 px-2.5 py-1 font-medium text-black hover:bg-amber-400 disabled:opacity-60"
            >
              <Download className="h-3 w-3" />
              Download
            </button>
            <button
              type="button"
              onClick={() => void api.app.checkUpdate()}
              className="flex items-center gap-1.5 rounded border border-amber-500/40 px-2 py-1 text-amber-200 hover:bg-amber-500/10"
              title="Re-check GitHub releases"
            >
              <RefreshCw className="h-3 w-3" />
            </button>
          </div>
        </>
      ) : null}
    </div>
  );
}

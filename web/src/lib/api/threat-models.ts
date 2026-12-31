// 019 T025: the run's threat models. Read-only: the run's tools are the only
// writer, so nothing here posts, puts or deletes.

import type { ThreatModelDetail, ThreatModelSummary } from "@/lib/types";

import { arr, get } from "./core";

export const threatModelsApi = {
  threatModels: (taskId: string) =>
    get<{ task_id: string; models: ThreatModelSummary[] }>(`/tasks/${encodeURIComponent(taskId)}/threat-models`).then(
      (r) => arr(r.models),
    ),
  // The key can be a host, a URL or a workspace path, so it is encoded per
  // segment: a path key must reach the server as one key, not as more segments.
  threatModel: (taskId: string, key: string) => {
    const encoded = key.split("/").map(encodeURIComponent).join("/");
    return get<ThreatModelDetail>(`/tasks/${encodeURIComponent(taskId)}/threat-models/${encoded}`);
  },
};

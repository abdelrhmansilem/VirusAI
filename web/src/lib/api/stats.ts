import type { CoverageGraphData, Stats, UsageStats } from "@/lib/types";

import { get } from "./core";

export const statsApi = {
  // ---- stats ----
  // project (015 FR-005): optional ?project=<id> adds a `project` snapshot with
  // per-project counts; the global fields keep their meaning (SC-003).
  stats: (task?: string, project?: string | number) => {
    const p = new URLSearchParams();
    if (task) p.set("task", task);
    if (project !== undefined && project !== "") p.set("project", String(project));
    const q = p.toString();
    return get<Stats>(`/stats${q ? `?${q}` : ""}`);
  },
  // Asset test coverage (rough estimate, for reference): share of in-scope assets touched by facts + total/tested per type.
  taskCoverage: (id: string) =>
    get<{
      enabled: boolean; // whether the asset coverage feature is on; when false the other fields are zero values
      scope_rows: number;
      denominator: number;
      tested: number;
      pct: number | null;
      by_type: { type: string; total: number; tested: number }[];
      // coverage ledger (absent when the feature is off): gaps = open items; an unexamined class is never clean
      gaps?: { kind: string; surface?: string; risk_area: string }[];
      // The rows the ledger holds, as recorded. The page shows them verbatim and
      // never derives an outcome of its own: a class with no row is unexamined,
      // and the server is the only thing that decides what a row means.
      entries?: {
        surface: string;
        risk_area: string;
        outcome: string;
        evidence: string;
        reason: string;
        worker?: string;
        intent_id?: number;
        updated_at: string;
      }[];
      unexamined?: string[];
      findings_by_class?: Record<string, number>;
      completeness?: { complete: boolean; state: string; caveat: string };
    }>(`/tasks/${id}/coverage`),
  // Asset coverage graph: every in-scope asset + root-domain/company nodes used for connection, with tested/in_scope.
  taskCoverageGraph: (id: string) => get<CoverageGraphData>(`/tasks/${id}/coverage-graph`),
  // Global llm_usage aggregate (the dashboard's new token view): totals per profile + daily buckets.
  usageStats: (days = 365) => get<UsageStats>(`/tokens/usage?days=${days}`),
};

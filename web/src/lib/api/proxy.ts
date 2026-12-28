import { get, post, put } from "./core";

export interface ProxyAttribution {
  task_id: string;
  task_exists?: boolean;
}

export interface ProxyStats {
  count: number;
  blocked: number;
  last_block_reason?: string;
}

export interface RepeaterResponse {
  status: number;
  status_text: string;
  duration_ms: number;
  headers: Record<string, string>;
  body: string;
  recording_error?: string;
}

export const proxyApi = {
  activeTaskID: () => get<{ task_id: string }>("/tasks/active/id"),
  proxyAttribution: () => get<ProxyAttribution>("/proxy/attribution"),
  setProxyAttribution: (task_id: string) => put<ProxyAttribution>("/proxy/attribution", { task_id }),
  proxyStats: () => get<ProxyStats>("/proxy/stats"),
  proxyRepeater: (body: { task_id: string; raw: string; url: string }) =>
    post<RepeaterResponse>("/proxy/repeater", body),
};

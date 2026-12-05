import type { Agent, AgentDetail, AgentGraphView } from "@/lib/types";

import { arr, del, get, patch, post } from "./core";

export const agentsApi = {
  // ---- agents ----
  agents: () => get<{ agents: Agent[] }>("/agents").then((r) => arr(r.agents)),
  getAgent: (key: string) => get<AgentDetail>(`/agents/${key}`),
  createAgent: (key: string, name: string, description = "") => post<Agent>("/agents", { key, name, description }),
  updateAgent: (key: string, name: string, description = "") =>
    patch<{ ok: boolean }>(`/agents/${key}`, { name, description }),
  deleteAgent: (key: string) => del<{ deleted: string }>(`/agents/${key}`),
  // ---- 018 squad graph ----
  // Read-only operator view of one task's persisted agent graph.
  agentGraph: (taskId: string) => get<AgentGraphView>(`/tasks/${encodeURIComponent(taskId)}/agent-graph`),
  // Operator stop: server-side it is audited (actor="operator") and refuses a
  // node that does not belong to the task in the path.
  stopAgentNode: (taskId: string, nodeId: string, cascade = false, reason = "") =>
    post<{ stopped: string[]; count: number }>(`/tasks/${encodeURIComponent(taskId)}/agent-graph/stop`, {
      node_id: nodeId,
      cascade,
      reason,
    }),
};

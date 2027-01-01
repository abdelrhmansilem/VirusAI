// Real backend client. /api/* is proxied to the Go backend (next.config rewrites).
// Returns the domain types in lib/types.ts. Shapes match the backend handlers;
// a few fields the backend serializes differently (e.g. created_at as a unix int)
// are passed through and formatted at the call site.

import { agentsApi } from "./api/agents";
import { assetsApi } from "./api/assets";
import { authApi } from "./api/auth";
import { commandsApi } from "./api/commands";
import { companiesApi } from "./api/companies";
import { constraintsApi } from "./api/constraints";
import { conversationsApi } from "./api/conversations";
import { explorationApi } from "./api/exploration";
import { familiesApi } from "./api/families";
import { goalsApi } from "./api/goals";
import { interceptApi } from "./api/intercept";
import { ledgerApi } from "./api/ledger";
import { llmApi } from "./api/llm";
import { llmRecordsApi } from "./api/llm-records";
import { mcpApi } from "./api/mcp";
import { notifyApi } from "./api/notify";
import { projectsApi } from "./api/projects";
import { proxyApi } from "./api/proxy";
import { settingsApi } from "./api/settings";
import { skillsApi } from "./api/skills";
import { statsApi } from "./api/stats";
import { strixApi } from "./api/strix";
import { syncApi } from "./api/sync";
import { systemApi } from "./api/system";
import { taskInterceptApi } from "./api/task-intercept";
import { tasksApi } from "./api/tasks";
import { threatModelsApi } from "./api/threat-models";
import { toolsApi } from "./api/tools";
import { trafficApi } from "./api/traffic";
import { visibilityApi } from "./api/visibility";
import { workspaceApi } from "./api/workspace";

export { http, sseUrl } from "./api/core";

export const api = {
  ...systemApi,
  ...authApi,
  ...tasksApi,
  ...threatModelsApi,
  ...statsApi,
  ...goalsApi,
  ...constraintsApi,
  ...taskInterceptApi,
  ...workspaceApi,
  ...assetsApi,
  ...companiesApi,
  ...explorationApi,
  ...familiesApi,
  ...trafficApi,
  ...settingsApi,
  ...notifyApi,
  ...ledgerApi,
  ...llmApi,
  ...agentsApi,
  ...conversationsApi,
  ...toolsApi,
  ...mcpApi,
  ...syncApi,
  ...skillsApi,
  ...visibilityApi,
  ...interceptApi,
  ...commandsApi,
  ...llmRecordsApi,
  ...projectsApi,
  ...proxyApi,
  ...strixApi,
};

import type { FamilyRoster } from "@/lib/types";

import { get } from "./core";

export const familiesApi = {
  // 024 T014: the roster the engine enforces, straight from the family manifest.
  // Read-only: the manifest is embedded in the binary and versioned, so there is
  // nothing to edit here.
  families: () => get<FamilyRoster>("/families"),
};

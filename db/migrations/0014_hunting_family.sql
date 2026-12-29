-- 019c: the hunting tool family.
--
-- The threat model tools (get/save/amend), and the coverage, notes and todo
-- tools that follow them in 019d and 019e, are their own family rather than
-- being sprinkled into "orchestration" or "fs": a role that can hunt should get
-- them because it is a hunter, not because it happens to carry a family that
-- also contains them.
--
-- Grants the family to the manager (which writes the model) and to the five
-- target-touching roles. Idempotent like 0012: re-running it changes nothing,
-- because the append is guarded by "not already present".
--
-- Nothing else is touched. An install that has customised its role families
-- keeps every value it set; this only ever appends one element to the roles
-- named here, and only when that element is absent. A role an operator has
-- renamed or deactivated is left exactly as it is.
UPDATE roles
SET tool_families = array_append(tool_families, 'hunting')
WHERE name IN ('manager', 'recon', 'webapp', 'api', 'mobile', 'cloud')
  AND NOT ('hunting' = ANY (tool_families));

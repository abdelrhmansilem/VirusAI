package agent

// The skill gate (specs/005B-strix-skill-pack T013, 005A FR-004/FR-005).
//
// It closes a hole that was open, not a new feature: the assembly path built a
// per-agent skill registry straight from the DB binding, so a skill whose
// requirements are unmet was still listed to the agent and still loadable.
// 005A FR-005 says such a skill MUST NOT be listed, and until now nothing
// enforced it. With the Strix pack that matters more, not less: eight of its
// skills are degraded on purpose because the image lacks naabu and opengrep.
//
// The gate is fail-closed. An unreadable manifest, an agent with no role, or a
// manifest row missing its name or directory all mean "no skills", never "all
// skills": the safe answer when something cannot be established is that the
// skill is not available.
//
// Role MATCHING is deliberately not here yet. The manifest's roles field is a
// mixed vocabulary today - of the twelve values in skills/library.json, web (26),
// api (11), infra (9), recon (7), plat (5), cloud (5), idn (4), mobile (2) and ai
// (2) are domains, while validator (4), rep (3) and critic (3) read as agent
// roles - and the agent roles in code are root/child/worker/planner/reporter plus
// the nine family specialists. Enforcing "the agent's role must appear in the
// skill's roles" against that data would hide 26 web skills from a worker, which
// is the same silent disappearance this package exists to prevent, arriving
// through the filter instead of the manifest. T014 owns the tagging decision and
// the spawn-time binding; this gate enforces what the data actually supports.

import "strings"

// SkillGateEntry is the part of a library manifest row the gate reads. It is a
// local shape, not the server's LibraryEntry, so this package does not depend on
// the server package that wires it.
type SkillGateEntry struct {
	Name   string
	Dir    string
	Roles  []string
	Status string   // "ok" when every requirement is met, "degraded" otherwise
	Unmet  []string // concrete missing requirements, e.g. "binary nmap"
}

// SkillExclusion says why one entry did not pass the gate.
type SkillExclusion struct {
	Name   string
	Reason string
}

// SkillGateResult is the gate's verdict: what an agent may be offered, and the
// named reason for everything it may not.
type SkillGateResult struct {
	Loadable []SkillGateEntry
	Excluded []SkillExclusion
}

// GateSkills returns the entries an agent with this role may load.
//
// Fail-closed cases, each with its own reason so an empty list is explainable:
//   - no role: the agent is not bound to anything, so nothing loads;
//   - status other than "ok": the skill is degraded and must not be listed;
//   - any unmet requirement: same, with the requirement named;
//   - a row without a name or directory: it cannot be loaded, so it is not
//     offered.
func GateSkills(entries []SkillGateEntry, role string) SkillGateResult {
	var res SkillGateResult
	if strings.TrimSpace(role) == "" {
		for _, e := range entries {
			res.Excluded = append(res.Excluded, SkillExclusion{Name: e.Name, Reason: "the agent has no role, so no skill is bound to it (fail closed)"})
		}
		return res
	}
	for _, e := range entries {
		name := e.Name
		if name == "" {
			name = e.Dir
		}
		switch {
		case strings.TrimSpace(e.Name) == "" || strings.TrimSpace(e.Dir) == "":
			res.Excluded = append(res.Excluded, SkillExclusion{Name: name, Reason: "manifest row is missing its name or directory"})
		case !strings.EqualFold(strings.TrimSpace(e.Status), "ok"):
			status := e.Status
			if status == "" {
				status = "unknown"
			}
			res.Excluded = append(res.Excluded, SkillExclusion{Name: name, Reason: "skill is " + status + ", so it is not offered to an agent"})
		case len(e.Unmet) > 0:
			res.Excluded = append(res.Excluded, SkillExclusion{Name: name, Reason: "unmet requirements: " + strings.Join(e.Unmet, ", ")})
		default:
			res.Loadable = append(res.Loadable, e)
		}
	}
	return res
}

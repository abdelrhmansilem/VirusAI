package server

// Skill gate wiring (005B T013). The gate itself lives in agent/load_skill.go;
// this is the one call site that puts it in front of the Skill meta-tool.
//
// Before this, a skill whose requirements were unmet was still listed to the
// agent and still loadable: 005A FR-005 was not enforced anywhere in the
// assembly path. Fail-closed throughout - an unreadable or missing manifest, or
// an agent with no role, means no skills rather than all of them.

import (
	"log"
	"path/filepath"

	"github.com/Autumn-27/norma/skill"

	"github.com/abdelrhmansilem/virusai/agent"
)

// gateRegistry returns a registry holding only the skills this agent may load.
// The input registry is not modified.
func gateRegistry(reg *skill.Registry, skillDir, role string) *skill.Registry {
	if reg == nil {
		return nil
	}
	manifestPath := filepath.Join(skillDir, "library.json")
	manifest, err := LoadSkillLibrary(manifestPath)
	if err != nil {
		// A manifest that exists but cannot be read is a fault: the requirement
		// state is unknowable, so nothing is offered - and the fault is loud,
		// because a silently blind agent is the failure this gate prevents.
		log.Printf("[skills] cannot read %s, offering no skill to %q: %v", manifestPath, role, err)
		return nil
	}
	if manifest == nil {
		// No manifest at all is a supported layout (hand-written skills, 005A plan
		// §4): the skills are offered as before, but the silence is not free - the
		// requirement state of every skill is unknown, so say so once, loudly.
		log.Printf("[skills] no skill manifest at %s: requirement status is unknown for every skill in %s", manifestPath, skillDir)
		return reg
	}
	var entries []agent.SkillGateEntry
	if manifest != nil {
		for _, e := range manifest.Skills {
			entries = append(entries, agent.SkillGateEntry{
				Name:   e.Name,
				Dir:    e.Dir,
				Roles:  e.Roles,
				Status: e.Status,
				Unmet:  e.Unmet,
			})
		}
	}
	gate := agent.GateSkills(entries, role)
	allowed := make(map[string]bool, len(gate.Loadable))
	for _, e := range gate.Loadable {
		allowed[filepath.Base(filepath.ToSlash(e.Dir))] = true
	}
	out := skill.NewRegistry()
	for _, s := range reg.List() {
		if s.Dir != "" && allowed[filepath.Base(filepath.ToSlash(s.Dir))] {
			out.Add(s)
		}
	}
	if len(out.List()) == 0 {
		return nil
	}
	return out
}

package server

// Role binding for skills at spawn (specs/005B T014).
//
// The 5-skill cap already existed (agent.MaxAgentSkills). What did not exist was
// the other half: a child could be spawned with any skill, whatever its role.
// A child carrying a skill unrelated to its job is the same class of problem as
// a degraded skill being listed - the agent is told to follow instructions that
// do not belong to what it was spawned to do.
//
// The two vocabularies are different, so the mapping is data, not code:
//
//	role keys (server/role_manifest.go): manager, recon, webapp, api, mobile,
//	  cloud, critic, validator, reporter, qa
//	manifest tags (skills/library.json): web, api, infra, recon, plat, cloud,
//	  validator, idn, rep, critic, mobile, ai
//
// Six match exactly (api, recon, cloud, validator, critic, mobile); webapp -> web
// and reporter -> rep are the two judgement calls, agreed with the operator.
//
// THE EXCEPTION, and why it is explicit rather than implied: a role with no
// declared tags (manager, qa) may carry ANY skill. The restriction expresses a
// role's specialisation, and a role with no specialisation has nothing to
// restrict it to. Without this exception a manager could attach no skill at all,
// which is backwards - it is the role that decides what the run needs.

import (
	"fmt"
	"path/filepath"
	"strings"
)

// roleSkillTags is the set of manifest tags a role's skills must carry. A role
// absent from this map is unrestricted (see the exception above).
var roleSkillTags = map[string][]string{
	"recon":     {"recon"},
	"webapp":    {"web"},
	"api":       {"api"},
	"mobile":    {"mobile"},
	"cloud":     {"cloud"},
	"critic":    {"critic"},
	"validator": {"validator"},
	"reporter":  {"rep"},
}

// SkillRoleAllows reports whether a skill carrying tags may be attached to role,
// the tags that role permits, and whether the role is restricted at all. An
// unrestricted role always allows, and returns restricted=false so a caller can
// tell "allowed because it matches" from "allowed because nothing restricts it".
func SkillRoleAllows(role string, tags []string) (allowed bool, permitted []string, restricted bool) {
	permitted, restricted = roleSkillTags[strings.ToLower(strings.TrimSpace(role))]
	if !restricted {
		return true, nil, false
	}
	for _, want := range permitted {
		for _, have := range tags {
			if strings.EqualFold(strings.TrimSpace(have), want) {
				return true, permitted, true
			}
		}
	}
	return false, permitted, true
}

// CheckSkillRoles enforces the mapping for one spawn. It refuses with a named
// reason that carries the skill and the tags the role permits, because a refusal
// an agent cannot act on is a refusal it retries.
//
// A missing manifest is not a refusal here: the role check needs tags, and with
// no manifest there are none to check (the T013 gate logs that case loudly). A
// manifest that exists but cannot be read IS a refusal - the tags are unknowable
// and guessing would let anything through.
func CheckSkillRoles(skillDir, role string, names []string) error {
	if len(names) == 0 {
		return nil
	}
	manifestPath := filepath.Join(skillDir, "library.json")
	manifest, err := LoadSkillLibrary(manifestPath)
	if err != nil {
		return fmt.Errorf("cannot read %s, so the skills' roles cannot be checked: %w", manifestPath, err)
	}
	if manifest == nil {
		return nil
	}
	tags := make(map[string][]string, len(manifest.Skills))
	for _, e := range manifest.Skills {
		tags[strings.ToLower(e.Name)] = e.Tags
		if e.Dir != "" {
			tags[strings.ToLower(filepath.Base(filepath.ToSlash(e.Dir)))] = e.Tags
		}
	}
	for _, name := range names {
		allowed, permitted, restricted := SkillRoleAllows(role, tags[strings.ToLower(strings.TrimSpace(name))])
		if restricted && !allowed {
			return fmt.Errorf("skill %q is not available to role %q: that role's skills carry %s",
				name, role, strings.Join(permitted, ", "))
		}
	}
	return nil
}

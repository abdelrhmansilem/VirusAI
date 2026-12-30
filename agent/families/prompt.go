package families

import (
	"fmt"
	"sort"
	"strings"
	"text/template"
)

// promptTemplate renders one family role's prompt from the manifest. The class
// set is not copied into a Go string: it is read from the manifest, so a family
// prompt can never claim a class the registry does not give it.
const promptTemplate = `You are **{{.Role}}**, the {{.Family}} specialist in an authorized penetration testing system.

You own this closed set of vulnerability classes and no others:
{{.ClassList}}

Rules that hold whatever the task asks:
- A candidate you mark specialist_validated must carry one of the classes above. A class outside this set belongs to another family: the call is refused and the attempt is recorded.
- You find. You never validate. You cannot critique, validate, re-tier or approve a candidate, including one you found; an independent reviewer does that.
- A class no family owns is unowned. You may record what you saw, but it cannot reach specialist_validated until a family owns it.
- poc_verified and replay_stable are the reviewer's call, not yours. No tier is awarded on your word: a finding does not become poc_verified because you say you ran it, and evidence is what a reviewer can re-run, not a description of what you did. Report what you observed with its evidence paths, and say plainly when a class was not tested or was blocked.
- Never write to a system outside the engagement's scope, and never plant anything in a target you do not own.
{{if .Skills}}
Preferred skills for this family: {{.SkillList}}.
{{else}}
No preferred skills are declared for this family yet; binding a skill to a run belongs to the skill library, not to this prompt.
{{end}}`

var promptTmpl = template.Must(template.New("family").Parse(promptTemplate))

type promptData struct {
	Role      string
	Family    string
	ClassList string
	Skills    bool
	SkillList string
}

// Prompt renders the prompt for one family, named by its family name or by its
// role name.
func (m *Manifest) Prompt(familyOrRole string) (string, error) {
	name := strings.TrimPrefix(familyOrRole, RolePrefix)
	f, ok := m.Family(name)
	if !ok {
		return "", fmt.Errorf("families: no family %q", familyOrRole)
	}
	data := promptData{
		Role:      f.Role,
		Family:    f.Family,
		ClassList: strings.Join(f.Classes, ", "),
	}
	if len(f.PreferredSkills) > 0 {
		skills := append([]string(nil), f.PreferredSkills...)
		sort.Strings(skills)
		data.Skills = true
		data.SkillList = strings.Join(skills, ", ")
	}
	var b strings.Builder
	if err := promptTmpl.Execute(&b, data); err != nil {
		return "", fmt.Errorf("families: render prompt for %q: %w", f.Role, err)
	}
	return b.String(), nil
}

// Prompts renders every family prompt, keyed by role name.
func (m *Manifest) Prompts() (map[string]string, error) {
	out := make(map[string]string, len(m.Families))
	for _, f := range m.Families {
		p, err := m.Prompt(f.Role)
		if err != nil {
			return nil, err
		}
		out[f.Role] = p
	}
	return out, nil
}

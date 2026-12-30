// Package families holds the phase-024 family manifest: which role owns which
// vulnerability class, and nothing else.
//
// The manifest is data, not policy code. A family role may create a
// specialist_validated candidate only for a class its family owns (FR-002), so
// the ownership question has exactly one answer for every class, and a class no
// family owns is unowned rather than guessed at (FR-003). Callers ask Owns or
// FamilyFor; they do not read the JSON.
package families

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
)

//go:embed manifest.json
var manifestJSON []byte

const (
	// FamilyCount is the number of families FR-001 requires. A manifest with a
	// different count is a mistake, not a smaller deployment.
	FamilyCount = 9
	// RolePrefix is the role-name prefix every family role carries.
	RolePrefix = "family-"
	// ManifestVersion is the schema version this package understands.
	ManifestVersion = 1
)

// Family is one family role and the closed class set it owns.
type Family struct {
	Role    string   `json:"role"`
	Family  string   `json:"family"`
	Classes []string `json:"classes"`
	// PreferredSkills names skills the family should reach for. It is a
	// declaration only: binding a skill to a run is the skill library's job
	// (005A), so an empty list is honest rather than a gap to fill here.
	PreferredSkills []string `json:"preferred_skills"`
}

// Shared declares a class two or more families both own. SC-001 allows shared
// classes only when they are written down here, with a reason: a class quietly
// listed twice is a coverage claim nobody reviewed.
type Shared struct {
	Class    string   `json:"class"`
	Families []string `json:"families"`
	Reason   string   `json:"reason"`
}

// Manifest is the parsed, validated family manifest.
type Manifest struct {
	Version  int      `json:"version"`
	Source   string   `json:"source"`
	Families []Family `json:"families"`
	Shared   []Shared `json:"shared"`

	ownerByClass map[string]string
	roleByFamily map[string]string
}

var classPattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// Load parses and validates the manifest built into the binary.
func Load() (*Manifest, error) {
	return Parse(manifestJSON)
}

// Parse parses and validates one manifest. It is exported so a test can feed it
// a manifest that must be refused, and so a future loader can read a manifest
// from disk without a second implementation of the rules.
func Parse(data []byte) (*Manifest, error) {
	var m Manifest
	dec := json.NewDecoder(strings.NewReader(string(data)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&m); err != nil {
		return nil, fmt.Errorf("families: parse manifest: %w", err)
	}
	if err := m.validate(); err != nil {
		return nil, err
	}
	return &m, nil
}

func (m *Manifest) validate() error {
	if m.Version != ManifestVersion {
		return fmt.Errorf("families: manifest version %d, want %d", m.Version, ManifestVersion)
	}
	if len(m.Families) != FamilyCount {
		return fmt.Errorf("families: %d families declared, want %d", len(m.Families), FamilyCount)
	}

	m.ownerByClass = make(map[string]string, len(m.Families))
	m.roleByFamily = make(map[string]string, len(m.Families))
	seenRole := make(map[string]bool, len(m.Families))
	classFamilies := make(map[string][]string)

	for _, f := range m.Families {
		if f.Family == "" {
			return fmt.Errorf("families: a family has no name")
		}
		if !classPattern.MatchString(f.Family) {
			return fmt.Errorf("families: family name %q is not lowercase kebab-case", f.Family)
		}
		if want := RolePrefix + f.Family; f.Role != want {
			return fmt.Errorf("families: family %q declares role %q, want %q", f.Family, f.Role, want)
		}
		if seenRole[f.Role] {
			return fmt.Errorf("families: role %q is declared twice", f.Role)
		}
		seenRole[f.Role] = true
		if len(f.Classes) == 0 {
			return fmt.Errorf("families: family %q owns no classes", f.Family)
		}
		m.roleByFamily[f.Family] = f.Role

		seenClass := make(map[string]bool, len(f.Classes))
		for _, c := range f.Classes {
			if !classPattern.MatchString(c) {
				return fmt.Errorf("families: family %q declares class %q, which is not lowercase kebab-case", f.Family, c)
			}
			if seenClass[c] {
				return fmt.Errorf("families: family %q lists class %q twice", f.Family, c)
			}
			seenClass[c] = true
			classFamilies[c] = append(classFamilies[c], f.Role)
			m.ownerByClass[c] = f.Role
		}
		seenSkill := make(map[string]bool, len(f.PreferredSkills))
		for _, skill := range f.PreferredSkills {
			if !classPattern.MatchString(skill) {
				return fmt.Errorf("families: family %q declares skill %q, which is not lowercase kebab-case", f.Family, skill)
			}
			if seenSkill[skill] {
				return fmt.Errorf("families: family %q lists skill %q twice", f.Family, skill)
			}
			seenSkill[skill] = true
		}
	}

	// A class listed by two families is allowed only when the manifest says so
	// and says why.
	sharedByClass := make(map[string]Shared, len(m.Shared))
	for _, s := range m.Shared {
		if _, ok := classFamilies[s.Class]; !ok {
			return fmt.Errorf("families: shared class %q is not owned by any family", s.Class)
		}
		if strings.TrimSpace(s.Reason) == "" {
			return fmt.Errorf("families: shared class %q has no reason", s.Class)
		}
		if _, dup := sharedByClass[s.Class]; dup {
			return fmt.Errorf("families: shared class %q is declared twice", s.Class)
		}
		if len(s.Families) < 2 {
			return fmt.Errorf("families: shared class %q lists fewer than two families", s.Class)
		}
		for _, role := range s.Families {
			if !seenRole[role] {
				return fmt.Errorf("families: shared class %q names unknown role %q", s.Class, role)
			}
		}
		sharedByClass[s.Class] = s
	}
	for class, roles := range classFamilies {
		if len(roles) < 2 {
			continue
		}
		s, declared := sharedByClass[class]
		if !declared {
			return fmt.Errorf("families: class %q is owned by %d families (%s) and is not declared shared",
				class, len(roles), strings.Join(roles, ", "))
		}
		got := append([]string(nil), roles...)
		want := append([]string(nil), s.Families...)
		sort.Strings(got)
		sort.Strings(want)
		if strings.Join(got, ",") != strings.Join(want, ",") {
			return fmt.Errorf("families: shared class %q declares families %s but is listed by %s",
				class, strings.Join(want, ", "), strings.Join(got, ", "))
		}
	}
	for class := range sharedByClass {
		if len(classFamilies[class]) < 2 {
			return fmt.Errorf("families: shared class %q is declared shared but only one family lists it", class)
		}
	}

	return nil
}

// FamilyFor returns the role that owns class. The second result is false for a
// class no family owns, which is a fact callers must handle rather than a gap to
// paper over: an unowned class cannot reach specialist_validated (FR-003).
func (m *Manifest) FamilyFor(class string) (string, bool) {
	role, ok := m.ownerByClass[normaliseClass(class)]
	return role, ok
}

// Owns reports whether role may create a specialist_validated candidate for
// class. It is the check FR-002 asks for, in one place.
func (m *Manifest) Owns(role, class string) bool {
	owner, ok := m.FamilyFor(class)
	if !ok {
		return false
	}
	if owner == role {
		return true
	}
	// A declared shared class is owned by every family that lists it.
	for _, s := range m.Shared {
		if normaliseClass(s.Class) != normaliseClass(class) {
			continue
		}
		for _, sharedRole := range s.Families {
			if sharedRole == role {
				return true
			}
		}
	}
	return false
}

// Classes returns every class the manifest names, sorted, once each.
func (m *Manifest) Classes() []string {
	out := make([]string, 0, len(m.ownerByClass))
	for c := range m.ownerByClass {
		out = append(out, c)
	}
	sort.Strings(out)
	return out
}

// Family returns one family by its name.
func (m *Manifest) Family(name string) (Family, bool) {
	for _, f := range m.Families {
		if f.Family == name {
			return f, true
		}
	}
	return Family{}, false
}

// RoleForFamily returns the role name a family is registered under.
func (m *Manifest) RoleForFamily(name string) (string, bool) {
	role, ok := m.roleByFamily[name]
	return role, ok
}

// normaliseClass trims and lowercases a class label so a caller passing "SQLi"
// from a model or a scanner hit still resolves to the class the manifest owns.
func normaliseClass(class string) string {
	return strings.ToLower(strings.TrimSpace(class))
}

package families

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

// buildManifest renders a manifest with n families, each owning one class of its
// own, so a test can change one thing and keep the rest valid.
func buildManifest(t *testing.T, n int, edit func(m map[string]any)) []byte {
	t.Helper()
	fams := make([]any, 0, n)
	for i := 0; i < n; i++ {
		fams = append(fams, map[string]any{
			"role":    fmt.Sprintf("family-fam%d", i),
			"family":  fmt.Sprintf("fam%d", i),
			"classes": []string{fmt.Sprintf("class%d", i)},
		})
	}
	m := map[string]any{
		"version":  1,
		"source":   "test",
		"families": fams,
		"shared":   []any{},
	}
	if edit != nil {
		edit(m)
	}
	out, err := json.Marshal(m)
	if err != nil {
		t.Fatalf("marshal test manifest: %v", err)
	}
	return out
}

func TestManifestLoads(t *testing.T) {
	m, err := Load()
	if err != nil {
		t.Fatalf("load the built-in manifest: %v", err)
	}
	if len(m.Families) != FamilyCount {
		t.Fatalf("families: want %d, got %d", FamilyCount, len(m.Families))
	}
	if !strings.Contains(m.Source, "AgntX-Hunter") {
		t.Errorf("manifest source does not name where the taxonomy came from: %q", m.Source)
	}
	for _, f := range m.Families {
		if f.Role != RolePrefix+f.Family {
			t.Errorf("family %q: role %q is not %q", f.Family, f.Role, RolePrefix+f.Family)
		}
		if len(f.Classes) == 0 {
			t.Errorf("family %q owns no classes", f.Family)
		}
	}
	// 89 classes is the taxonomy as recorded; a change here is a taxonomy
	// change and should be deliberate.
	if got := len(m.Classes()); got != 89 {
		t.Errorf("classes: want 89, got %d", got)
	}
}

func TestManifestClassSetsAreDisjointOrDeclaredShared(t *testing.T) {
	m, err := Load()
	if err != nil {
		t.Fatalf("load the built-in manifest: %v", err)
	}
	declared := make(map[string]bool, len(m.Shared))
	for _, s := range m.Shared {
		declared[s.Class] = true
	}
	seen := make(map[string]string, len(m.Classes()))
	for _, f := range m.Families {
		for _, c := range f.Classes {
			if first, dup := seen[c]; dup {
				if !declared[c] {
					t.Errorf("class %q is owned by both %q and %q and is not declared shared", c, first, f.Role)
				}
				continue
			}
			seen[c] = f.Role
		}
	}
}

func TestManifestOwnership(t *testing.T) {
	m, err := Load()
	if err != nil {
		t.Fatalf("load the built-in manifest: %v", err)
	}
	cases := []struct {
		class string
		role  string
	}{
		{"sqli", "family-injection"},
		{"stored-xss", "family-client-side"},
		{"idor", "family-access-auth"},
		{"ssrf", "family-request-forgery"},
		{"path-traversal", "family-file-path"},
		{"race-conditions", "family-business-logic"},
		{"subdomain-takeover", "family-infra"},
		{"graphql", "family-api"},
		{"prompt-injection", "family-llm-security"},
	}
	for _, c := range cases {
		role, ok := m.FamilyFor(c.class)
		if !ok {
			t.Errorf("class %q has no owner", c.class)
			continue
		}
		if role != c.role {
			t.Errorf("class %q: want owner %q, got %q", c.class, c.role, role)
		}
		if !m.Owns(c.role, c.class) {
			t.Errorf("%q should own %q", c.role, c.class)
		}
	}

	// Case and whitespace from a model or a scanner hit must not change the answer.
	if role, ok := m.FamilyFor("  SQLi "); !ok || role != "family-injection" {
		t.Errorf("class lookup is not case-insensitive: got %q, %v", role, ok)
	}

	// A finder from the 016 layer owns nothing here.
	if m.Owns("webapp", "sqli") {
		t.Error("the generic webapp finder must not own an injection class")
	}
	// A family role must not own another family's class.
	if m.Owns("family-api", "sqli") {
		t.Error("family-api must not own sqli")
	}
	// An unknown class is unowned, not a match for anybody.
	if role, ok := m.FamilyFor("not-a-real-class"); ok {
		t.Errorf("unknown class resolved to %q", role)
	}
	if m.Owns("family-injection", "not-a-real-class") {
		t.Error("an unknown class must never be owned")
	}
}

func TestParseAcceptsADeclaredSharedClass(t *testing.T) {
	data := buildManifest(t, 9, func(m map[string]any) {
		fams := m["families"].([]any)
		// fam0 and fam1 both list class0.
		first := fams[0].(map[string]any)
		second := fams[1].(map[string]any)
		second["classes"] = []string{"class1", "class0"}
		m["shared"] = []any{map[string]any{
			"class":    "class0",
			"families": []string{first["role"].(string), second["role"].(string)},
			"reason":   "both families reach the same parameter",
		}}
	})
	m, err := Parse(data)
	if err != nil {
		t.Fatalf("a declared shared class must parse: %v", err)
	}
	if !m.Owns("family-fam0", "class0") || !m.Owns("family-fam1", "class0") {
		t.Error("a declared shared class must be owned by every family that lists it")
	}
	if m.Owns("family-fam2", "class0") {
		t.Error("a family that does not list the shared class must not own it")
	}
}

func TestParseRefusesBrokenManifests(t *testing.T) {
	cases := []struct {
		name string
		data []byte
		want string
	}{
		{"not json", []byte("{"), "parse manifest"},
		{"unknown field", []byte(`{"version":1,"source":"t","families":[],"shared":[],"extra":true}`), "unknown field"},
		{"wrong version", buildManifest(t, 9, func(m map[string]any) { m["version"] = 2 }), "manifest version"},
		{"eight families", buildManifest(t, 8, nil), "want 9"},
		{"ten families", buildManifest(t, 10, nil), "want 9"},
		{"role does not match family", buildManifest(t, 9, func(m map[string]any) {
			m["families"].([]any)[0].(map[string]any)["role"] = "family-other"
		}), "want \"family-fam0\""},
		{"duplicate role", buildManifest(t, 9, func(m map[string]any) {
			m["families"].([]any)[1].(map[string]any)["family"] = "fam0"
			m["families"].([]any)[1].(map[string]any)["role"] = "family-fam0"
		}), "declared twice"},
		{"class with no owner", buildManifest(t, 9, func(m map[string]any) {
			m["families"].([]any)[0].(map[string]any)["classes"] = []string{}
		}), "owns no classes"},
		{"class name not kebab", buildManifest(t, 9, func(m map[string]any) {
			m["families"].([]any)[0].(map[string]any)["classes"] = []string{"SQLi"}
		}), "not lowercase kebab-case"},
		{"class listed twice in one family", buildManifest(t, 9, func(m map[string]any) {
			m["families"].([]any)[0].(map[string]any)["classes"] = []string{"class0", "class0"}
		}), "twice"},
		{"undeclared shared class", buildManifest(t, 9, func(m map[string]any) {
			m["families"].([]any)[1].(map[string]any)["classes"] = []string{"class1", "class0"}
		}), "not declared shared"},
		{"shared class with no reason", buildManifest(t, 9, func(m map[string]any) {
			m["families"].([]any)[1].(map[string]any)["classes"] = []string{"class1", "class0"}
			m["shared"] = []any{map[string]any{
				"class":    "class0",
				"families": []string{"family-fam0", "family-fam1"},
				"reason":   "   ",
			}}
		}), "no reason"},
		{"shared class naming an unknown role", buildManifest(t, 9, func(m map[string]any) {
			m["families"].([]any)[1].(map[string]any)["classes"] = []string{"class1", "class0"}
			m["shared"] = []any{map[string]any{
				"class":    "class0",
				"families": []string{"family-fam0", "family-nope"},
				"reason":   "test",
			}}
		}), "unknown role"},
		{"shared class that nobody lists twice", buildManifest(t, 9, func(m map[string]any) {
			m["shared"] = []any{map[string]any{
				"class":    "class0",
				"families": []string{"family-fam0", "family-fam1"},
				"reason":   "test",
			}}
		}), "only one family lists it"},
		{"shared class that does not exist", buildManifest(t, 9, func(m map[string]any) {
			m["shared"] = []any{map[string]any{
				"class":    "class-nope",
				"families": []string{"family-fam0", "family-fam1"},
				"reason":   "test",
			}}
		}), "not owned by any family"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			m, err := Parse(c.data)
			if err == nil {
				t.Fatalf("a broken manifest was accepted: %+v", m)
			}
			if !strings.Contains(err.Error(), c.want) {
				t.Fatalf("error %q does not mention %q", err.Error(), c.want)
			}
		})
	}
}

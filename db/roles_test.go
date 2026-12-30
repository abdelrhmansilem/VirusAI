package db

import (
	"context"
	"reflect"
	"sort"
	"testing"
)

func equalStringSet(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	x, y := append([]string(nil), a...), append([]string(nil), b...)
	sort.Strings(x)
	sort.Strings(y)
	return reflect.DeepEqual(x, y)
}

func TestRolesSeededExactly(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		t.Skipf("postgres unavailable (%v) - skipping", err)
	}
	defer d.Close()

	roles, err := d.ListRoles(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(roles) != 20 {
		t.Fatalf("seeded roles: want 20, got %d (%+v)", len(roles), roles)
	}
	byName := make(map[string]Role, len(roles))
	for _, r := range roles {
		byName[r.Name] = r
	}
	for _, want := range seededRoles {
		got, ok := byName[want.Name]
		if !ok {
			t.Errorf("role %q missing", want.Name)
			continue
		}
		if got.PromptKey != want.Name {
			t.Errorf("role %q prompt_key: want %q, got %q", want.Name, want.Name, got.PromptKey)
		}
		if !equalStringSet(got.Capabilities, want.Capabilities) {
			t.Errorf("role %q capabilities: want %v, got %v", want.Name, want.Capabilities, got.Capabilities)
		}
		if !equalStringSet(got.ToolFamilies, want.ToolFamilies) {
			t.Errorf("role %q tool_families: want %v, got %v", want.Name, want.ToolFamilies, got.ToolFamilies)
		}
		if !got.Active {
			t.Errorf("role %q should be active", want.Name)
		}
	}

	r, err := d.GetRole(context.Background(), "validator")
	if err != nil || r == nil || !equalStringSet(r.Capabilities, []string{CapabilityValidate}) {
		t.Fatalf("GetRole(validator): got %+v, %v", r, err)
	}
	missing, err := d.GetRole(context.Background(), "__no_such_role__")
	if err != nil || missing != nil {
		t.Fatalf("GetRole(unknown): want nil,nil, got %+v,%v", missing, err)
	}
}

func TestSeedRolesIdempotentAndEditable(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		t.Skipf("postgres unavailable (%v) - skipping", err)
	}
	defer d.Close()
	ctx := context.Background()

	before, err := d.ListRoles(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.SeedRoles(ctx); err != nil {
		t.Fatal(err)
	}
	after, err := d.ListRoles(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(after) != len(before) {
		t.Fatalf("re-seed duplicated roles: %d -> %d", len(before), len(after))
	}

	_, err = d.Exec("UPDATE roles SET active=false, capabilities=ARRAY['find','report']::text[] WHERE name='qa'")
	if err != nil {
		t.Fatal(err)
	}
	defer d.Exec("UPDATE roles SET active=true, capabilities=ARRAY['validate','report']::text[] WHERE name='qa'") //nolint:errcheck
	if err := d.SeedRoles(ctx); err != nil {
		t.Fatal(err)
	}
	r, err := d.GetRole(ctx, "qa")
	if err != nil || r == nil {
		t.Fatalf("GetRole(qa): %+v, %v", r, err)
	}
	if r.Active || !equalStringSet(r.Capabilities, []string{CapabilityFind, CapabilityReport}) {
		t.Fatalf("seed overwrote an edited role: %+v", r)
	}
}

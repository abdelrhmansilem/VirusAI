package agent

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// T006: one target, one key, however the agent spelled it.
func TestNormaliseTargetKey(t *testing.T) {
	// A real workspace root, because a bare name is a path only when it is a
	// directory the run can see.
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "repo"), 0o755); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		raw, want string
	}{
		{"acme.example", "acme.example"},
		{"ACME.Example", "acme.example"},
		{"https://acme.example/", "acme.example"},
		{"HTTPS://Acme.Example:443/", "acme.example"},
		{"http://acme.example:80/login/", "acme.example/login"},
		{"acme.example/login/", "acme.example/login"},
		{"https://acme.example/login?x=1#frag", "acme.example/login"},
		{"  acme.example  ", "acme.example"},
		// Paths inside the workspace collapse to one relative key.
		{filepath.Join(root, "repo"), "repo"},
		{"repo", "repo"},
		{filepath.Join(root, "repo") + "/", "repo"},
		{"./repo/../repo", "repo"},
		{root, "."},
	}
	for _, c := range cases {
		got, err := NormaliseTargetKey(c.raw, root)
		if err != nil {
			t.Fatalf("%q: %v", c.raw, err)
		}
		if got != c.want {
			t.Fatalf("%q -> %q, want %q", c.raw, got, c.want)
		}
	}

	// A sibling directory that merely shares a prefix is a different target, not
	// a path inside the root.
	sibling := root + "10/repo"
	got, err := NormaliseTargetKey(sibling, root)
	if err != nil {
		t.Fatal(err)
	}
	if got == "repo" {
		t.Fatalf("prefix confusion: /work/task-10/repo collapsed into the root's repo")
	}
	if strings.HasPrefix(got, "..") {
		t.Fatalf("escaped the root: %q", got)
	}

	// No workspace root: hosts only, and a host is still normalised.
	if got, err := NormaliseTargetKey("acme.example", ""); err != nil || got != "acme.example" {
		t.Fatalf("host without root: %q %v", got, err)
	}

	// Empty is refused, because an empty key would be one model for everything.
	if _, err := NormaliseTargetKey("   ", root); err == nil || !strings.Contains(err.Error(), "target is required") {
		t.Fatalf("empty target accepted: %v", err)
	}
}

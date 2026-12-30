package headless

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// git runs one git command in dir and fails the test if it does.
func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL=test@example.invalid",
		"GIT_COMMITTER_NAME=test", "GIT_COMMITTER_EMAIL=test@example.invalid",
	)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

// TestRequireFullHistory covers FR-009: a full repository passes, a shallow one
// is refused with the fix in the message, and a directory whose history cannot be
// read is refused rather than assumed complete.
func TestRequireFullHistory(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	root := t.TempDir()
	src := filepath.Join(root, "src")
	if err := os.Mkdir(src, 0o755); err != nil {
		t.Fatal(err)
	}
	git(t, src, "init", "-q", "-b", "main")
	if err := os.WriteFile(filepath.Join(src, "a.txt"), []byte("one\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, src, "add", "a.txt")
	git(t, src, "commit", "-q", "-m", "one")
	if err := os.WriteFile(filepath.Join(src, "a.txt"), []byte("two\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, src, "commit", "-q", "-am", "two")

	if err := RequireFullHistory(src); err != nil {
		t.Fatalf("a full repository was refused: %v", err)
	}

	shallow := filepath.Join(root, "shallow")
	git(t, root, "clone", "-q", "--depth", "1", "file://"+src, shallow)
	err := RequireFullHistory(shallow)
	if err == nil {
		t.Fatal("a shallow clone passed the history requirement")
	}
	if !strings.Contains(err.Error(), "shallow") || !strings.Contains(err.Error(), "fetch-depth") {
		t.Fatalf("refusal does not say what to do: %v", err)
	}

	plain := filepath.Join(root, "plain")
	if err := os.Mkdir(plain, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := RequireFullHistory(plain); err == nil {
		t.Fatal("a directory with no history passed the requirement")
	}
	if err := RequireFullHistory(""); err == nil {
		t.Fatal("an empty directory passed the requirement")
	}
}

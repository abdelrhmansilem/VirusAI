package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestStrixNoticeWrittenOnce is T011: the pack ships its attribution and change
// statement, the commit is the one read from the checkout, and a second import
// leaves the file alone while a changed import rewrites it.
func TestStrixNoticeWrittenOnce(t *testing.T) {
	src := writeStrixSource(t, map[string]string{
		"tooling/nmap.md": skillFile("nmap", "Port scanning", "# nmap\n\nnmap -sV target\n"),
	})
	dest := t.TempDir()
	opts := strixOptions{source: src, dest: dest, manifestPath: filepath.Join(dest, "library.json"), lookPath: stubLookPath("nmap")}
	if _, err := runImportStrixPack(opts); err != nil {
		t.Fatal(err)
	}

	path := filepath.Join(dest, "strix", "NOTICE")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("no NOTICE written: %v", err)
	}
	text := string(raw)
	for _, want := range []string{"Apache License 2.0", "usestrix/strix", "Changes were made to this material", "tool references were rewritten"} {
		if !strings.Contains(text, want) {
			t.Errorf("NOTICE is missing %q:\n%s", want, text)
		}
	}
	// The source here is a temp dir, not a git checkout, so the NOTICE must say the
	// commit was not verified rather than presenting a typed value as measured.
	if !strings.Contains(text, "not a git checkout") {
		t.Errorf("NOTICE claims a verified commit for a non-git source:\n%s", text)
	}

	first, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := runImportStrixPack(opts); err != nil {
		t.Fatal(err)
	}
	second, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if !second.ModTime().Equal(first.ModTime()) {
		t.Errorf("NOTICE was rewritten on an identical second run")
	}

	// A changed import rewrites it rather than leaving the old notice in place.
	if err := os.WriteFile(path, []byte("stale\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := runImportStrixPack(opts); err != nil {
		t.Fatal(err)
	}
	again, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(again) == "stale\n" {
		t.Error("a stale NOTICE was left in place")
	}
}

// TestStrixSourceCommitReadsCheckout proves the commit comes from the tree, not
// from the flag: a non-repo returns false, and a real checkout returns its HEAD.
func TestStrixSourceCommitReadsCheckout(t *testing.T) {
	if _, ok := strixSourceCommit(t.TempDir()); ok {
		t.Error("a directory that is not a git checkout reported a commit")
	}
	dir := t.TempDir()
	for _, args := range [][]string{
		{"init", "-q", "-b", "main"},
		{"-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "--allow-empty", "-m", "one"},
	} {
		if out, err := execGit(dir, args...); err != nil {
			t.Skipf("git unavailable (%v): %s", err, out)
		}
	}
	commit, ok := strixSourceCommit(dir)
	if !ok || len(commit) != 40 {
		t.Fatalf("commit = %q ok=%v, want a 40-char HEAD", commit, ok)
	}
}

// execGit runs one git command in dir (test helper).
func execGit(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

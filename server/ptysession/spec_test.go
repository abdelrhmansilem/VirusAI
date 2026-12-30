package ptysession

import (
	"strings"
	"testing"
)

// TestSpecForOSIsThePlatformRule is T040's acceptance as a test that runs
// anywhere: the first tab on Linux/macOS is a real shell, on Windows it is
// PowerShell, and an unknown profile fails with a reason the pane can show
// instead of starting something arbitrary.
func TestSpecForOSIsThePlatformRule(t *testing.T) {
	noEnv := func(string) string { return "" }

	linux, err := specForOS("linux", "default", "", "/work", noEnv)
	if err != nil {
		t.Fatalf("linux default: %v", err)
	}
	if strings.Contains(strings.ToLower(linux.Command), "powershell") {
		t.Fatalf("linux default started %q, want a POSIX shell", linux.Command)
	}
	if linux.Command != "/bin/bash" {
		t.Fatalf("linux default without $SHELL = %q, want /bin/bash", linux.Command)
	}

	withShell := func(k string) string {
		if k == "SHELL" {
			return "/usr/bin/zsh"
		}
		return ""
	}
	zsh, err := specForOS("linux", "shell", "", "/work", withShell)
	if err != nil {
		t.Fatalf("linux shell: %v", err)
	}
	if zsh.Command != "/usr/bin/zsh" {
		t.Fatalf("linux shell with $SHELL = %q, want the operator's shell", zsh.Command)
	}

	darwin, err := specForOS("darwin", "default", "", "/work", noEnv)
	if err != nil || darwin.Command != "/bin/bash" {
		t.Fatalf("darwin default = %q, %v; want /bin/bash", darwin.Command, err)
	}

	win, err := specForOS("windows", "default", "", `C:\work`, noEnv)
	if err != nil {
		t.Fatalf("windows default: %v", err)
	}
	if win.Command != "powershell.exe" {
		t.Fatalf("windows default = %q, want powershell.exe", win.Command)
	}

	// The engine refuses what it does not know, with a reason the pane shows.
	if _, err := specForOS("linux", "powershell", "", "/work", noEnv); err == nil {
		t.Fatal("a Windows profile on Linux must be refused, not started")
	} else if !strings.Contains(err.Error(), "unknown shell profile") {
		t.Fatalf("refusal = %v, want it to name the unknown profile", err)
	}
}

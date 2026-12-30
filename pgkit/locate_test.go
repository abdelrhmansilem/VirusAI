package pgkit

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// fakeInstall lays out a PostgreSQL-shaped tree: <dir>/<version>/bin with the two
// programs pgkit needs.
func fakeInstall(t *testing.T, root, version string, withInitdb bool) string {
	t.Helper()
	bin := filepath.Join(root, version, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, exeName("postgres")), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if withInitdb {
		if err := os.WriteFile(filepath.Join(bin, exeName("initdb")), []byte("#!/bin/sh\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return bin
}

// withGlobs points the system search at a fixture tree for the duration of a test.
func withGlobs(t *testing.T, globs ...string) {
	t.Helper()
	old := systemBinGlobs
	systemBinGlobs = globs
	t.Cleanup(func() { systemBinGlobs = old })
}

func TestLocateBinUsesSystemInstall(t *testing.T) {
	root := t.TempDir()
	fakeInstall(t, root, "14", true)
	fakeInstall(t, root, "16", true)
	fakeInstall(t, root, "17", true)
	withGlobs(t, filepath.Join(root, "*", "bin"))
	t.Setenv("VIRUSAI_PG_HOME", "")
	t.Setenv("PATH", "")
	got, err := locateBin("")
	if err != nil {
		t.Fatalf("system install not found: %v", err)
	}
	want := filepath.Join(root, "17", "bin")
	if got != want {
		t.Fatalf("locateBin = %q, want the highest version %q", got, want)
	}
}

func TestLocateBinPrefersConfiguredHome(t *testing.T) {
	sys := t.TempDir()
	fakeInstall(t, sys, "16", true)
	withGlobs(t, filepath.Join(sys, "*", "bin"))
	t.Setenv("PATH", "")

	env := t.TempDir()
	fakeInstall(t, env, "15", true)
	t.Setenv("VIRUSAI_PG_HOME", filepath.Join(env, "15"))
	got, err := locateBin("")
	if err != nil {
		t.Fatal(err)
	}
	if got != filepath.Join(env, "15", "bin") {
		t.Fatalf("VIRUSAI_PG_HOME did not win over the system install: %q", got)
	}

	cfg := t.TempDir()
	fakeInstall(t, cfg, "13", true)
	got, err = locateBin(filepath.Join(cfg, "13"))
	if err != nil {
		t.Fatal(err)
	}
	if got != filepath.Join(cfg, "13", "bin") {
		t.Fatalf("the configured Home did not win over VIRUSAI_PG_HOME: %q", got)
	}
}

func TestLocateBinSkipsIncompleteInstalls(t *testing.T) {
	root := t.TempDir()
	fakeInstall(t, root, "17", false) // postgres but no initdb
	fakeInstall(t, root, "16", true)
	withGlobs(t, filepath.Join(root, "*", "bin"))
	t.Setenv("VIRUSAI_PG_HOME", "")
	t.Setenv("PATH", "")
	got, err := locateBin("")
	if err != nil {
		t.Fatal(err)
	}
	if got != filepath.Join(root, "16", "bin") {
		t.Fatalf("locateBin = %q, want the complete 16 install", got)
	}
}

// When nothing is found the error has to say what was looked for, not just that
// something is missing.
func TestLocateBinNamesWhatItSearched(t *testing.T) {
	withGlobs(t, "/nonexistent/pgkit-test/*/bin")
	t.Setenv("VIRUSAI_PG_HOME", "")
	t.Setenv("PATH", "")
	_, err := locateBin("")
	if err == nil {
		t.Fatal("an empty search was reported as success")
	}
	for _, want := range []string{"VIRUSAI_PG_HOME", "/nonexistent/pgkit-test/*/bin"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("error does not mention %s: %v", want, err)
		}
	}
}

// The default list has to cover the platform it is running on: this is the part
// that makes a developer machine and a CI runner work without configuration.
func TestDefaultSystemGlobsCoverThePlatform(t *testing.T) {
	globs := defaultSystemBinGlobs()
	if len(globs) == 0 {
		t.Fatal("no system locations configured")
	}
	switch runtime.GOOS {
	case "windows":
		if !strings.Contains(strings.Join(globs, " "), "PostgreSQL") {
			t.Fatalf("windows globs = %v", globs)
		}
	case "darwin":
		if !strings.Contains(strings.Join(globs, " "), "homebrew") {
			t.Fatalf("darwin globs = %v", globs)
		}
	default:
		joined := strings.Join(globs, " ")
		for _, want := range []string{"/usr/lib/postgresql/*/bin", "/usr/pgsql-*/bin"} {
			if !strings.Contains(joined, want) {
				t.Fatalf("linux globs = %v, missing %s", globs, want)
			}
		}
	}
}

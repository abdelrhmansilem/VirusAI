package pgkit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The socket directory must be the cluster's own, never a system default. This
// asserts on the effective configuration rather than on a successful start: a
// start only fails on a machine where the system path is unwritable, so a
// regression would pass everywhere it ran and break on a Debian-family runner.
func TestEnsureSocketConfigPointsInsideCluster(t *testing.T) {
	dir := t.TempDir()
	conf := filepath.Join(dir, "postgresql.conf")
	if err := os.WriteFile(conf, []byte("# base postgresql config\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	c := &Cluster{cfg: Config{DataDir: dir}}

	if err := c.ensureSocketConfig(); err != nil {
		t.Fatalf("ensureSocketConfig: %v", err)
	}

	got := readConf(t, conf)
	want := "unix_socket_directories = '" + filepath.Join(dir, "sock") + "'"
	if !strings.Contains(got, want) {
		t.Fatalf("postgresql.conf does not pin the socket directory.\nwant line: %s\ngot:\n%s", want, got)
	}
	for _, systemPath := range []string{"/var/run/postgresql", "/tmp"} {
		if strings.Contains(got, "unix_socket_directories = '"+systemPath+"'") {
			t.Fatalf("socket directory is the system default %q, which a non-root user cannot write:\n%s", systemPath, got)
		}
	}
	if !strings.Contains(got, socketConfigMarker) {
		t.Fatalf("marker missing, so the next start would append again:\n%s", got)
	}
}

// A second start must not append a second copy.
func TestEnsureSocketConfigIsIdempotent(t *testing.T) {
	dir := t.TempDir()
	conf := filepath.Join(dir, "postgresql.conf")
	if err := os.WriteFile(conf, []byte("# base\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	c := &Cluster{cfg: Config{DataDir: dir}}
	for i := 0; i < 3; i++ {
		if err := c.ensureSocketConfig(); err != nil {
			t.Fatalf("call %d: %v", i+1, err)
		}
	}
	if n := strings.Count(readConf(t, conf), "unix_socket_directories"); n != 1 {
		t.Fatalf("unix_socket_directories appears %d times, want 1", n)
	}
}

// An existing cluster that predates this setting gets it on the next start,
// even though its config already carries the durability block that makes
// ensureConfig return early.
func TestEnsureSocketConfigUpgradesExistingCluster(t *testing.T) {
	dir := t.TempDir()
	conf := filepath.Join(dir, "postgresql.conf")
	existing := "# base\n\n# VirusAI Performance & Data Durability Settings\nport = 8792\nfsync = on\n"
	if err := os.WriteFile(conf, []byte(existing), 0o644); err != nil {
		t.Fatal(err)
	}
	c := &Cluster{cfg: Config{DataDir: dir}}

	if err := c.ensureConfig(); err != nil {
		t.Fatalf("ensureConfig: %v", err)
	}
	if err := c.ensureSocketConfig(); err != nil {
		t.Fatalf("ensureSocketConfig: %v", err)
	}

	if got := readConf(t, conf); !strings.Contains(got, "unix_socket_directories = '"+filepath.Join(dir, "sock")+"'") {
		t.Fatalf("existing cluster did not get the socket directory:\n%s", got)
	}
}

// A data directory whose config does not exist yet (before initdb) is not an
// error: the next start runs this again once initdb has written one.
func TestEnsureSocketConfigWithoutConfigIsNotAnError(t *testing.T) {
	c := &Cluster{cfg: Config{DataDir: filepath.Join(t.TempDir(), "not-initialised")}}
	if err := c.ensureSocketConfig(); err != nil {
		t.Fatalf("missing config must not fail: %v", err)
	}
}

func readConf(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(b)
}

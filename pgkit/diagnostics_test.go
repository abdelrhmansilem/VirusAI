package pgkit

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestStartFailureDiagnostics(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses shell-script PostgreSQL fixtures")
	}

	root := t.TempDir()
	bin := filepath.Join(root, "pgsql", "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, item := range []struct {
		name    string
		version string
	}{
		{name: "initdb", version: "initdb (PostgreSQL) 16.15-fixture"},
		{name: "postgres", version: "postgres (PostgreSQL) 16.16-fixture"},
		{name: "pg_ctl", version: "pg_ctl (PostgreSQL) 16.16-fixture"},
	} {
		script := "#!/bin/sh\n" +
			"if [ \"$1\" = \"--version\" ]; then\n" +
			fmt.Sprintf("  printf '%%s\\n' '%s'\n", item.version) +
			"  exit 0\n" +
			"fi\n"
		if item.name == "pg_ctl" {
			script += "if [ \"$1\" != \"start\" ]; then exit 2; fi\n"
			for line := 1; line <= 42; line++ {
				script += fmt.Sprintf("printf 'pg-log-%02d\\n' >> \"$5\"\n", line)
			}
			script += "exit 1\n"
		}
		if err := os.WriteFile(filepath.Join(bin, item.name), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	initdbTarget := filepath.Join(root, "postgresql-16.15", "bin", "initdb")
	if err := os.MkdirAll(filepath.Dir(initdbTarget), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(initdbTarget, []byte("#!/bin/sh\nprintf '%s\\n' 'initdb (PostgreSQL) 16.15-fixture'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(bin, "initdb")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(initdbTarget, filepath.Join(bin, "initdb")); err != nil {
		t.Fatal(err)
	}

	dataDir := filepath.Join(root, "cluster")
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		t.Fatal(err)
	}
	c := &Cluster{cfg: Config{DataDir: dataDir}, bin: bin}
	err := c.start(context.Background())
	if err == nil {
		t.Fatal("start succeeded, want the fixture pg_ctl failure")
	}
	got := err.Error()
	for _, want := range []string{
		"pg_ctl command:",
		filepath.Join(bin, "pg_ctl"),
		"\"start\"",
		"\"-D\"",
		"\"-l\"",
		"\"-w\"",
		"\"-t\" \"600\"",
		"PostgreSQL binary directory: " + bin,
		"initdb path: " + initdbTarget,
		"initdb selected path: " + filepath.Join(bin, "initdb"),
		"initdb --version: initdb (PostgreSQL) 16.15-fixture",
		"pg_ctl --version: pg_ctl (PostgreSQL) 16.16-fixture",
		"postgres --version: postgres (PostgreSQL) 16.16-fixture",
		"pg_ctl log (" + filepath.Join(root, "pg_ctl.log") + ", last 40 lines):",
		"pg-log-03",
		"pg-log-42",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("start error missing %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "pg-log-02") {
		t.Errorf("start error includes a line outside the last 40:\n%s", got)
	}
}

package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPostgresDSNPrecedence(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.json")
	os.WriteFile(cfgPath, []byte(`{"database":{"host":"10.1.2.3","port":6000,"user":"u","password":"p","dbname":"d","sslmode":"require"}}`), 0o644)
	t.Setenv("VIRUSAI_CONFIG", cfgPath)

	// no env DSN → built from config file fields
	t.Setenv("VIRUSAI_PG_DSN", "")
	got, _, err := PostgresDSN()
	want := "postgres://u:p@10.1.2.3:6000/d?sslmode=require"
	if err != nil || got != want {
		t.Fatalf("from file: got %q err %v want %q", got, err, want)
	}

	// env wins over config file
	t.Setenv("VIRUSAI_PG_DSN", "postgres://envwins/x")
	if got, _, err := PostgresDSN(); err != nil || got != "postgres://envwins/x" {
		t.Fatalf("env should win, got %q err %v", got, err)
	}

	// no env, no file → error (no built-in default)
	t.Setenv("VIRUSAI_PG_DSN", "")
	t.Setenv("VIRUSAI_CONFIG", filepath.Join(dir, "nope.json"))
	if got, _, err := PostgresDSN(); err == nil {
		t.Fatalf("missing config should error, got %q", got)
	}

	// full dsn in config file is used verbatim
	os.WriteFile(cfgPath, []byte(`{"database":{"dsn":"postgres://full/dsn"}}`), 0o644)
	t.Setenv("VIRUSAI_CONFIG", cfgPath)
	if got, _, err := PostgresDSN(); err != nil || got != "postgres://full/dsn" {
		t.Fatalf("file dsn verbatim, got %q err %v", got, err)
	}
}

// A config file that exists but is not valid JSON must fail loudly, not run with
// defaults (or report "no database config") as if the file were absent.
func TestMalformedConfigIsAnError(t *testing.T) {
	cfgPath := filepath.Join(t.TempDir(), "config.json")
	// What install.sh used to write for a password containing a double quote.
	os.WriteFile(cfgPath, []byte(`{"database":{"host":"h","password":"a"b","dbname":"d"},"skill_dir":"/s"}`), 0o644)
	t.Setenv("VIRUSAI_CONFIG", cfgPath)
	t.Setenv("VIRUSAI_PG_DSN", "")
	t.Setenv("VIRUSAI_SKILL_DIR", "")

	if _, _, err := PostgresDSN(); err == nil || !strings.Contains(err.Error(), "parse config file") {
		t.Fatalf("PostgresDSN: want a parse error, got %v", err)
	}
	if d, err := SkillDir(); err == nil {
		t.Fatalf("SkillDir: want a parse error, got dir %q", d)
	}
	if _, err := Load(); err == nil {
		t.Fatal("Load: want a parse error")
	}
}

func TestKeyDirOverrideAndDefault(t *testing.T) {
	// override wins
	dir := t.TempDir()
	t.Setenv("VIRUSAI_JWT_KEY_DIR", dir)
	if got := KeyDir(); got != dir && got != filepathAbs(dir) {
		t.Fatalf("override: got %q want %q", got, dir)
	}
}

// TestKeyDirPerPlatform pins the three per-user locations without depending on
// the host OS: the rule is a pure function of GOOS, the environment and home.
func TestKeyDirPerPlatform(t *testing.T) {
	env := func(m map[string]string) func(string) string {
		return func(k string) string { return m[k] }
	}
	cases := []struct {
		name string
		goos string
		env  map[string]string
		home string
		want string
	}{
		{"windows uses APPDATA", "windows", map[string]string{"APPDATA": `C:\\Users\\ana\\AppData\\Roaming`}, `C:\\Users\\ana`, filepath.Join(`C:\\Users\\ana\\AppData\\Roaming`, "VirusAI", "keys")},
		{"darwin uses Application Support", "darwin", nil, "/Users/ana", "/Users/ana/Library/Application Support/VirusAI/keys"},
		{"linux uses XDG_DATA_HOME", "linux", map[string]string{"XDG_DATA_HOME": "/home/ana/.local/share"}, "/home/ana", "/home/ana/.local/share/virusai/keys"},
		{"linux falls back to ~/.local/share", "linux", nil, "/home/ana", "/home/ana/.local/share/virusai/keys"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := keyDirFor(tc.goos, env(tc.env), tc.home); got != tc.want {
				t.Fatalf("keyDirFor(%s) = %q, want %q", tc.goos, got, tc.want)
			}
		})
	}
}

// TestKeyDirMigrationKeepsExistingKey is FR-009's other half: a key written by
// an earlier release is copied, not regenerated, so pinned sessions survive the
// move to the per-user directory.
func TestKeyDirMigrationKeepsExistingKey(t *testing.T) {
	legacy := t.TempDir()
	dst := t.TempDir()
	original := []byte("-----BEGIN PRIVATE KEY-----\nlegacy\n")
	if err := os.WriteFile(filepath.Join(legacy, "jwt.key"), original, 0o600); err != nil {
		t.Fatal(err)
	}
	copyLegacyKeysFrom(dst, []string{legacy})
	got, err := os.ReadFile(filepath.Join(dst, "jwt.key"))
	if err != nil {
		t.Fatalf("jwt.key was not migrated: %v", err)
	}
	if string(got) != string(original) {
		t.Fatalf("migrated key = %q, want the original bytes", got)
	}
	// A key already in the destination is never overwritten by an older copy.
	newer := []byte("current")
	if err := os.WriteFile(filepath.Join(dst, "jwt.key"), newer, 0o600); err != nil {
		t.Fatal(err)
	}
	copyLegacyKeysFrom(dst, []string{legacy})
	got, _ = os.ReadFile(filepath.Join(dst, "jwt.key"))
	if string(got) != string(newer) {
		t.Fatalf("existing key was overwritten: %q", got)
	}
}

func filepathAbs(p string) string {
	a, _ := filepath.Abs(p)
	return a
}

// TestDataDirResolution pins the three-way choice: explicit env, portable mode,
// per-user default. The last one is what keeps an extraction from writing
// anything beside the executable (T033).
func TestDataDirResolution(t *testing.T) {
	t.Run("env wins", func(t *testing.T) {
		dir := t.TempDir()
		t.Setenv("VIRUSAI_DATA_DIR", dir)
		t.Setenv("VIRUSAI_PORTABLE", "1")
		if got := DataDir(); got != dir && got != filepathAbs(dir) {
			t.Fatalf("DataDir() = %q, want the env override %q", got, dir)
		}
	})
	t.Run("portable keeps data and keys together beside the executable", func(t *testing.T) {
		t.Setenv("VIRUSAI_DATA_DIR", "")
		t.Setenv("VIRUSAI_PORTABLE", "1")
		if got, want := DataDir(), filepathAbs(filepath.Join(BaseDir(), "data")); got != want {
			t.Fatalf("DataDir() = %q, want %q", got, want)
		}
		// The key must travel with the store: a portable store whose key stayed
		// behind cannot be opened on another machine.
		if got, want := KeyDir(), filepathAbs(filepath.Join(BaseDir(), "keys")); got != want {
			t.Fatalf("KeyDir() in portable mode = %q, want %q", got, want)
		}
	})
	t.Run("default is the per-user directory", func(t *testing.T) {
		t.Setenv("VIRUSAI_DATA_DIR", "")
		t.Setenv("VIRUSAI_PORTABLE", "0")
		got := DataDir()
		if got == filepathAbs(filepath.Join(BaseDir(), "data")) {
			t.Fatalf("DataDir() = %q: default must not be beside the executable", got)
		}
		if !strings.HasSuffix(got, filepath.Join("virusai", "data")) && !strings.HasSuffix(got, filepath.Join("VirusAI", "data")) {
			t.Fatalf("DataDir() = %q, want a per-user .../virusai/data path", got)
		}
	})
}

// TestPortableFlagFile covers the launcher case: a file next to the binary is
// the flag, without any environment set.
func TestPortableFlagFile(t *testing.T) {
	t.Setenv("VIRUSAI_PORTABLE", "")
	flagPath := filepath.Join(BaseDir(), "portable.flag")
	if _, err := os.Stat(flagPath); err == nil {
		t.Skip("portable.flag already exists beside the test binary")
	}
	if Portable() {
		t.Fatal("Portable() = true with no flag file and no env")
	}
	if err := os.WriteFile(flagPath, []byte("portable"), 0o600); err != nil {
		t.Skipf("cannot write beside the test binary: %v", err)
	}
	defer os.Remove(flagPath)
	if !Portable() {
		t.Fatal("Portable() = false with a portable.flag beside the binary")
	}
}

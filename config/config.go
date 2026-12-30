// Package config loads runtime configuration from a JSON file, with environment
// variables taking precedence. Currently it carries the PostgreSQL connection.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

// Database is the PostgreSQL connection config. Either set DSN directly, or set
// the component fields and a DSN is assembled from them.
type Database struct {
	DSN      string `json:"dsn"`
	Host     string `json:"host"`
	Port     int    `json:"port"`
	User     string `json:"user"`
	Password string `json:"password"`
	DBName   string `json:"dbname"`
	SSLMode  string `json:"sslmode"`
}

// Config is the on-disk config file shape.
type Config struct {
	Database Database `json:"database"`
	SkillDir string   `json:"skill_dir"`
}

// BaseDir is the directory that anchors all runtime artifacts (config.json and
// the data/ store). It is the directory the running binary lives in, so a
// distributed executable keeps its files next to itself on any OS (Windows,
// Linux, …) regardless of the working directory it is launched from.
//
// When launched via `go run`, the binary is throwaway: it sits either in a temp
// build dir (cache miss → fresh link) OR straight inside the Go build cache
// (cache hit → run from $GOCACHE/.../...-d). We detect both and fall back to the
// current working directory so dev artifacts (data/, transcripts) and config
// resolve against the project dir, not the throwaway binary's location.
func BaseDir() string {
	exe, err := os.Executable()
	if err != nil {
		return "."
	}
	dir := filepath.Dir(exe)
	if isGoRunDir(dir) {
		return "." // throwaway `go run` binary → use CWD
	}
	return dir
}

// defaultKeyDir returns the per-user location for jwt.key and secret.key.
func defaultKeyDir() string {
	home, _ := os.UserHomeDir()
	return keyDirFor(runtime.GOOS, os.Getenv, home)
}

// keyDirFor is the platform rule as a pure function, so all three targets are
// testable on any one of them. Keys are data, not configuration: on Linux they
// belong under XDG_DATA_HOME (FR-009), not XDG_CONFIG_HOME.
func keyDirFor(goos string, getenv func(string) string, home string) string {
	switch goos {
	case "windows":
		if app := getenv("APPDATA"); app != "" {
			return filepath.Join(app, "VirusAI", "keys")
		}
	case "darwin":
		if home != "" {
			return filepath.Join(home, "Library", "Application Support", "VirusAI", "keys")
		}
	default:
		if xdg := getenv("XDG_DATA_HOME"); xdg != "" {
			return filepath.Join(xdg, "virusai", "keys")
		}
		if home != "" {
			return filepath.Join(home, ".local", "share", "virusai", "keys")
		}
	}
	return filepath.Join(BaseDir(), "keys")
}

// Portable reports whether this install keeps its whole store - data AND keys -
// beside the executable. That is opt-in: a flag file next to the binary, or
// VIRUSAI_PORTABLE=1 for a launcher that cannot drop one. Everything else uses
// the per-user directory, so an extraction into a downloads folder writes
// nothing beside the binary and works on Windows, where the install directory is
// not writable.
func Portable() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("VIRUSAI_PORTABLE"))) {
	case "1", "true", "yes", "on":
		return true
	}
	_, err := os.Stat(filepath.Join(BaseDir(), "portable.flag"))
	return err == nil
}

// userDataRoot is the per-user root that holds both `data` and `keys`, so a
// store and its key never end up on different machines by accident.
func userDataRoot() string {
	home, _ := os.UserHomeDir()
	switch runtime.GOOS {
	case "windows":
		if app := os.Getenv("APPDATA"); app != "" {
			return filepath.Join(app, "VirusAI")
		}
	case "darwin":
		if home != "" {
			return filepath.Join(home, "Library", "Application Support", "VirusAI")
		}
	default:
		if xdg := os.Getenv("XDG_DATA_HOME"); xdg != "" {
			return filepath.Join(xdg, "virusai")
		}
		if home != "" {
			return filepath.Join(home, ".local", "share", "virusai")
		}
	}
	return BaseDir()
}

// DataDir is the runtime data directory: traffic index, task files, transcripts
// and the embedded PostgreSQL cluster. Resolution order: VIRUSAI_DATA_DIR, then
// beside the executable in portable mode, then the per-user directory.
//
// Keys follow the same choice (see KeyDir), deliberately: a portable store whose
// key stayed on the machine that created it cannot be opened on another one,
// which defeats the only reason the mode exists. The consequence - a copied or
// lost stick is a readable store - is documented on the flag itself.
func DataDir() string {
	dir := strings.TrimSpace(os.Getenv("VIRUSAI_DATA_DIR"))
	if dir == "" {
		if Portable() {
			dir = filepath.Join(BaseDir(), "data")
		} else {
			dir = filepath.Join(userDataRoot(), "data")
		}
	}
	if abs, err := filepath.Abs(dir); err == nil {
		dir = abs
	}
	return dir
}

// LegacyDataDir is where releases before 0.2.0-beta.1 kept the store on every
// platform: beside the executable.
func LegacyDataDir() string { return filepath.Join(BaseDir(), "data") }

// LegacyDataConflict reports a store left beside the executable by an earlier
// release while this release would open a different directory. Starting fresh
// there would look exactly like data loss, so the caller refuses and says how to
// proceed instead of creating an empty store next to a full one.
//
// No conflict when: the store is portable (same directory), VIRUSAI_DATA_DIR
// names the directory explicitly, the two directories are the same, the legacy
// directory is absent or empty, or the new directory already exists (a completed
// move, or a deliberate fresh install alongside an old copy the operator kept).
func LegacyDataConflict() (legacy string, conflict bool) {
	if Portable() || strings.TrimSpace(os.Getenv("VIRUSAI_DATA_DIR")) != "" {
		return "", false
	}
	// A `go run` binary is throwaway: its "beside the executable" is the CWD,
	// where a data/ directory belongs to the developer, not to an install.
	if isGoRunDir(BaseDir()) {
		return "", false
	}
	legacy = LegacyDataDir()
	current := DataDir()
	if legacy == current {
		return "", false
	}
	entries, err := os.ReadDir(legacy)
	if err != nil || len(entries) == 0 {
		return "", false
	}
	if _, err := os.Stat(current); err == nil {
		return "", false
	}
	return legacy, true
}

// legacyKeyDirs lists places a key may already exist from an earlier release,
// newest-first. They are sources for the copy below, never destinations: the
// Linux default moved from XDG_CONFIG_HOME to XDG_DATA_HOME (FR-009), and an
// existing key must be migrated rather than regenerated, or every pinned
// desktop session breaks on upgrade.
func legacyKeyDirs(getenv func(string) string, home string) []string {
	dirs := []string{BaseDir()}
	if goos := runtime.GOOS; goos != "windows" && goos != "darwin" {
		if xdg := getenv("XDG_CONFIG_HOME"); xdg != "" {
			dirs = append(dirs, filepath.Join(xdg, "virusai", "keys"))
		}
		if home != "" {
			dirs = append(dirs, filepath.Join(home, ".config", "virusai", "keys"))
		}
	}
	return dirs
}

// copyLegacyKeys copies jwt.key / secret.key from the legacy base dir into dst
// when they are missing there. Originals are never deleted.
func copyLegacyKeys(dst string) {
	home, _ := os.UserHomeDir()
	copyLegacyKeysFrom(dst, legacyKeyDirs(os.Getenv, home))
}

// copyLegacyKeysFrom copies each key from the first legacy directory that has
// it. Originals are never deleted, and a key already present in dst wins.
func copyLegacyKeysFrom(dst string, sources []string) {
	for _, name := range []string{"jwt.key", "secret.key"} {
		dstPath := filepath.Join(dst, name)
		if _, err := os.Stat(dstPath); err == nil {
			continue
		}
		for _, src := range sources {
			if src == "" || src == dst {
				continue
			}
			if data, err := os.ReadFile(filepath.Join(src, name)); err == nil {
				_ = os.WriteFile(dstPath, data, 0o600)
				break
			}
		}
	}
}

// KeyDir holds jwt.key and secret.key: VIRUSAI_JWT_KEY_DIR (the Docker image points
// it at the /app/keys volume) or a per-user location. Never the browsable data dir.
// Legacy keys sitting in BaseDir() are copied (not moved) into the new location
// when it is empty, so an upgrade keeps working without deleting the originals.
func KeyDir() string {
	dir := strings.TrimSpace(os.Getenv("VIRUSAI_JWT_KEY_DIR"))
	if dir == "" {
		// Portable mode keeps the key with the store it belongs to.
		if Portable() {
			dir = filepath.Join(BaseDir(), "keys")
		} else {
			dir = defaultKeyDir()
		}
	}
	if abs, err := filepath.Abs(dir); err == nil {
		dir = abs
	}
	_ = os.MkdirAll(dir, 0o700)
	copyLegacyKeys(dir)
	return dir
}

// isGoRunDir reports whether dir is where `go run` parked its executable: under
// the system temp dir (cache miss), or anywhere inside a Go build cache
// (…/go-build/…, the cache-hit case — NOT under os.TempDir(), which is why the
// old temp-only check failed intermittently). In both cases the binary is
// throwaway, so config/data must resolve against the CWD.
func isGoRunDir(dir string) bool {
	if tmp := os.TempDir(); tmp != "" {
		if rel, err := filepath.Rel(tmp, dir); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return true
		}
	}
	for _, seg := range strings.Split(filepath.ToSlash(dir), "/") {
		if seg == "go-build" {
			return true
		}
	}
	return false
}

// Path returns the config file path. Resolution order:
//  1. env VIRUSAI_CONFIG (explicit override)
//  2. ./config.json in the current working directory (running from the project
//     dir — robust no matter where `go run` placed the temp/cached binary)
//  3. config.json next to the executable (a distributed binary keeps it beside)
//
// The first existing file wins. If none exist, the CWD path is returned so the
// "not found" message points at the project dir the user most likely expected.
func Path() string {
	if v := strings.TrimSpace(os.Getenv("VIRUSAI_CONFIG")); v != "" {
		return v
	}
	var candidates []string
	if cwd, err := os.Getwd(); err == nil {
		candidates = append(candidates, filepath.Join(cwd, "config.json"))
	}
	candidates = append(candidates, filepath.Join(BaseDir(), "config.json"))
	for _, c := range candidates {
		if _, err := os.Stat(c); err == nil {
			return c
		}
	}
	return candidates[0]
}

// Load reads and parses the config file. A missing file yields a zero Config (so
// callers fall back to defaults). A file that exists but cannot be read or parsed
// is an error: ignoring it would run with defaults the operator did not choose.
func Load() (Config, error) {
	var c Config
	path := Path()
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return c, fmt.Errorf("read config file %s: %w", path, err)
	}
	if err := json.Unmarshal(b, &c); err != nil {
		return Config{}, fmt.Errorf("parse config file %s: %w", path, err)
	}
	return c, nil
}

// SkillDir returns the skill root directory with precedence:
//
//	env VIRUSAI_SKILL_DIR  >  config file (skill_dir)  >  BaseDir()/skills
//
// The directory is created if it does not exist.
func SkillDir() (string, error) {
	var d string
	if v := strings.TrimSpace(os.Getenv("VIRUSAI_SKILL_DIR")); v != "" {
		d = v
	} else {
		c, err := Load()
		if err != nil {
			return "", err
		}
		if v := strings.TrimSpace(c.SkillDir); v != "" {
			d = v
		} else {
			d = filepath.Join(BaseDir(), "skills")
		}
	}
	_ = os.MkdirAll(d, 0o755)
	return d, nil
}

// PostgresDSN resolves the connection string with precedence:
//
//	env VIRUSAI_PG_DSN  >  config file (database.dsn, or assembled from fields)
//
// There is NO built-in fallback: when neither source supplies a database config,
// it returns an error naming the config path it inspected, so startup fails loudly
// instead of silently connecting to a wrong default. source describes where the
// DSN came from (for startup logging).
func PostgresDSN() (dsn, source string, err error) {
	if v := strings.TrimSpace(os.Getenv("VIRUSAI_PG_DSN")); v != "" {
		return v, "DATABASE_URL environment", nil
	}
	c, err := Load()
	if err != nil {
		return "", "", err
	}
	db := c.Database
	if d := strings.TrimSpace(db.DSN); d != "" {
		return d, "config file", nil
	}
	if db.Host != "" || db.DBName != "" || db.User != "" {
		return db.buildDSN(), "config file", nil
	}
	return "", "", fmt.Errorf("no database config found: the environment variable VIRUSAI_PG_DSN is not set, and config file %s provides no database (dsn or host/user/dbname). Create the config file or set the environment variable and retry", Path())
}

func (d Database) buildDSN() string {
	host := d.Host
	if host == "" {
		host = "127.0.0.1"
	}
	port := d.Port
	if port == 0 {
		port = 5432
	}
	ssl := d.SSLMode
	if ssl == "" {
		ssl = "disable"
	}
	u := url.URL{
		Scheme: "postgres",
		Host:   host + ":" + strconv.Itoa(port),
		Path:   "/" + d.DBName,
	}
	if d.User != "" {
		if d.Password != "" {
			u.User = url.UserPassword(d.User, d.Password)
		} else {
			u.User = url.User(d.User)
		}
	}
	u.RawQuery = url.Values{"sslmode": {ssl}}.Encode()
	return u.String()
}

// String is a redacted view of the resolved DSN (password masked) for logging.
func Redact(dsn string) string {
	u, err := url.Parse(dsn)
	if err != nil {
		return dsn
	}
	if u.User != nil {
		if _, hasPw := u.User.Password(); hasPw {
			u.User = url.UserPassword(u.User.Username(), "****")
		}
	}
	return fmt.Sprintf("%s", u.String())
}

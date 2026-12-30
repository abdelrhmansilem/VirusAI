// Package pgkit runs a private PostgreSQL cluster for VirusAI.
//
// The engine is Postgres-only: it speaks pgx, applies schema.sql and the
// versioned migrations on connect, and has no SQLite path. A desktop product
// cannot ask the operator to install a database server, so the engine ships a
// relocatable PostgreSQL tree and supervises it itself:
//
//	<exeDir>\pgsql\bin\postgres.exe        (fetched by scripts\fetch-postgres.ps1)
//	<dataDir>\pg\                          (cluster created on first run)
//
// Lifecycle is delegated to pg_ctl rather than to a raw postgres.exe child: it
// detaches, so a crash of the engine leaves the cluster up and the next launch
// adopts it instead of failing on a locked data directory. Everything binds to
// loopback and uses a generated password stored beside the cluster.
package pgkit

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// Config describes the cluster to start or adopt.
type Config struct {
	// Home is the directory that contains bin/, lib/ and share/ of a
	// PostgreSQL installation. Empty means: VIRUSAI_PG_HOME, then next to the
	// running executable, then PATH, then the operating system's standard
	// PostgreSQL locations (see systemBinGlobs).
	Home string
	// DataDir is the cluster directory. Created and initialised on first run.
	DataDir string
	// Port is the loopback TCP port. 0 means 8792.
	Port int
	// User and Database default to "virusai".
	User     string
	Database string
	// LogPath receives the server log. Empty means <DataDir>/server.log.
	LogPath string
}

// Cluster is a running PostgreSQL cluster owned by the engine.
type Cluster struct {
	cfg      Config
	bin      string // directory holding initdb / pg_ctl / postgres
	dsn      string
	adopted  bool // the cluster was already running when Start was called
	password string
}

const (
	defaultUser     = "virusai"
	defaultDatabase = "virusai"
	defaultPort     = 8792
	passwordFile    = "pg-password"
)

// Start initialises the cluster if needed, starts it, ensures the database
// exists, and returns a handle. The caller must Stop it on shutdown. Stop also
// shuts down a cluster adopted from an earlier (crashed) process, so no
// postmaster is orphaned after a normal quit.
func Start(ctx context.Context, cfg Config) (*Cluster, error) {
	if cfg.DataDir == "" {
		return nil, errors.New("pgkit: DataDir is required")
	}
	if cfg.Port == 0 {
		cfg.Port = defaultPort
	}
	if cfg.User == "" {
		cfg.User = defaultUser
	}
	if cfg.Database == "" {
		cfg.Database = defaultDatabase
	}
	if cfg.LogPath == "" {
		cfg.LogPath = filepath.Join(filepath.Dir(cfg.DataDir), "server.log")
	}

	bin, err := locateBin(cfg.Home)
	if err != nil {
		return nil, err
	}
	c := &Cluster{cfg: cfg, bin: bin}

	if err := os.MkdirAll(cfg.DataDir, 0o755); err != nil {
		return nil, fmt.Errorf("pgkit: create data dir: %w", err)
	}

	if c.running() {
		c.adopted = true
	} else {
		if err := c.init(ctx); err != nil {
			return nil, err
		}
		if err := c.start(ctx); err != nil {
			return nil, err
		}
	}

	c.password, err = c.loadOrCreatePassword()
	if err != nil {
		return nil, err
	}

	c.dsn = fmt.Sprintf("postgres://%s:%s@127.0.0.1:%d/%s?sslmode=disable",
		cfg.User, urlEscape(c.password), c.port(), cfg.Database)

	if err := c.ensureDatabase(ctx); err != nil {
		if !c.adopted {
			_ = c.Stop()
		}
		return nil, err
	}
	return c, nil
}

// DSN is the connection string for the engine's database.
func (c *Cluster) DSN() string { return c.dsn }

// Adopted reports whether this process found the cluster already running.
func (c *Cluster) Adopted() bool { return c.adopted }

// Port is the TCP port the cluster listens on.
func (c *Cluster) Port() int { return c.port() }

// Stop shuts the cluster down on engine exit, including a cluster adopted from
// an earlier process: this engine is the lifecycle owner for the cluster it
// connects to, so a crash -> adopt -> normal quit must not leave an orphan
// postmaster bound to the port (see FR-B / US2 in the 008 spec). The adopted
// flag only changes how the port is reported (see port); it does not exempt a
// cluster from being stopped.
func (c *Cluster) Stop() error {
	if c == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	out, err := c.run(ctx, "pg_ctl", "stop", "-D", c.cfg.DataDir, "-m", "fast", "-w")
	if err != nil {
		return fmt.Errorf("pgkit: stop: %w (%s)", err, strings.TrimSpace(out))
	}
	return nil
}

// init creates the cluster directory when it is missing.
func (c *Cluster) init(ctx context.Context) error {
	if _, err := os.Stat(filepath.Join(c.cfg.DataDir, "PG_VERSION")); err == nil {
		return nil // already initialised, just stopped
	}
	if err := os.MkdirAll(c.cfg.DataDir, 0o755); err != nil {
		return fmt.Errorf("pgkit: create cluster dir: %w", err)
	}

	password, err := randomPassword()
	if err != nil {
		return err
	}
	// The password file must live outside the cluster directory: initdb refuses
	// to initialise a directory that is not empty, and it would see this file.
	pwHandle, err := os.CreateTemp("", "virusai-initdb-*.pw")
	if err != nil {
		return fmt.Errorf("pgkit: create password file: %w", err)
	}
	pwFile := pwHandle.Name()
	defer os.Remove(pwFile)
	if _, err := pwHandle.WriteString(password); err != nil {
		_ = pwHandle.Close()
		return fmt.Errorf("pgkit: write password file: %w", err)
	}
	if err := pwHandle.Close(); err != nil {
		return fmt.Errorf("pgkit: close password file: %w", err)
	}

	// --locale=C keeps the cluster independent of the machine's regional
	// settings (a Turkish or Arabic Windows locale changes collation and sort
	// order, which would make a migrated database behave differently here).
	out, err := c.run(ctx, "initdb",
		"-D", c.cfg.DataDir,
		"-U", c.cfg.User,
		"-A", "scram-sha-256",
		"--pwfile", pwFile,
		"-E", "UTF8",
		"--locale=C",
	)
	if err != nil {
		return fmt.Errorf("pgkit: initdb: %w (%s)", err, tail(out, 800))
	}
	if err := os.WriteFile(filepath.Join(c.cfg.DataDir, passwordFile), []byte(password), 0o600); err != nil {
		return fmt.Errorf("pgkit: store password: %w", err)
	}

	// Pin the port and performance settings in the cluster config
	return c.ensureConfig()
}

func (c *Cluster) ensureConfig() error {
	conf := filepath.Join(c.cfg.DataDir, "postgresql.conf")
	b, err := os.ReadFile(conf)
	if err != nil {
		return nil
	}
	content := string(b)

	fastUnsafe := os.Getenv("VIRUSAI_PG_FAST_UNSAFE") == "1"
	fsyncVal := "on"
	syncCommitVal := "on"
	fullPageVal := "on"
	walDelay := "200ms"
	checkpointTimeout := "15min"
	if fastUnsafe {
		fsyncVal = "off"
		syncCommitVal = "off"
		fullPageVal = "off"
		walDelay = "1000ms"
		checkpointTimeout = "30min"
	}

	// Auto-migrate legacy unsafe configurations (fsync = off) to crash-safe durable settings
	if strings.Contains(content, "fsync = off") && !fastUnsafe {
		migrated := strings.ReplaceAll(content, "fsync = off", "fsync = on")
		migrated = strings.ReplaceAll(migrated, "synchronous_commit = off", "synchronous_commit = on")
		migrated = strings.ReplaceAll(migrated, "full_page_writes = off", "full_page_writes = on")
		migrated = strings.ReplaceAll(migrated, "# VirusAI Performance & Instant-Start Settings", "# VirusAI Performance & Data Durability Settings")
		if err := os.WriteFile(conf, []byte(migrated), 0o644); err != nil {
			return fmt.Errorf("pgkit: migrate postgresql.conf to durable settings: %w", err)
		}
		return nil
	}

	if strings.Contains(content, "# VirusAI Performance & Data Durability Settings") ||
		(fastUnsafe && strings.Contains(content, "fsync = off")) {
		return nil
	}

	f, err := os.OpenFile(conf, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("pgkit: open postgresql.conf: %w", err)
	}
	defer f.Close()
	_, werr := fmt.Fprintf(f, "\n# VirusAI Performance & Data Durability Settings\nport = %d\nlisten_addresses = '127.0.0.1'\nmax_connections = 100\nfsync = %s\nsynchronous_commit = %s\nfull_page_writes = %s\nshared_buffers = 128MB\nwal_writer_delay = %s\ncheckpoint_timeout = %s\n",
		c.cfg.Port, fsyncVal, syncCommitVal, fullPageVal, walDelay, checkpointTimeout)
	if werr != nil {
		return fmt.Errorf("pgkit: write postgresql.conf: %w", werr)
	}
	return nil
}

// socketDir is the directory the server keeps its unix socket and lock file in.
//
// It is inside the cluster's own directory on purpose. The packaged default is
// /var/run/postgresql, which a non-root user cannot write, and PostgreSQL then
// starts, logs that it is listening, and dies with
//
//	FATAL: could not create lock file "/var/run/postgresql/.s.PGSQL.<port>.lock": Permission denied
//
// which pg_ctl reports only as "could not start server". Owning the path means
// a start never depends on a system directory the process cannot write.
func (c *Cluster) socketDir() string {
	return filepath.Join(c.cfg.DataDir, "sock")
}

// socketConfigLine is the postgresql.conf setting that pins the socket
// directory, with the marker used to recognise it on later starts.
const socketConfigMarker = "# VirusAI: unix socket inside the cluster directory"

// ensureSocketConfig makes postgresql.conf point unix_socket_directories at
// socketDir. It runs on every start and appends only when the marker is absent,
// so an existing cluster picks it up on its next start and a second call is a
// no-op. A missing config (before initdb) is not an error: initdb writes one,
// and the next start runs this again.
func (c *Cluster) ensureSocketConfig() error {
	conf := filepath.Join(c.cfg.DataDir, "postgresql.conf")
	b, err := os.ReadFile(conf)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("pgkit: read postgresql.conf: %w", err)
	}
	if strings.Contains(string(b), socketConfigMarker) {
		return nil
	}
	f, err := os.OpenFile(conf, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("pgkit: open postgresql.conf: %w", err)
	}
	defer f.Close()
	// Single quotes are doubled inside a postgresql.conf string literal.
	dir := strings.ReplaceAll(c.socketDir(), "'", "''")
	if _, err := fmt.Fprintf(f, "\n%s\nunix_socket_directories = '%s'\n", socketConfigMarker, dir); err != nil {
		return fmt.Errorf("pgkit: write unix_socket_directories: %w", err)
	}
	return nil
}

// start launches the cluster and waits for it to accept connections.
func (c *Cluster) start(ctx context.Context) error {
	_ = c.ensureConfig()
	if err := c.ensureSocketConfig(); err != nil {
		return err
	}
	// postgres creates the socket file, not the directory.
	if err := os.MkdirAll(c.socketDir(), 0o700); err != nil {
		return fmt.Errorf("pgkit: create socket directory %s: %w", c.socketDir(), err)
	}
	ctlLog := filepath.Join(filepath.Dir(c.cfg.DataDir), "pg_ctl.log")
	args := []string{"start", "-D", c.cfg.DataDir, "-l", ctlLog, "-w", "-t", "600"}
	out, err := c.runDetached(ctx, "pg_ctl", args...)
	if err != nil {
		log, logErr := tailFileLines(ctlLog, 40)
		if logErr != nil {
			log = fmt.Sprintf("(could not read log: %v)", logErr)
		}
		return fmt.Errorf("pgkit: start: %w (%s)\npg_ctl command: %s\n%s\npg_ctl log (%s, last 40 lines):\n%s",
			err, tail(out, 800), formatCommandLine(filepath.Join(c.bin, exeName("pg_ctl")), args), c.binaryDiagnostics(), ctlLog, log)
	}
	return nil
}

// running reports whether a live postmaster is serving this data directory.
func (c *Cluster) running() bool {
	pidFile := filepath.Join(c.cfg.DataDir, "postmaster.pid")
	b, err := os.ReadFile(pidFile)
	if err != nil {
		return false
	}
	lines := strings.Split(string(b), "\n")
	if len(lines) < 6 {
		return false
	}
	pid, err := strconv.Atoi(strings.TrimSpace(lines[0]))
	if err != nil || pid <= 0 {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	out, err := c.run(ctx, "pg_ctl", "-D", c.cfg.DataDir, "status")
	if err != nil || !strings.Contains(strings.ToLower(out), "running") {
		return false
	}
	// A stale pid file after a power loss passes `pg_ctl status` only when the
	// pid was recycled by an unrelated process, so confirm the TCP listener.
	return dialable(c.port(), 2*time.Second)
}

// port returns the effective port: the configured one when the cluster was
// created by us, otherwise the port recorded in postmaster.pid (an adopted
// cluster may have been started with different settings).
func (c *Cluster) port() int {
	pidFile := filepath.Join(c.cfg.DataDir, "postmaster.pid")
	if b, err := os.ReadFile(pidFile); err == nil {
		lines := strings.Split(string(b), "\n")
		if len(lines) >= 4 {
			if p, err := strconv.Atoi(strings.TrimSpace(lines[3])); err == nil && p > 0 {
				return p
			}
		}
	}
	return c.cfg.Port
}

func (c *Cluster) ensureDatabase(ctx context.Context) error {
	adminDSN := fmt.Sprintf("postgres://%s:%s@127.0.0.1:%d/postgres?sslmode=disable",
		c.cfg.User, urlEscape(c.password), c.port())
	conn, err := pgx.Connect(ctx, adminDSN)
	if err != nil {
		return fmt.Errorf("pgkit: connect to postgres: %w", err)
	}
	defer conn.Close(context.Background())

	var exists bool
	err = conn.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_database WHERE datname=$1)`, c.cfg.Database).Scan(&exists)
	if err != nil {
		return fmt.Errorf("pgkit: lookup database: %w", err)
	}
	if exists {
		return nil
	}
	// Identifiers cannot be parameterised; quote the name the way Postgres does.
	quoted := `"` + strings.ReplaceAll(c.cfg.Database, `"`, `""`) + `"`
	if _, err := conn.Exec(ctx, "CREATE DATABASE "+quoted); err != nil {
		return fmt.Errorf("pgkit: create database %s: %w", c.cfg.Database, err)
	}
	return nil
}

func (c *Cluster) loadOrCreatePassword() (string, error) {
	path := filepath.Join(c.cfg.DataDir, passwordFile)
	if b, err := os.ReadFile(path); err == nil {
		if pw := strings.TrimSpace(string(b)); pw != "" {
			return pw, nil
		}
	}
	// An existing cluster whose password file was lost cannot be used: the
	// superuser password is not recoverable. Fail with an actionable message
	// instead of retrying the connection with a fresh random string.
	if c.adopted || fileExists(filepath.Join(c.cfg.DataDir, "PG_VERSION")) {
		return "", fmt.Errorf("pgkit: cluster at %s is already initialised but %s is missing; delete the directory to reinitialise", c.cfg.DataDir, passwordFile)
	}
	pw, err := randomPassword()
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(path, []byte(pw), 0o600); err != nil {
		return "", fmt.Errorf("pgkit: store password: %w", err)
	}
	return pw, nil
}

// run executes a PostgreSQL client program from the resolved bin directory.
func (c *Cluster) run(ctx context.Context, name string, args ...string) (string, error) {
	exe := filepath.Join(c.bin, exeName(name))
	cmd := exec.CommandContext(ctx, exe, args...)
	cmd.Env = append(os.Environ(), "PGCONNECT_TIMEOUT=10")
	hideWindow(cmd)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func (c *Cluster) binaryDiagnostics() string {
	lines := []string{fmt.Sprintf("PostgreSQL binary directory: %s", resolvePath(c.bin))}
	for _, name := range []string{"initdb", "pg_ctl", "postgres"} {
		selected := filepath.Join(c.bin, exeName(name))
		exe := resolvePath(selected)
		lines = append(lines, fmt.Sprintf("%s path: %s", name, exe))
		if exe != selected {
			lines = append(lines, fmt.Sprintf("%s selected path: %s", name, selected))
		}
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		cmd := exec.CommandContext(ctx, exe, "--version")
		hideWindow(cmd)
		out, err := cmd.CombinedOutput()
		cancel()
		version := strings.TrimSpace(string(out))
		if err != nil {
			lines = append(lines, fmt.Sprintf("%s --version: %s (error: %v)", name, version, err))
		} else {
			lines = append(lines, fmt.Sprintf("%s --version: %s", name, version))
		}
	}
	return strings.Join(lines, "\n")
}

func resolvePath(path string) string {
	absolute, err := filepath.Abs(path)
	if err == nil {
		path = absolute
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err == nil {
		return resolved
	}
	return path
}

func formatCommandLine(exe string, args []string) string {
	parts := make([]string, 0, len(args)+1)
	parts = append(parts, strconv.Quote(exe))
	for _, arg := range args {
		parts = append(parts, strconv.Quote(arg))
	}
	return strings.Join(parts, " ")
}

func tailFileLines(path string, count int) (string, error) {
	if count <= 0 {
		return "", nil
	}
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()

	lines := make([]string, 0, count)
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
	for scanner.Scan() {
		if len(lines) == count {
			copy(lines, lines[1:])
			lines = lines[:count-1]
		}
		lines = append(lines, scanner.Text())
	}
	if err := scanner.Err(); err != nil {
		return strings.Join(lines, "\n"), err
	}
	return strings.Join(lines, "\n"), nil
}

// locateBin resolves the directory holding the PostgreSQL programs.
//
// Order: the configured Home, then VIRUSAI_PG_HOME, then the directory next to
// the running executable (where a shipped tree lives), then PATH, then the
// operating system's standard installation locations.
//
// The system locations matter because a developer machine and a CI runner both
// usually have PostgreSQL installed and neither puts it on PATH: Debian/Ubuntu
// keeps it under /usr/lib/postgresql/<version>/bin, Fedora under /usr/pgsql-<v>,
// Homebrew under its opt tree, and the Windows installer under Program Files.
// Without them every caller has to be told the path, and the tests that start
// their own cluster fail on a machine that plainly has PostgreSQL.
func locateBin(home string) (string, error) {
	var candidates []string
	for _, configured := range []string{home, strings.TrimSpace(os.Getenv("VIRUSAI_PG_HOME"))} {
		if configured == "" {
			continue
		}
		candidates = append(candidates, filepath.Join(configured, "bin"), configured)
	}
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		candidates = append(candidates,
			filepath.Join(dir, "pgsql", "bin"),
			filepath.Join(dir, "..", "pgsql", "bin"),
			filepath.Join(dir, "resources", "pgsql", "bin"),
		)
	}
	for _, dir := range candidates {
		if ok, abs := binDirUsable(dir); ok {
			return abs, nil
		}
	}
	if p, err := exec.LookPath(exeName("postgres")); err == nil {
		if ok, abs := binDirUsable(filepath.Dir(p)); ok {
			return abs, nil
		}
	}
	for _, pattern := range systemBinGlobs {
		matches, err := filepath.Glob(pattern)
		if err != nil {
			continue
		}
		// Highest version first: 17 before 16 before 15.
		sort.Sort(sort.Reverse(sort.StringSlice(matches)))
		for _, dir := range matches {
			if ok, abs := binDirUsable(dir); ok {
				return abs, nil
			}
		}
	}
	return "", fmt.Errorf("pgkit: PostgreSQL binaries not found. Looked at %s, then PATH, then %s. Set VIRUSAI_PG_HOME to a PostgreSQL installation (the directory holding bin/), or run scripts\\fetch-postgres.ps1 to ship one next to the executable",
		"VIRUSAI_PG_HOME and the directory next to the executable", strings.Join(systemBinGlobs, ", "))
}

// binDirUsable reports whether dir holds the two programs pgkit needs, and its
// absolute path when it does.
func binDirUsable(dir string) (bool, string) {
	if !fileExists(filepath.Join(dir, exeName("postgres"))) || !fileExists(filepath.Join(dir, exeName("initdb"))) {
		return false, ""
	}
	if abs, err := filepath.Abs(dir); err == nil {
		return true, abs
	}
	return true, dir
}

// systemBinGlobs are the places each platform installs PostgreSQL by default.
// They are a variable so a test can point them at a fixture tree.
var systemBinGlobs = defaultSystemBinGlobs()

func defaultSystemBinGlobs() []string {
	switch runtime.GOOS {
	case "windows":
		return []string{
			filepath.Join(os.Getenv("ProgramFiles"), "PostgreSQL", "*", "bin"),
		}
	case "darwin":
		return []string{
			"/opt/homebrew/opt/postgresql@*/bin",
			"/opt/homebrew/opt/postgresql/bin",
			"/usr/local/opt/postgresql@*/bin",
			"/usr/local/opt/postgresql/bin",
			"/Applications/Postgres.app/Contents/Versions/*/bin",
		}
	default:
		return []string{
			"/usr/lib/postgresql/*/bin",
			"/usr/pgsql-*/bin",
			"/usr/local/pgsql/bin",
		}
	}
}

func exeName(name string) string {
	if runtime.GOOS == "windows" {
		return name + ".exe"
	}
	return name
}

func fileExists(path string) bool {
	st, err := os.Stat(path)
	return err == nil && !st.IsDir()
}

func dialable(port int, timeout time.Duration) bool {
	conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), timeout)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

func randomPassword() (string, error) {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("pgkit: random password: %w", err)
	}
	return hex.EncodeToString(b), nil
}

// urlEscape percent-encodes the characters that would break a DSN. Hex output
// of randomPassword never needs it, but a password supplied by hand might.
func urlEscape(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9',
			r == '-', r == '_', r == '.', r == '~':
			b.WriteRune(r)
		default:
			b.WriteString(fmt.Sprintf("%%%02X", r))
		}
	}
	return b.String()
}

func tail(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) <= n {
		return s
	}
	return "…" + s[len(s)-n:]
}

// runDetached executes a PostgreSQL program that leaves a background daemon
// behind (pg_ctl start). Capturing its output through a pipe deadlocks: the
// daemon inherits the pipe's write end, so the copy never reaches EOF and Run
// waits forever even though pg_ctl itself already exited. A real file has no
// such coupling: holding a file handle cannot block the reader.
func (c *Cluster) runDetached(ctx context.Context, name string, args ...string) (string, error) {
	exe := filepath.Join(c.bin, exeName(name))
	f, err := os.CreateTemp("", "virusai-"+name+"-*.log")
	if err != nil {
		return "", err
	}
	path := f.Name()
	defer os.Remove(path)

	cmd := exec.CommandContext(ctx, exe, args...)
	cmd.Env = append(os.Environ(), "PGCONNECT_TIMEOUT=10")
	cmd.Stdout = f
	cmd.Stderr = f
	hideWindow(cmd)
	runErr := cmd.Run()
	_ = f.Close()

	out, _ := os.ReadFile(path)
	return string(out), runErr
}

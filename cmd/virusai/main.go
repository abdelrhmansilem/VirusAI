// Command virusai runs the VirusAI engine: the dual PostgreSQL graph stores,
// the event-driven exploration engine, the traffic recorder and the JSON HTTP
// API consumed by the web UI and the desktop shell.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/abdelrhmansilem/virusai/agent"
	"github.com/abdelrhmansilem/virusai/config"
	"github.com/abdelrhmansilem/virusai/pgkit"
	"github.com/abdelrhmansilem/virusai/server"
)

// version is the build version, injected at release time via
// -ldflags "-X main.version=<tag>". Defaults to "dev" for local builds.
var version = "dev"

// printBanner writes the startup banner + version/runtime info to stdout.
func printBanner(addr string) {
	fmt.Print("  VirusAI  ·  offensive security workspace\n\n")
	fmt.Printf("  version %s  ·  %s/%s  ·  %s  ·  listening on %s\n\n",
		version, runtime.GOOS, runtime.GOARCH, runtime.Version(), addr)
}

// main maps run's result onto the process exit code. The body lives in a
// function that can *return* rather than os.Exit, so its own defers still run.
func main() {
	// `virusai scan` is the headless entry point (specs/022-headless-ci): one run,
	// no server, an exit code a pipeline can read. Everything else is the engine.
	if len(os.Args) > 1 && os.Args[1] == "scan" {
		os.Exit(scanCommand(os.Args[2:], os.Stdout, os.Stderr))
	}
	// `virusai staged-probes` is the operator's path to the mutating requests a
	// run staged instead of sending (024 T051b). Not an agent tool: a run that
	// could release its own staged request would be staging nothing.
	if len(os.Args) > 1 && os.Args[1] == "staged-probes" {
		os.Exit(stagedProbesCommand(os.Args[2:], os.Stdout, os.Stderr))
	}
	// `virusai exact-endpoints` is the operator's path to an engagement's
	// exact-endpoint scope profile (024 T050). It is deliberately not a tool the
	// agent can call: a run must not be able to widen the scope it is held to.
	if len(os.Args) > 1 && os.Args[1] == "exact-endpoints" {
		os.Exit(exactEndpointsCommand(os.Args[2:], os.Stdout, os.Stderr))
	}
	// `virusai hunting-mode` narrows an engagement to cached evidence (024 T052).
	// Not an agent tool: a run that could choose its own mode would be choosing
	// which evidence it is judged on.
	if len(os.Args) > 1 && os.Args[1] == "hunting-mode" {
		os.Exit(huntingModeCommand(os.Args[2:], os.Stdout, os.Stderr))
	}
	// `virusai budgets` is the operator's path to the execution budgets (024 T060).
	if len(os.Args) > 1 && os.Args[1] == "budgets" {
		os.Exit(budgetsCommand(os.Args[2:], os.Stdout, os.Stderr))
	}
	os.Exit(run())
}

func run() int {
	var (
		addr     = flag.String("addr", "127.0.0.1:8790", "HTTP listen address")
		dataDir  = flag.String("data", config.DataDir(), "runtime data directory: traffic index, task files, transcripts, embedded PostgreSQL cluster (default: the per-user directory; data/ next to the executable with --portable)")
		proxy    = flag.String("proxy", "127.0.0.1:8791", "traffic recording proxy address (empty to disable)")
		pgMode   = flag.String("pg", "auto", "database source: auto (start the bundled PostgreSQL cluster when no DSN is configured) | external (use VIRUSAI_PG_DSN or config.json)")
		pgPort   = flag.Int("pg-port", 8792, "loopback port for the embedded PostgreSQL cluster")
		pgHome   = flag.String("pg-home", "", "PostgreSQL installation directory (default: pgsql/ next to the executable, then VIRUSAI_PG_HOME, then PATH)")
		portable = flag.Bool("portable", config.Portable(), "keep the store AND its keys beside the executable (a portable store travels with its key: a copied or lost stick is a readable store). Default: per-user directory")
	)
	flag.Parse()
	if *portable {
		os.Setenv("VIRUSAI_PORTABLE", "1")
	}

	// hand the build version to the server package so GET /api/health can report it
	// to the frontend top bar.
	server.BuildVersion = version

	printBanner(*addr)

	// capture backend logs into the in-memory sink (still to stderr) so the /logs
	// page can show a live log stream. Do this first, to catch startup logs too.
	server.StartLogCapture()

	// surface which config file the binary reads (absolute, so `go run`'s relative
	// "config.json" — resolved against the CWD — is unambiguous).
	cfgPath := config.Path()
	if abs, e := filepath.Abs(cfgPath); e == nil {
		cfgPath = abs
	}
	if _, e := os.Stat(cfgPath); e == nil {
		log.Printf("[config] config file: %s", cfgPath)
	} else {
		log.Printf("[config] config file: %s (not found — falling back to VIRUSAI_PG_DSN or the embedded cluster)", cfgPath)
	}

	// dbSource is the source this process actually chose, handed to the manager so
	// it does not re-derive it from an environment it just mutated itself.
	var dbSource string

	// A store that used to live beside the executable must not be silently
	// abandoned for a new empty one: that reads as data loss. Name the ways out.
	if legacy, conflict := config.LegacyDataConflict(); conflict {
		log.Printf("[data] an existing store was found beside the executable: %s", legacy)
		log.Printf("[data] this release keeps the store in: %s", *dataDir)
		log.Printf("[data] choose one: move it with the app stopped (`mv %q %q`), keep using it (`--data %q`), or keep data and keys beside the executable (`--portable`)", legacy, *dataDir, legacy)
		return 1
	}

	// Database: an explicit DSN always wins. Otherwise the engine brings its own
	// PostgreSQL, so a fresh machine needs no server, no Docker and no WSL.
	var cluster *pgkit.Cluster
	switch strings.ToLower(strings.TrimSpace(*pgMode)) {
	case "external", "off":
		if _, src, err := config.PostgresDSN(); err != nil {
			log.Printf("[db] external database required but not configured: %v", err)
			return 1
		} else {
			log.Printf("[db] database source: %s", src)
		}
	case "auto":
		if _, src, err := config.PostgresDSN(); err == nil {
			dbSource = src
			log.Printf("[db] database source: %s", src)
			break
		}
		c, err := pgkit.Start(context.Background(), pgkit.Config{
			Home:    *pgHome,
			DataDir: filepath.Join(*dataDir, "pg"),
			Port:    *pgPort,
		})
		if err != nil {
			log.Printf("[db] embedded PostgreSQL: %v", err)
			return 1
		}
		cluster = c
		defer func() {
			if err := cluster.Stop(); err != nil {
				log.Printf("[db] stop embedded cluster: %v", err)
			}
		}()
		os.Setenv("VIRUSAI_PG_DSN", cluster.DSN())
		how := "started"
		if cluster.Adopted() {
			how = "adopted (already running)"
		}
		dbSource = "embedded cluster"
		log.Printf("[db] database source: %s", dbSource)
		log.Printf("[db] embedded PostgreSQL %s on 127.0.0.1:%d (data=%s)", how, cluster.Port(), filepath.Join(*dataDir, "pg"))
	default:
		log.Printf("[db] unknown -pg value %q (want auto or external)", *pgMode)
		return 1
	}

	sigCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, shutdown := shutdownContext(sigCtx)
	defer shutdown(agent.AbortShutdown)

	mgr, err := server.NewManager(*dataDir, *proxy, server.WithDatabaseSource(dbSource))
	if err != nil {
		log.Fatalf("open stores: %v", err)
	}
	defer mgr.Close()

	skillDir, err := config.SkillDir()
	if err != nil {
		log.Printf("[config] %v", err)
		return 1
	}
	if abs, err := filepath.Abs(skillDir); err == nil {
		skillDir = abs
	}
	log.Printf("[config] skill directory: %s", skillDir)
	// JWT signing key directory (also holds secret.key, see server.NewManager).
	keyDir := config.KeyDir()
	log.Printf("[config] JWT key directory: %s", keyDir)
	// Proxies whose X-Forwarded-For the login rate limit reads; empty trusts none.
	trusted, err := server.ParseTrustedProxies(os.Getenv("VIRUSAI_TRUSTED_PROXIES"))
	if err != nil {
		log.Printf("[config] VIRUSAI_TRUSTED_PROXIES: %v", err)
		return 1
	}
	if len(trusted) > 0 {
		log.Printf("[config] trusted proxies: %v", trusted)
	}
	srv := server.New(ctx, mgr, skillDir, *dataDir, keyDir, server.WithSecretScrub(), server.WithTrustedProxies(trusted))

	// Phase 014 T-04: per-run desktop bridge token. 32 crypto-random bytes,
	// shared with the Electron main process only through a 0600 file. It is
	// never logged and never placed in an activity row or an error message.
	bridgeToken, err := server.MintBridgeToken()
	if err != nil {
		log.Fatalf("[bridge] mint run token: %v", err)
	}
	bridgePath := filepath.Join(*dataDir, "bridge.json")
	if err := server.WriteBridgeTokenFile(bridgePath, bridgeToken); err != nil {
		log.Fatalf("[bridge] write token file: %v", err)
	}
	defer func() {
		if err := server.RemoveBridgeTokenFile(bridgePath); err != nil {
			log.Printf("[bridge] remove token file: %v", err)
		}
	}()
	srv.SetBridgeToken(bridgeToken)

	httpSrv := &http.Server{
		Addr:              *addr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Printf("VirusAI %s engine listening on %s (data=%s, workers=%d)", version, *addr, *dataDir, mgr.Workers())
		if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("serve: %v", err)
		}
	}()

	// Wait for a stop signal.
	<-ctx.Done()

	log.Println("shutting down...")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = httpSrv.Shutdown(shutdownCtx)
	return 0
}

// shutdownContext deliberately does not derive from signalCtx. If it did, the
// parent's plain context.Canceled could win the race before AbortShutdown was
// attached to the child, losing the diagnostic cause in every running Agent.
func shutdownContext(signalCtx context.Context) (context.Context, context.CancelCauseFunc) {
	ctx, shutdown := context.WithCancelCause(context.Background())
	go func() {
		select {
		case <-signalCtx.Done():
			shutdown(agent.AbortShutdown)
		case <-ctx.Done():
		}
	}()
	return ctx, shutdown
}

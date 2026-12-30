package main

// The scan subcommand's flag surface (specs/022-headless-ci FR-001).
//
// `virusai scan` is the one-shot entry point a pipeline calls. This file owns
// what the command accepts and what it refuses before anything starts; the run
// itself is internal/headless's job.
//
// The flag set is closed on purpose. FR-007 says no flag may disable scope,
// review or proof checks, and the cheapest way to keep that promise is for there
// to be no such flag to add later: an unknown flag is an error, and a test pins
// that a bypass-shaped one is unknown rather than quietly accepted.

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/abdelrhmansilem/virusai/config"
	"github.com/abdelrhmansilem/virusai/internal/headless"
)

// scanOptions is what the command was asked to do.
type scanOptions struct {
	ScopePath    string
	ProfileID    int64
	BudgetTokens int64
	BudgetTurns  int64
	Timeout      time.Duration
	RunDir       string
	DataDir      string
	Mode         string
	PGMode       string
	PGPort       int
	PGHome       string
	JSON         bool
	// JSONSet records whether --json was given, so the default can follow the
	// terminal without overriding an explicit choice.
	JSONSet bool
}

// scanModes are the scan modes the engine knows (agent.ScanMode). The list is
// repeated here only to validate the flag before the engine exists; the engine
// still decides what a mode does.
var scanModes = map[string]bool{"quick": true, "standard": true, "deep": true, "diff": true}

// parseScanFlags parses the scan command's arguments.
//
// It returns the flag set's own errors unchanged, so an unknown flag names itself
// in the message and a malformed value says what it wanted. Nothing here reads a
// default that would let a run start unbounded: the budget and timeout have no
// defaults, and headless.Preflight refuses the zero values.
func parseScanFlags(args []string, stderr io.Writer) (scanOptions, error) {
	var opts scanOptions
	fs := flag.NewFlagSet("scan", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.StringVar(&opts.ScopePath, "scope", "", "scope file: YAML or JSON with targets, in-scope roots and exclusions (required)")
	fs.Int64Var(&opts.ProfileID, "profile", 0, "LLM profile id to run the hunt on (required)")
	fs.Int64Var(&opts.BudgetTokens, "budget-tokens", 0, "maximum tokens this run may spend (required)")
	fs.Int64Var(&opts.BudgetTurns, "budget-turns", 0, "maximum model turns this run may spend (required)")
	fs.DurationVar(&opts.Timeout, "timeout", 0, "wall-clock limit for the run, e.g. 30m (required)")
	fs.StringVar(&opts.RunDir, "run-dir", "", "directory for the run's artifacts (required)")
	fs.StringVar(&opts.DataDir, "data", "", "runtime data directory (default: the engine's own)")
	fs.StringVar(&opts.Mode, "mode", "standard", "scan mode: quick | standard | deep | diff")
	fs.StringVar(&opts.PGMode, "pg", "auto", "database source: auto | external (as the server's -pg)")
	fs.IntVar(&opts.PGPort, "pg-port", 8792, "loopback port for the embedded PostgreSQL cluster")
	fs.StringVar(&opts.PGHome, "pg-home", "", "PostgreSQL installation directory (as the server's -pg-home)")
	fs.BoolVar(&opts.JSON, "json", false, "write JSON lines to stdout (default: on when stdout is not a terminal)")

	if err := fs.Parse(args); err != nil {
		return opts, err
	}
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "json" {
			opts.JSONSet = true
		}
	})
	if rest := fs.Args(); len(rest) > 0 {
		return opts, fmt.Errorf("scan takes no positional arguments, got %q", rest[0])
	}
	if opts.DataDir == "" {
		opts.DataDir = config.BaseDir() + "/data"
	}
	if !scanModes[opts.Mode] {
		return opts, fmt.Errorf("unknown scan mode %q (want quick, standard, deep or diff)", opts.Mode)
	}
	return opts, nil
}

// scanExitCode maps a scan command's error to the code the process exits with.
// A scope refusal keeps its own code (4); everything else that stops the run
// before it finishes is 1, because there is no verdict to report.
func scanExitCode(err error) int {
	var refusal *headless.Refusal
	if errors.As(err, &refusal) {
		return headless.ExitNoScope
	}
	return headless.ExitNotFinished
}

// isTerminal reports whether w is a character device, which is how a run decides
// between JSON lines and the human summary without a flag to remember.
func isTerminal(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	st, err := f.Stat()
	if err != nil {
		return false
	}
	return st.Mode()&os.ModeCharDevice != 0
}

package main

// 024 T052: the operator's path to an engagement's hunting mode.
//
// Switching an engagement into misconfig mode narrows what it may do - no
// outbound request at all - so it is the operator's decision, like the scope
// profile and the staged probes. No agent tool sets it: a run that could put
// itself in cached mode would be choosing its own evidence.

import (
	"context"
	"flag"
	"fmt"
	"io"

	"github.com/abdelrhmansilem/virusai/config"
	"github.com/abdelrhmansilem/virusai/db"
)

// huntingModeCommand reads or sets one engagement's hunting mode.
//
//	virusai hunting-mode -task 7
//	virusai hunting-mode -task 7 -set misconfig_cached
//	virusai hunting-mode -task 7 -set live
func huntingModeCommand(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("hunting-mode", flag.ContinueOnError)
	fs.SetOutput(stderr)
	taskID := fs.Int64("task", 0, "engagement (task) id")
	set := fs.String("set", "", "set the mode: live or misconfig_cached")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *taskID <= 0 {
		fmt.Fprintln(stderr, "virusai hunting-mode: -task is required")
		return 2
	}

	dsn, source, err := config.PostgresDSN()
	if err != nil {
		fmt.Fprintf(stderr, "virusai hunting-mode: no database configured (%v)\n", err)
		return 1
	}
	fmt.Fprintf(stderr, "virusai hunting-mode: database source: %s\n", source)
	d, err := db.Open(dsn)
	if err != nil {
		fmt.Fprintf(stderr, "virusai hunting-mode: %v\n", err)
		return 1
	}
	defer d.Close()
	ctx := context.Background()

	if *set != "" {
		if err := d.SetHuntingMode(ctx, *taskID, *set); err != nil {
			fmt.Fprintf(stderr, "virusai hunting-mode: %v\n", err)
			return 1
		}
	}
	mode, err := d.HuntingMode(ctx, *taskID)
	if err != nil {
		fmt.Fprintf(stderr, "virusai hunting-mode: %v\n", err)
		return 1
	}
	cached, err := d.CachedEvidenceCount(ctx, *taskID)
	if err != nil {
		fmt.Fprintf(stderr, "virusai hunting-mode: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "task %d: mode %s, %d cached evidence item(s)\n", *taskID, mode, cached)
	return 0
}

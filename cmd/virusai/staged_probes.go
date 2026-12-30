package main

// 024 T051b: the operator's path to staged probes.
//
// A staged probe is a mutating request the engine built and did not send. It is
// released here and nowhere else: if the run could release its own staged
// request, staging would be a delay rather than a decision, and the point of
// staging is that a person decides.

import (
	"context"
	"flag"
	"fmt"
	"io"

	"github.com/abdelrhmansilem/virusai/config"
	"github.com/abdelrhmansilem/virusai/db"
)

// stagedProbesCommand lists, releases or discards the staged requests of one
// engagement.
//
//	virusai staged-probes -task 7
//	virusai staged-probes -task 7 -release 12 -by "abdelrhman"
//	virusai staged-probes -task 7 -discard 12 -by "abdelrhman"
func stagedProbesCommand(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("staged-probes", flag.ContinueOnError)
	fs.SetOutput(stderr)
	taskID := fs.Int64("task", 0, "engagement (task) id")
	release := fs.Int64("release", 0, "release this staged probe id")
	discard := fs.Int64("discard", 0, "discard this staged probe id")
	by := fs.String("by", "", "who is deciding (required with -release and -discard)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *taskID <= 0 {
		fmt.Fprintln(stderr, "virusai staged-probes: -task is required")
		return 2
	}
	if *release > 0 && *discard > 0 {
		fmt.Fprintln(stderr, "virusai staged-probes: -release and -discard are different decisions; give one")
		return 2
	}
	if (*release > 0 || *discard > 0) && *by == "" {
		fmt.Fprintln(stderr, "virusai staged-probes: -by is required; a release with no name is a decision nobody made")
		return 2
	}

	dsn, source, err := config.PostgresDSN()
	if err != nil {
		fmt.Fprintf(stderr, "virusai staged-probes: no database configured (%v)\n", err)
		return 1
	}
	fmt.Fprintf(stderr, "virusai staged-probes: database source: %s\n", source)
	d, err := db.Open(dsn)
	if err != nil {
		fmt.Fprintf(stderr, "virusai staged-probes: %v\n", err)
		return 1
	}
	defer d.Close()
	ctx := context.Background()

	switch {
	case *release > 0:
		if err := d.ReleaseStagedProbe(ctx, *release, *by); err != nil {
			fmt.Fprintf(stderr, "virusai staged-probes: %v\n", err)
			return 1
		}
		fmt.Fprintf(stdout, "staged probe %d released by %s; it runs once, on the next matching request\n", *release, *by)
	case *discard > 0:
		if err := d.DiscardStagedProbe(ctx, *discard, *by); err != nil {
			fmt.Fprintf(stderr, "virusai staged-probes: %v\n", err)
			return 1
		}
		fmt.Fprintf(stdout, "staged probe %d discarded by %s\n", *discard, *by)
	default:
		probes, err := d.ListStagedProbes(ctx, *taskID)
		if err != nil {
			fmt.Fprintf(stderr, "virusai staged-probes: %v\n", err)
			return 1
		}
		if len(probes) == 0 {
			fmt.Fprintf(stdout, "task %d: no staged probes\n", *taskID)
			return 0
		}
		for _, p := range probes {
			fmt.Fprintf(stdout, "%d\t%s\t%s\t%s\t%s\texpires %s\n",
				p.ID, p.Status, p.Method, p.URL, p.Reason, p.ExpiresAt.UTC().Format("2006-01-02T15:04:05Z"))
		}
	}
	return 0
}

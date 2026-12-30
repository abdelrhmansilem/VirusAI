package main

// 024 T060: the operator's path to the execution budgets.
//
// The budgets decide how hard a run may lean on a target: how many requests in
// flight per host and overall, how many targets a batch may touch, how long one
// target gets and how long the batch may keep starting work. They are the
// operator's numbers, so they are set here and not by the run they constrain.

import (
	"context"
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/abdelrhmansilem/virusai/config"
	"github.com/abdelrhmansilem/virusai/db"
)

// budgetsCommand prints or writes the execution budgets.
//
//	virusai budgets
//	virusai budgets -set global_parallel=4 -set batch_window_seconds=120
func budgetsCommand(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("budgets", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var sets stringList
	fs.Var(&sets, "set", "key=value, repeatable: per_host_parallel, global_parallel, per_host_rate_per_second, recon_batch_targets, strict_per_target_seconds, batch_window_seconds")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	dsn, source, err := config.PostgresDSN()
	if err != nil {
		fmt.Fprintf(stderr, "virusai budgets: no database configured (%v)\n", err)
		return 1
	}
	fmt.Fprintf(stderr, "virusai budgets: database source: %s\n", source)
	d, err := db.Open(dsn)
	if err != nil {
		fmt.Fprintf(stderr, "virusai budgets: %v\n", err)
		return 1
	}
	defer d.Close()
	ctx := context.Background()

	if len(sets) > 0 {
		b, err := d.Budgets(ctx)
		if err != nil {
			fmt.Fprintf(stderr, "virusai budgets: %v\n", err)
			return 1
		}
		for _, pair := range sets {
			key, value, ok := strings.Cut(pair, "=")
			if !ok {
				fmt.Fprintf(stderr, "virusai budgets: %q is not key=value\n", pair)
				return 2
			}
			if err := db.ParseBudgetValue(strings.TrimSpace(key), strings.TrimSpace(value), &b); err != nil {
				fmt.Fprintf(stderr, "virusai budgets: %v\n", err)
				return 2
			}
		}
		if err := d.SetBudgets(ctx, b); err != nil {
			fmt.Fprintf(stderr, "virusai budgets: %v\n", err)
			return 1
		}
	}

	b, err := d.Budgets(ctx)
	if err != nil {
		fmt.Fprintf(stderr, "virusai budgets: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "per_host_parallel=%d\nglobal_parallel=%d\nper_host_rate_per_second=%d\nrecon_batch_targets=%d\nstrict_per_target_seconds=%d\nbatch_window_seconds=%d\n",
		b.PerHostParallel, b.GlobalParallel, b.PerHostRate, b.ReconBatchTargets, b.StrictPerTargetSeconds, b.BatchWindowSeconds)
	return 0
}

// stringList collects a repeated flag.
type stringList []string

func (s *stringList) String() string { return strings.Join(*s, ",") }

func (s *stringList) Set(v string) error {
	*s = append(*s, v)
	return nil
}

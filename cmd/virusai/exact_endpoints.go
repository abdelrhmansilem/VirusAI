package main

// 024 T050 follow-up: the operator's path to an engagement's exact-endpoint
// profile.
//
// The profile is a narrowing of what an engagement may reach. If the agent could
// write it, the agent could widen its own scope: the gate would still be honest,
// and the scope it enforces would be whatever the run decided it should be. So
// this is a command the operator runs, not a tool the model calls, and no agent
// tool writes this table.

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/abdelrhmansilem/virusai/config"
	"github.com/abdelrhmansilem/virusai/db"
	"github.com/abdelrhmansilem/virusai/intercept"
)

// exactEndpointsCommand reads or writes one engagement's exact-endpoint profile.
//
//	virusai exact-endpoints -task 7 -list
//	virusai exact-endpoints -task 7 -set rules.txt
//	virusai exact-endpoints -task 7 -clear
func exactEndpointsCommand(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("exact-endpoints", flag.ContinueOnError)
	fs.SetOutput(stderr)
	taskID := fs.Int64("task", 0, "engagement (task) id whose profile to read or write")
	fs.Bool("list", false, "print the profile and exit (the default when neither -set nor -clear is given)")
	setPath := fs.String("set", "", "file of rules, one per line; replaces the profile")
	clear := fs.Bool("clear", false, "remove the profile, turning the engagement back into a host-level one")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *taskID <= 0 {
		fmt.Fprintln(stderr, "virusai exact-endpoints: -task is required")
		return 2
	}
	if *setPath != "" && *clear {
		fmt.Fprintln(stderr, "virusai exact-endpoints: -set and -clear are different intentions; give one")
		return 2
	}

	var rules []string
	if *setPath != "" {
		loaded, err := loadRuleFile(*setPath)
		if err != nil {
			fmt.Fprintf(stderr, "virusai exact-endpoints: %v\n", err)
			return 1
		}
		rules = loaded
	}

	dsn, source, err := config.PostgresDSN()
	if err != nil {
		fmt.Fprintf(stderr, "virusai exact-endpoints: no database configured (%v)\n", err)
		return 1
	}
	fmt.Fprintf(stderr, "virusai exact-endpoints: database source: %s\n", source)
	d, err := db.Open(dsn)
	if err != nil {
		fmt.Fprintf(stderr, "virusai exact-endpoints: %v\n", err)
		return 1
	}
	defer d.Close()
	ctx := context.Background()

	switch {
	case *clear:
		if err := d.SetExactEndpoints(ctx, *taskID, nil); err != nil {
			fmt.Fprintf(stderr, "virusai exact-endpoints: %v\n", err)
			return 1
		}
		fmt.Fprintf(stdout, "task %d: exact-endpoint profile removed\n", *taskID)
	case *setPath != "":
		if err := d.SetExactEndpoints(ctx, *taskID, rules); err != nil {
			fmt.Fprintf(stderr, "virusai exact-endpoints: %v\n", err)
			return 1
		}
		fmt.Fprintf(stdout, "task %d: %d exact-endpoint rule(s) stored\n", *taskID, len(rules))
	default:
		stored, err := d.ExactEndpoints(ctx, *taskID)
		if err != nil {
			fmt.Fprintf(stderr, "virusai exact-endpoints: %v\n", err)
			return 1
		}
		if len(stored) == 0 {
			fmt.Fprintf(stdout, "task %d: no exact-endpoint profile (the engagement is host-level)\n", *taskID)
			return 0
		}
		for i, rule := range stored {
			fmt.Fprintf(stdout, "%d\t%s\n", i+1, rule)
		}
	}
	return 0
}

// loadRuleFile reads a profile file and validates it before anything is written.
// A file that does not load is refused whole, exactly as the gate refuses it at
// run time: storing a profile the gate would then reject would leave the
// engagement with no usable scope and no obvious reason why.
func loadRuleFile(path string) ([]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var rules []string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		rules = append(rules, line)
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	if len(rules) == 0 {
		return nil, fmt.Errorf("%s holds no rules; use -clear to remove a profile", path)
	}
	if _, err := intercept.ParseExactScope(rules); err != nil {
		return nil, fmt.Errorf("%s does not load: %w", path, err)
	}
	return rules, nil
}

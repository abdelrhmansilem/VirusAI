package main

// Wiring for `virusai scan` (specs/022-headless-ci FR-001, FR-006).
//
// This is the only place a headless run meets the engine: it brings up the same
// database, manager and server the desktop shell does, declares the scope file as
// a company scope so the engine's own gate enforces it, creates one task, and
// hands it to internal/headless to start and wait for. There is no hunt loop
// here, and there is nothing here that could widen the scope it was given.

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/abdelrhmansilem/virusai/config"
	"github.com/abdelrhmansilem/virusai/db"
	"github.com/abdelrhmansilem/virusai/internal/headless"
	"github.com/abdelrhmansilem/virusai/pgkit"
	"github.com/abdelrhmansilem/virusai/server"
)

// scanCommand runs one headless scan and returns the process exit code.
func scanCommand(args []string, stdout, stderr io.Writer) int {
	opts, err := parseScanFlags(args, stderr)
	if err != nil {
		fmt.Fprintf(stderr, "virusai scan: %v\n", err)
		return headless.ExitNotFinished
	}

	if !opts.JSONSet {
		opts.JSON = !isTerminal(stdout)
	}

	// Scope first, before the database is touched: a run that was given no usable
	// declaration should not pay for a cluster start to find that out.
	scope, err := headless.LoadScopeFile(opts.ScopePath)
	if err != nil {
		fmt.Fprintf(stderr, "virusai scan: %v\n", err)
		return scanExitCode(err)
	}

	// The engine's budget is process-wide (agent.BudgetsFromEnv), so the flags
	// become the environment before anything reads them. Preflight has already
	// refused a zero, so this never sets an unlimited run.
	os.Setenv("VIRUSAI_TASK_BUDGET_TOKENS", strconv.FormatInt(opts.BudgetTokens, 10))
	os.Setenv("VIRUSAI_TASK_BUDGET_TURNS", strconv.FormatInt(opts.BudgetTurns, 10))

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, shutdown := shutdownContext(ctx)
	defer shutdown(nil)

	cluster, err := startDatabase(opts, stderr)
	if err != nil {
		fmt.Fprintf(stderr, "virusai scan: %v\n", err)
		return headless.ExitNotFinished
	}
	if cluster != nil {
		defer func() {
			if err := cluster.Stop(); err != nil {
				fmt.Fprintf(stderr, "virusai scan: stop embedded cluster: %v\n", err)
			}
		}()
	}

	mgr, err := server.NewManager(opts.DataDir, "")
	if err != nil {
		fmt.Fprintf(stderr, "virusai scan: open stores: %v\n", err)
		return headless.ExitNotFinished
	}
	defer mgr.Close()

	profile, err := mgr.PG().ProfileByID(opts.ProfileID)
	if err != nil {
		fmt.Fprintf(stderr, "virusai scan: profile %d: %v\n", opts.ProfileID, err)
		return headless.ExitNotFinished
	}
	if profile == nil {
		fmt.Fprintf(stderr, "virusai scan: profile %d does not exist\n", opts.ProfileID)
		return headless.ExitNotFinished
	}
	pre := headless.Preflight{
		Profile:      profile,
		BudgetTokens: opts.BudgetTokens,
		BudgetTurns:  opts.BudgetTurns,
		Timeout:      opts.Timeout,
	}
	if err := pre.Check(); err != nil {
		fmt.Fprintf(stderr, "virusai scan: %v\n", err)
		return headless.ExitNotFinished
	}

	// The scope file becomes a company scope, so the engine's own target gate
	// enforces exactly the declaration the operator wrote. A second, headless-only
	// notion of scope would be the bypass FR-007 forbids.
	companyID, err := declareScope(mgr.PG(), scope)
	if err != nil {
		fmt.Fprintf(stderr, "virusai scan: declare scope: %v\n", err)
		return headless.ExitNotFinished
	}

	// The server is built before the task exists, on purpose. server.New resumes
	// every non-terminal task it finds, which for a task created a moment earlier
	// means the planner loop starts before the task has a goal - it then finds an
	// empty frontier and settles the run as finished without ever calling a model.
	// Creating the task after the server means the only thing that starts it is
	// StartTaskRun, which decomposes the goal first.
	skillDir, err := config.SkillDir()
	if err != nil {
		fmt.Fprintf(stderr, "virusai scan: %v\n", err)
		return headless.ExitNotFinished
	}
	srv := server.New(ctx, mgr, skillDir, opts.DataDir, config.KeyDir())

	targets := make([]string, 0, len(scope.Targets))
	for _, t := range scope.Targets {
		targets = append(targets, t.Host)
	}
	task, err := mgr.CreateTaskWithOptions(
		fmt.Sprintf("headless scan of %s", strings.Join(targets, ", ")),
		fmt.Sprintf("Hunt %s in %s mode within the declared scope.", strings.Join(targets, ", "), opts.Mode),
		db.TaskCreateOptions{
			Name:           "headless " + time.Now().UTC().Format("2006-01-02T15:04:05Z"),
			CompanyIDs:     []int64{companyID},
			LLMProfileIDs:  []int64{opts.ProfileID},
			TimeoutSeconds: int(opts.Timeout.Seconds()),
		},
	)
	if err != nil {
		fmt.Fprintf(stderr, "virusai scan: create task: %v\n", err)
		return headless.ExitNotFinished
	}

	runID := task.ID
	out := &headless.Output{Lines: stdout, Summary: stderr, RunID: runID, JSON: opts.JSON}
	_ = out.Event("run_started", map[string]any{
		"task_id": runID, "mode": opts.Mode, "targets": targets,
		"profile": profile.Name, "budget_tokens": opts.BudgetTokens, "budget_turns": opts.BudgetTurns,
	})

	started := time.Now().UTC()
	runner := headless.Runner{
		Launch: func(t *server.Task) { srv.StartTaskRun(t) },
		Status: func(id string) (string, error) {
			n, err := strconv.ParseInt(id, 10, 64)
			if err != nil {
				return "", err
			}
			row, err := mgr.PG().GetTask(n)
			if err != nil {
				return "", err
			}
			return row.Status, nil
		},
	}
	runCtx, cancel := context.WithTimeout(ctx, opts.Timeout)
	defer cancel()
	result, runErr := runner.Run(runCtx, task)
	finished := time.Now().UTC()

	facts := headless.RunFacts{
		Status:       result.Status,
		Mode:         opts.Mode,
		Targets:      targets,
		Model:        profile.Model,
		Version:      version,
		StartedAt:    started,
		FinishedAt:   finished,
		BudgetTokens: opts.BudgetTokens,
		BudgetTurns:  opts.BudgetTurns,
		FinishReason: finishReason(result),
	}
	if result.TimedOut || result.Status == "" {
		// The CLI stopped waiting, or the task never settled. Either way the
		// artifacts must not claim the run reached a state it did not.
		facts.Status = "timeout"
	}

	// Artifacts are written whether or not the run finished: a partial run's
	// artifacts are what tells a reader how far it got.
	if findings, cov, tokens, err := collect(mgr, task); err != nil {
		fmt.Fprintf(stderr, "virusai scan: collect run facts: %v\n", err)
		return headless.ExitNotFinished
	} else {
		facts.Findings, facts.Coverage, facts.TokenUsage = findings, cov, tokens
	}
	written, err := headless.WriteRun(opts.RunDir, facts)
	if err != nil {
		fmt.Fprintf(stderr, "virusai scan: write artifacts: %v\n", err)
		return headless.ExitNotFinished
	}
	_ = out.Event("artifacts_written", map[string]any{"dir": opts.RunDir, "count": len(written)})

	outcome := outcomeFor(result, runErr, facts)
	code := outcome.Summarize(out)
	incomplete, reason := outcome.Incomplete()
	_ = out.Event("run_finished", map[string]any{
		"status": facts.Status, "findings": outcome.Findings, "exit_code": code,
		"incomplete": incomplete, "incomplete_reason": reason,
	})
	if runErr != nil {
		fmt.Fprintf(stderr, "virusai scan: %v\n", runErr)
	}
	return code
}

// declareScope writes the scope file into a company scope and returns its id.
func declareScope(pg *db.DB, scope *headless.Scope) (int64, error) {
	inputs := make([]db.ScopeInput, 0, len(scope.Roots))
	for _, r := range scope.Roots {
		inputs = append(inputs, db.ScopeInput{Value: r.Raw})
	}
	// Exclusions are carried as their own company scope rows with a reason, so the
	// engine's gate sees the same take-backs the file declares.
	for _, e := range scope.Excluded {
		inputs = append(inputs, db.ScopeInput{Value: e.Raw})
	}
	name := "headless " + time.Now().UTC().Format("20060102-150405")
	id, added, skipped, invalid, problems, err := pg.Companies().CreateCompanyWithScope(
		name, "", inputs, "declared by a headless scope file")
	if err != nil {
		return 0, err
	}
	if invalid > 0 || len(problems) > 0 {
		return 0, fmt.Errorf("%d scope entries were rejected: %v", invalid, problems)
	}
	_ = added
	_ = skipped
	return id, nil
}

// collect reads the run's findings, coverage ledger and token total.
func collect(mgr *server.Manager, task *server.Task) ([]*db.DBFinding, *db.CoverageLedger, int64, error) {
	pg := mgr.PG()
	findings, err := pg.ListFindingsForExport(db.FindingFilter{TaskID: task.ID}, nil)
	if err != nil {
		return nil, nil, 0, err
	}
	coverage, err := mgr.Assets().CoverageLedger(explorationID(task))
	if err != nil {
		return nil, nil, 0, err
	}
	totals, err := pg.TokenTotalsAll()
	if err != nil {
		return nil, nil, 0, err
	}
	u := totals[explorationID(task)]
	return findings, coverage, int64(u.InputTokens) + int64(u.OutputTokens), nil
}

func explorationID(task *server.Task) int64 { return task.ExpID }

// finishReason says why the run stopped, in the engine's own vocabulary where it
// has one: a budget stop is db.EndReasonBudget, which is what the exit code reads
// back.
func finishReason(result headless.Result) string {
	switch {
	case result.TimedOut:
		return "timeout"
	case result.Status == "done":
		return "goal met"
	case result.Status == "failed":
		return "error"
	case result.Status == "":
		return "timeout"
	}
	return result.Status
}

// startDatabase resolves the DSN or starts the bundled cluster, exactly as the
// server's -pg auto does. The returned cluster is nil when an external database
// was used.
func startDatabase(opts scanOptions, stderr io.Writer) (*pgkit.Cluster, error) {
	switch strings.ToLower(strings.TrimSpace(opts.PGMode)) {
	case "external", "off":
		if _, src, err := config.PostgresDSN(); err != nil {
			return nil, fmt.Errorf("external database required but not configured: %v", err)
		} else {
			fmt.Fprintf(stderr, "virusai scan: database source: %s\n", src)
		}
		return nil, nil
	case "auto":
		if _, src, err := config.PostgresDSN(); err == nil {
			fmt.Fprintf(stderr, "virusai scan: database source: %s\n", src)
			return nil, nil
		}
		cluster, err := pgkit.Start(context.Background(), pgkit.Config{
			Home:    opts.PGHome,
			DataDir: filepath.Join(opts.DataDir, "pg"),
			Port:    opts.PGPort,
		})
		if err != nil {
			return nil, fmt.Errorf("embedded PostgreSQL: %v", err)
		}
		os.Setenv("VIRUSAI_PG_DSN", cluster.DSN())
		fmt.Fprintf(stderr, "virusai scan: database source: embedded cluster on 127.0.0.1:%d\n", cluster.Port())
		return cluster, nil
	default:
		return nil, fmt.Errorf("unknown -pg value %q (want auto or external)", opts.PGMode)
	}
}

// outcomeFor turns a finished run into the answer the exit code is made of. It is
// separate from the wiring so the mapping can be tested without a database: a run
// that did not finish must never look like one that did, whatever the artifacts
// happen to contain.
func outcomeFor(result headless.Result, runErr error, facts headless.RunFacts) headless.Outcome {
	return headless.Outcome{
		Findings: headless.ValidatedFindings(facts.Findings),
		TimedOut: result.TimedOut,
		// A task that settled timeout did not finish either: the engine's own
		// deadline fired, or the budget could not afford another worker. Both mean
		// there is no verdict to trust, which is what exit 1 says.
		Failed:             runErr != nil || result.Status == "failed" || result.Status == "timeout",
		BudgetExhausted:    headless.BudgetStopped(facts.FinishReason),
		CoverageIncomplete: headless.CoverageIncomplete(facts.Coverage),
	}
}

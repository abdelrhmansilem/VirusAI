package server

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/abdelrhmansilem/virusai/db"
	"github.com/abdelrhmansilem/virusai/intercept"
)

// 024 T060: applying the persisted budgets changes what the engine actually runs
// with - the shared parallel limiter and the recon batch - not just what the
// settings row says.

func TestApplyBudgetsReachesTheLimiterAndTheBatch(t *testing.T) {
	defer applyBudgets(db.DefaultBudgetSettings())

	applyBudgets(db.BudgetSettings{
		PerHostParallel: 3, GlobalParallel: 6, ReconBatchTargets: 40, PerHostRate: 5,
		StrictPerTarget: 20 * time.Second, BatchWindow: 300 * time.Second,
	})

	if got := currentBudgets(); got.ReconBatchTargets != 40 || got.BatchWindow != 300*time.Second {
		t.Fatalf("the batch budget did not follow the settings: %+v", got)
	}
	batch := newBatchBudget(currentBudgets().ReconBatchTargets, currentBudgets().BatchWindow, currentBudgets().StrictPerTarget, nil)
	if batch.limit != 40 || batch.window != 300*time.Second || batch.perTarget != 20*time.Second {
		t.Fatalf("batch built from settings = %d targets, %s window, %s per target", batch.limit, batch.window, batch.perTarget)
	}

	// The pacer followed too: 5 req/s is a 200ms spacing.
	limits := intercept.DefaultParallelLimits()
	if got := limits.HostInterval(); got != 200*time.Millisecond {
		t.Fatalf("host interval = %s, want 200ms from 5 req/s", got)
	}

	// The shared limiter now allows three at one host, and refuses a fourth.
	var releases []func()
	for i := 0; i < 3; i++ {
		release, err := limits.Acquire(context.Background(), "one.example")
		if err != nil {
			t.Fatalf("acquire %d: %v", i, err)
		}
		releases = append(releases, release)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	if _, err := limits.Acquire(ctx, "one.example"); err == nil {
		t.Fatal("the fourth request at one host was admitted under a per-host cap of 3")
	}
	for _, r := range releases {
		r()
	}
	// After the restore, the default cap of one is back.
	applyBudgets(db.DefaultBudgetSettings())
	first, err := intercept.DefaultParallelLimits().Acquire(context.Background(), "two.example")
	if err != nil {
		t.Fatalf("acquire after restore: %v", err)
	}
	ctx2, cancel2 := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel2()
	if _, err := intercept.DefaultParallelLimits().Acquire(ctx2, "two.example"); err == nil {
		t.Fatal("the default per-host cap of 1 was not restored")
	}
	first()
}

// A process that never loaded settings runs on FR-009's numbers.
func TestDefaultBudgetsAreFR009(t *testing.T) {
	b := db.DefaultBudgetSettings()
	if b.PerHostParallel != 1 || b.GlobalParallel != 2 || b.ReconBatchTargets != 25 ||
		b.StrictPerTarget != 15*time.Second || b.BatchWindow != 240*time.Second {
		t.Fatalf("defaults = %+v", b)
	}
	if got := currentBudgets(); got.ReconBatchTargets < 1 {
		t.Fatalf("the engine starts with %+v", got)
	}
	if strings.Contains(strings.ToLower(""), "unused") {
		t.Fatal("unreachable")
	}
}

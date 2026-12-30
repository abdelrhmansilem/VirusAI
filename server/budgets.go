package server

// 024 T060 / FR-009: the persisted budgets, applied once at startup.
//
// The numbers live in db.BudgetSettings and are read from the settings table. This
// file is the one place the engine looks them up, so the parallel limiter and the
// recon batch cannot disagree about what was configured.

import (
	"log"
	"sync/atomic"

	"github.com/abdelrhmansilem/virusai/db"
	"github.com/abdelrhmansilem/virusai/intercept"
)

// runBudgets holds the budgets the engine runs with. It starts at FR-009's
// defaults, so a process that never loads settings behaves exactly as before.
var runBudgets atomic.Pointer[db.BudgetSettings]

func init() {
	b := db.DefaultBudgetSettings()
	runBudgets.Store(&b)
}

// currentBudgets is the budgets in force.
func currentBudgets() db.BudgetSettings { return *runBudgets.Load() }

// applyBudgets installs the budgets: the shared parallel limiter takes the two
// parallelism caps, and the recon batch reads the rest from currentBudgets.
func applyBudgets(b db.BudgetSettings) {
	intercept.SetDefaultParallelLimits(b.PerHostParallel, b.GlobalParallel)
	intercept.DefaultParallelLimits().WithHostRate(b.PerHostRate)
	runBudgets.Store(&b)
	log.Printf("[budgets] per-host parallel %d, global parallel %d, %d req/s per host, batch %d targets, %s per target, %s window",
		b.PerHostParallel, b.GlobalParallel, b.PerHostRate, b.ReconBatchTargets, b.StrictPerTarget, b.BatchWindow)
}

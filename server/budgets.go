package server

// 024 T060 / FR-009: the persisted budgets, applied once at startup.
//
// The numbers live in db.BudgetSettings and are read from the settings table. This
// file is the one place the engine looks them up, so the parallel limiter and the
// recon batch cannot disagree about what was configured.

import (
	"encoding/json"
	"log"
	"net/http"
	"sync/atomic"
	"time"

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

// getBudgets returns the budgets in force (024 T061, FR-009). The settings screen
// edits these numbers; the CLI and the screen read the same values.
func (s *Server) getBudgets(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, currentBudgets())
}

// putBudgets stores new budgets and applies them to the running engine, so a
// change takes effect without a restart. Omitted fields keep their current value;
// nonsense is refused with the reason the store gives, and nothing is applied.
func (s *Server) putBudgets(w http.ResponseWriter, r *http.Request) {
	var req struct {
		PerHostParallel        *int `json:"per_host_parallel"`
		GlobalParallel         *int `json:"global_parallel"`
		ReconBatchTargets      *int `json:"recon_batch_targets"`
		PerHostRate            *int `json:"per_host_rate_per_second"`
		StrictPerTargetSeconds *int `json:"strict_per_target_seconds"`
		BatchWindowSeconds     *int `json:"batch_window_seconds"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, 400, "invalid budgets: "+err.Error())
		return
	}
	next := currentBudgets()
	if req.PerHostParallel != nil {
		next.PerHostParallel = *req.PerHostParallel
	}
	if req.GlobalParallel != nil {
		next.GlobalParallel = *req.GlobalParallel
	}
	if req.ReconBatchTargets != nil {
		next.ReconBatchTargets = *req.ReconBatchTargets
	}
	if req.PerHostRate != nil {
		next.PerHostRate = *req.PerHostRate
	}
	if req.StrictPerTargetSeconds != nil {
		next.StrictPerTargetSeconds = *req.StrictPerTargetSeconds
		next.StrictPerTarget = time.Duration(*req.StrictPerTargetSeconds) * time.Second
	}
	if req.BatchWindowSeconds != nil {
		next.BatchWindowSeconds = *req.BatchWindowSeconds
		next.BatchWindow = time.Duration(*req.BatchWindowSeconds) * time.Second
	}
	if err := s.m.pg.SetBudgets(r.Context(), next); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	applyBudgets(next)
	writeJSON(w, 200, next)
}

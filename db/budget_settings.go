package db

// Phase 024 T060 / FR-009: the execution budgets as persisted settings.
//
// The five numbers were constants in two packages: the parallelism caps in
// intercept/parallel.go, the batch numbers next to them, and the batch budget in
// the server. This file is where they are stored and read, so an operator can
// change them without a build.
//
// Engine-global until project settings land (spec assumption: 015 lands before
// budgets are project-level). The defaults here are FR-009's numbers and they are
// the values the constants carry, so an install that never writes a setting
// behaves exactly as it did before this file existed.
//
// A value that is missing reads as the default. A value that is present but
// nonsense is refused at write time rather than read time: a budget of 0 for
// per-host parallelism would stop every request, and a run that silently stopped
// is worse than one that never started.

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"time"
)

// BudgetSettings are the tunable budgets of FR-009.
type BudgetSettings struct {
	PerHostParallel        int           `json:"per_host_parallel"`
	GlobalParallel         int           `json:"global_parallel"`
	ReconBatchTargets      int           `json:"recon_batch_targets"`
	PerHostRate            int           `json:"per_host_rate_per_second"`
	StrictPerTarget        time.Duration `json:"-"`
	StrictPerTargetSeconds int           `json:"strict_per_target_seconds"`
	BatchWindow            time.Duration `json:"-"`
	BatchWindowSeconds     int           `json:"batch_window_seconds"`
}

// DefaultBudgetSettings is FR-009: per-host 1, global 2, batch 25, 15s per target,
// 240s window.
func DefaultBudgetSettings() BudgetSettings {
	return BudgetSettings{
		PerHostParallel:        1,
		GlobalParallel:         2,
		ReconBatchTargets:      25,
		PerHostRate:            1,
		StrictPerTarget:        15 * time.Second,
		StrictPerTargetSeconds: 15,
		BatchWindow:            240 * time.Second,
		BatchWindowSeconds:     240,
	}
}

const budgetSettingsKey = "budgets.execution"

// Budgets reads the stored budgets, filling anything unset from the defaults.
func (d *DB) Budgets(ctx context.Context) (BudgetSettings, error) {
	out := DefaultBudgetSettings()
	raw, ok, err := d.GetSetting(budgetSettingsKey)
	if err != nil || !ok || raw == "" {
		return out, err
	}
	var stored struct {
		PerHostParallel        *int `json:"per_host_parallel"`
		GlobalParallel         *int `json:"global_parallel"`
		ReconBatchTargets      *int `json:"recon_batch_targets"`
		PerHostRate            *int `json:"per_host_rate_per_second"`
		StrictPerTargetSeconds *int `json:"strict_per_target_seconds"`
		BatchWindowSeconds     *int `json:"batch_window_seconds"`
	}
	if err := json.Unmarshal([]byte(raw), &stored); err != nil {
		return out, fmt.Errorf("budget settings: %w", err)
	}
	if stored.PerHostParallel != nil {
		out.PerHostParallel = *stored.PerHostParallel
	}
	if stored.GlobalParallel != nil {
		out.GlobalParallel = *stored.GlobalParallel
	}
	if stored.ReconBatchTargets != nil {
		out.ReconBatchTargets = *stored.ReconBatchTargets
	}
	if stored.PerHostRate != nil {
		out.PerHostRate = *stored.PerHostRate
	}
	if stored.StrictPerTargetSeconds != nil {
		out.StrictPerTarget = time.Duration(*stored.StrictPerTargetSeconds) * time.Second
		out.StrictPerTargetSeconds = *stored.StrictPerTargetSeconds
	}
	if stored.BatchWindowSeconds != nil {
		out.BatchWindow = time.Duration(*stored.BatchWindowSeconds) * time.Second
		out.BatchWindowSeconds = *stored.BatchWindowSeconds
	}
	return out, nil
}

// SetBudgets stores the budgets, refusing values that would stop a run or mean
// nothing.
func (d *DB) SetBudgets(ctx context.Context, s BudgetSettings) error {
	if s.PerHostParallel < 1 || s.GlobalParallel < 1 {
		return fmt.Errorf("budgets: parallelism must be at least 1 (per host %d, global %d)", s.PerHostParallel, s.GlobalParallel)
	}
	if s.PerHostRate < 0 {
		return fmt.Errorf("budgets: a per-host rate of %d per second is not a rate", s.PerHostRate)
	}
	if s.ReconBatchTargets < 1 {
		return fmt.Errorf("budgets: a batch of %d targets is not a batch", s.ReconBatchTargets)
	}
	if s.StrictPerTarget < time.Second || s.BatchWindow < time.Second {
		return fmt.Errorf("budgets: the per-target limit and the batch window must be at least one second")
	}
	payload, err := json.Marshal(map[string]int{
		"per_host_parallel":         s.PerHostParallel,
		"global_parallel":           s.GlobalParallel,
		"recon_batch_targets":       s.ReconBatchTargets,
		"per_host_rate_per_second":  s.PerHostRate,
		"strict_per_target_seconds": int(s.StrictPerTarget.Seconds()),
		"batch_window_seconds":      int(s.BatchWindow.Seconds()),
	})
	if err != nil {
		return fmt.Errorf("budgets: %w", err)
	}
	return d.SetSetting(budgetSettingsKey, string(payload))
}

// BudgetValue is one key=value pair as the CLI writes it.
func ParseBudgetValue(key, value string, s *BudgetSettings) error {
	n, err := strconv.Atoi(value)
	if err != nil {
		return fmt.Errorf("%s: %q is not a number", key, value)
	}
	switch key {
	case "per_host_parallel":
		s.PerHostParallel = n
	case "global_parallel":
		s.GlobalParallel = n
	case "recon_batch_targets":
		s.ReconBatchTargets = n
	case "per_host_rate_per_second":
		s.PerHostRate = n
	case "strict_per_target_seconds":
		s.StrictPerTarget = time.Duration(n) * time.Second
		s.StrictPerTargetSeconds = n
	case "batch_window_seconds":
		s.BatchWindow = time.Duration(n) * time.Second
		s.BatchWindowSeconds = n
	default:
		return fmt.Errorf("%s is not a budget; the keys are per_host_parallel, global_parallel, recon_batch_targets, per_host_rate_per_second, strict_per_target_seconds, batch_window_seconds", key)
	}
	return nil
}

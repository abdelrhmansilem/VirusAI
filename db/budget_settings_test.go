package db

import (
	"context"
	"testing"
	"time"
)

// 024 T060: the budgets persist, missing values read as FR-009's defaults, and a
// value that would stop a run is refused at write time.

func TestBudgetSettingsDefaultsAndRoundTrip(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		t.Skipf("postgres unavailable (%v) — skipping", err)
	}
	t.Cleanup(func() { d.Close() })
	ctx := context.Background()
	// Start from nothing stored.
	if err := d.SetSetting(budgetSettingsKey, ""); err != nil {
		t.Fatal(err)
	}

	got, err := d.Budgets(ctx)
	if err != nil {
		t.Fatalf("read defaults: %v", err)
	}
	want := DefaultBudgetSettings()
	if got.PerHostParallel != want.PerHostParallel || got.GlobalParallel != want.GlobalParallel ||
		got.ReconBatchTargets != want.ReconBatchTargets || got.StrictPerTarget != want.StrictPerTarget ||
		got.BatchWindow != want.BatchWindow {
		t.Fatalf("defaults = %+v, want %+v", got, want)
	}
	if got.PerHostParallel != 1 || got.GlobalParallel != 2 || got.ReconBatchTargets != 25 || got.PerHostRate != 1 ||
		got.StrictPerTarget != 15*time.Second || got.BatchWindow != 240*time.Second {
		t.Fatalf("defaults are not FR-009's numbers: %+v", got)
	}

	set := BudgetSettings{PerHostParallel: 3, GlobalParallel: 6, ReconBatchTargets: 40, PerHostRate: 4,
		StrictPerTarget: 20 * time.Second, BatchWindow: 300 * time.Second}
	if err := d.SetBudgets(ctx, set); err != nil {
		t.Fatalf("set: %v", err)
	}
	got, err = d.Budgets(ctx)
	if err != nil {
		t.Fatalf("read back: %v", err)
	}
	if got.PerHostParallel != 3 || got.GlobalParallel != 6 || got.ReconBatchTargets != 40 || got.PerHostRate != 4 ||
		got.StrictPerTarget != 20*time.Second || got.BatchWindow != 300*time.Second {
		t.Fatalf("round trip = %+v", got)
	}

	// A partial write keeps the other defaults.
	if err := d.SetSetting(budgetSettingsKey, `{"global_parallel":5}`); err != nil {
		t.Fatal(err)
	}
	got, _ = d.Budgets(ctx)
	if got.GlobalParallel != 5 || got.PerHostParallel != 1 || got.ReconBatchTargets != 25 {
		t.Fatalf("partial settings = %+v", got)
	}

	// Clean up so the next run starts from the defaults.
	if err := d.SetSetting(budgetSettingsKey, ""); err != nil {
		t.Fatal(err)
	}
}

func TestSetBudgetsRefusesNonsense(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		t.Skipf("postgres unavailable (%v) — skipping", err)
	}
	t.Cleanup(func() { d.Close() })
	ctx := context.Background()

	bad := []BudgetSettings{
		{PerHostParallel: 0, GlobalParallel: 2, ReconBatchTargets: 25, StrictPerTarget: time.Second, BatchWindow: time.Second},
		{PerHostParallel: 1, GlobalParallel: 0, ReconBatchTargets: 25, StrictPerTarget: time.Second, BatchWindow: time.Second},
		{PerHostParallel: 1, GlobalParallel: 2, ReconBatchTargets: 0, StrictPerTarget: time.Second, BatchWindow: time.Second},
		{PerHostParallel: 1, GlobalParallel: 2, ReconBatchTargets: 25, StrictPerTarget: 0, BatchWindow: time.Second},
		{PerHostParallel: 1, GlobalParallel: 2, ReconBatchTargets: 25, StrictPerTarget: time.Second, BatchWindow: 0},
	}
	for i, b := range bad {
		if err := d.SetBudgets(ctx, b); err == nil {
			t.Fatalf("case %d was accepted: %+v", i, b)
		}
	}
}

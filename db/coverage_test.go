package db

import (
	"fmt"
	"testing"
)

// SC-004: 3 assets x 4 classes must produce exactly 12 attributed cells;
// every row lands in exactly one state bucket of both its class and asset.
func TestCoverageSummaryExactTotals(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		t.Skipf("postgres unavailable: %v", err)
	}
	defer d.Close()
	task, err := d.CreateTask("coverage totals", "goal", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer d.DeleteTask(task.ID)
	defer d.Exec(`DELETE FROM coverage WHERE task_id=$1`, task.ID) //nolint:errcheck

	assets := []string{"a1.example", "a2.example", "a3.example"}
	classes := []string{"sqli", "ssrf", "xss", "rce"}
	if err := d.SeedCoverageMatrix(task.ID, assets, classes); err != nil {
		t.Fatal(err)
	}
	rows, err := d.ListCoverage(task.ID)
	if err != nil || len(rows) != len(assets)*len(classes) {
		t.Fatalf("seeded rows=%d err=%v, want %d", len(rows), err, len(assets)*len(classes))
	}

	i := 0
	for _, asset := range assets {
		for _, class := range classes {
			state, reason := CoverageUntested, ""
			switch {
			case i < 5:
				state = CoverageTested
			case i < 8:
				state = CoverageNotApplicable
			case i < 10:
				state, reason = CoverageBlocked, fmt.Sprintf("blocker-%d", i)
			}
			if err := d.UpsertCoverage(task.ID, asset, class, state, reason); err != nil {
				t.Fatal(err)
			}
			i++
		}
	}

	sum, err := d.CoverageSummary(task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if sum.Total != 12 || sum.Tested != 5 || sum.NotApplicable != 3 || sum.Blocked != 2 || sum.Untested != 2 {
		t.Fatalf("summary totals = %+v, want 12/5/3/2/2", sum)
	}
	if len(sum.ByClass) != len(classes) || len(sum.ByAsset) != len(assets) {
		t.Fatalf("buckets: classes=%d assets=%d", len(sum.ByClass), len(sum.ByAsset))
	}
	classTotal, assetTotal := 0, 0
	for _, c := range sum.ByClass {
		classTotal += c.Total
	}
	for _, a := range sum.ByAsset {
		assetTotal += a.Total
	}
	if classTotal != 12 || assetTotal != 12 {
		t.Fatalf("unattributed bucket: class total=%d asset total=%d, want 12/12", classTotal, assetTotal)
	}
}

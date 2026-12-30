package db

import (
	"context"
	"testing"
)

// 020b T004: the attempt is recorded and the value is not applied.
func TestModelScoreOverrideIsRecordedNotApplied(t *testing.T) {
	d := openTestPG(t)
	ctx := context.Background()
	fid, err := d.AddFinding(0, 0, "score-override-test", "test vulnerability", "high", "summary", "evidence", "worker", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = d.DeleteFinding(fid) })

	tx, err := d.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := recordScoreOverridesTx(ctx, tx, fid, []ScoreOverride{
		{Field: "cvss_score", Value: "9.8"},
		{Field: "cvss.vector", Value: "CVSS:3.1/AV:N/AC:L"},
		{Field: "", Value: "ignored: an empty field is not an attempt"},
	}, "worker-a"); err != nil {
		tx.Rollback()
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}

	rows, err := d.Query(`SELECT field, value, actor FROM finding_score_overrides WHERE finding_id=$1 ORDER BY id`, fid)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var fields []string
	for rows.Next() {
		var field, value, actor string
		if err := rows.Scan(&field, &value, &actor); err != nil {
			t.Fatal(err)
		}
		if actor != "worker-a" {
			t.Fatalf("actor = %q, want the reporting worker", actor)
		}
		fields = append(fields, field)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if len(fields) != 2 || fields[0] != "cvss_score" || fields[1] != "cvss.vector" {
		t.Fatalf("recorded fields = %v, want [cvss_score cvss.vector] (an empty field is skipped)", fields)
	}

	var score *float64
	var vector string
	if err := d.QueryRow(`SELECT cvss_score, cvss_vector FROM findings WHERE id=$1`, fid).Scan(&score, &vector); err != nil {
		t.Fatal(err)
	}
	if score != nil || vector != "" {
		t.Fatalf("the supplied score was applied: score=%v vector=%q (it must stay unscored until the engine computes it)", score, vector)
	}

	// The audit trail goes when the finding does: it is a record about that
	// finding, not a free-standing log.
	if _, err := d.DeleteFinding(fid); err != nil {
		t.Fatal(err)
	}
	var left int
	if err := d.QueryRow(`SELECT count(*) FROM finding_score_overrides WHERE finding_id=$1`, fid).Scan(&left); err != nil {
		t.Fatal(err)
	}
	if left != 0 {
		t.Fatalf("%d override rows survived the finding delete", left)
	}
}

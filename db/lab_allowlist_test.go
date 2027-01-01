package db

// 021 T007: the read the scan gate trusts. The interesting property is that it
// returns what is stored now - an operator's edit reaches the gate on the next
// call - and that an empty list is an answer, not an error.

import "testing"

func TestLabAllowlistEntries(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		t.Skipf("postgres unavailable (%v) - skipping", err)
	}
	t.Cleanup(func() { d.Close() })

	// The allowlist is global, so this test clears its own entries on the way in
	// and on the way out: a leftover row fails the next run, not this one.
	clear := func() {
		if _, err := d.Exec(`DELETE FROM external_scan_allowlist WHERE entry IN ('lab.example.test','10.20.0.0/16')`); err != nil {
			t.Fatalf("clearing the allowlist: %v", err)
		}
	}
	clear()
	t.Cleanup(clear)

	empty, err := d.LabAllowlistEntries()
	if err != nil {
		t.Fatalf("an empty allowlist returned an error: %v", err)
	}
	if len(empty) != 0 {
		t.Fatalf("an empty allowlist returned %v", empty)
	}

	for _, e := range []string{"lab.example.test", "10.20.0.0/16"} {
		if _, err := d.Exec(`INSERT INTO external_scan_allowlist (entry) VALUES ($1)`, e); err != nil {
			t.Fatalf("inserting %q: %v", e, err)
		}
	}

	got, err := d.LabAllowlistEntries()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0] != "lab.example.test" || got[1] != "10.20.0.0/16" {
		t.Fatalf("entries = %v, want the two stored ones in insertion order", got)
	}

	// A second call after an edit sees the edit: nothing is cached between calls.
	if _, err := d.Exec(`DELETE FROM external_scan_allowlist WHERE entry='lab.example.test'`); err != nil {
		t.Fatal(err)
	}
	got, err = d.LabAllowlistEntries()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0] != "10.20.0.0/16" {
		t.Fatalf("entries after the edit = %v, want only the CIDR", got)
	}
}

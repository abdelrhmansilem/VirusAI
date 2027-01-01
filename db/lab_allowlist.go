package db

// 021 T006/T007: the lab allowlist the lab-only policy reads. Parsing and
// matching live in server/strix_allowlist.go - what an entry means is policy,
// not storage - so this is only the read.

import "fmt"

// LabAllowlistEntries returns the stored entries in the order they were added.
// The whole list every time, deliberately: a cached allowlist is one an
// operator's edit does not reach. An empty slice is a valid, refusing answer.
func (d *DB) LabAllowlistEntries() ([]string, error) {
	rows, err := d.Query(`SELECT entry FROM external_scan_allowlist ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("reading the lab allowlist: %w", err)
	}
	defer rows.Close()
	var entries []string
	for rows.Next() {
		var entry string
		if err := rows.Scan(&entry); err != nil {
			return nil, fmt.Errorf("reading the lab allowlist: %w", err)
		}
		entries = append(entries, entry)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("reading the lab allowlist: %w", err)
	}
	return entries, nil
}

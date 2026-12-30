package server

import "testing"

// TestIsHiddenWorkspaceEntry is T032's rule as a table: the file tree must never
// show the engine's own runtime artifacts, whatever the casing the host reports,
// while ordinary project files - including names that merely look similar - stay
// visible. A false positive here hides a user's file; a false negative shows them
// a Postgres cluster.
func TestIsHiddenWorkspaceEntry(t *testing.T) {
	hidden := []string{
		"pg", "PG", "traffic", "Traffic", "bridge.json", "pg_ctl.log", "userdata", "keys",
		"engine.log", "_index", "_blobs", "_ca", "jwt.key", "secret.key", "JWT.KEY",
	}
	for _, name := range hidden {
		if !isHiddenWorkspaceEntry(name) {
			t.Errorf("%q must be hidden from the workspace listing", name)
		}
	}
	visible := []string{
		"src", "README.md", "keyboard.js", "keys.md", "traffic-analysis.md", "pg-notes.txt",
		"bridge.json.bak", "userdata-export.csv", "my.keyfile",
	}
	for _, name := range visible {
		if isHiddenWorkspaceEntry(name) {
			t.Errorf("%q is a user file and must stay visible", name)
		}
	}
}

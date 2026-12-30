package server

import "testing"

// TestWithDatabaseSourceOverridesTheResolver is T045's rule in isolation: the
// manager must report the source the caller chose, not one re-derived from an
// environment the caller mutated. For the embedded cluster the engine exports
// VIRUSAI_PG_DSN itself, so a re-read would name the environment variable for a
// cluster the engine started.
func TestWithDatabaseSourceOverridesTheResolver(t *testing.T) {
	var o managerOptions
	WithDatabaseSource("  embedded cluster  ")(&o)
	if o.databaseSource != "embedded cluster" {
		t.Fatalf("source = %q, want the trimmed value", o.databaseSource)
	}
	// An empty value keeps the resolver's own answer rather than blanking it.
	o = managerOptions{}
	WithDatabaseSource("   ")(&o)
	if o.databaseSource != "" {
		t.Fatalf("empty option = %q, want empty so the resolver's answer stands", o.databaseSource)
	}
}

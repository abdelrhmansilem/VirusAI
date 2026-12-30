package server

import (
	"testing"

	"github.com/abdelrhmansilem/virusai/db"
)

// 024 T033: the API hands a screen the tier and its words together, so no client
// writes its own label for a tier.
func TestFindingDTOCarriesTheTierLabel(t *testing.T) {
	d := findingFromDB(&db.DBFinding{ID: 7, VulnClass: "sqli", ValidationTier: db.TierReplayStable}, nil)
	if d.ValidationTier != db.TierReplayStable {
		t.Fatalf("validation_tier = %q", d.ValidationTier)
	}
	if d.TierLabel != "repeated signature, not semantic proof of impact" {
		t.Fatalf("tier_label = %q", d.TierLabel)
	}

	plain := findingFromDB(&db.DBFinding{ID: 8, VulnClass: "xss"}, nil)
	if plain.ValidationTier != "" || plain.TierLabel != "" {
		t.Fatalf("a finding with no tier carries one: %+v", plain)
	}
}

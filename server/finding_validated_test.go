package server

import (
	"context"
	"testing"

	"github.com/abdelrhmansilem/virusai/db"
)

// driveFindingToValidated walks a freshly registered finding through candidate,
// critique and validation, and returns the validation review id. FR-007 refuses
// a report on anything that is not validated, and the report body has to cite a
// validation review, so a test that wants to write a report starts here.
// Mirrors reportGuardFixture's setup; kept separate so the older fixtures can
// adopt it without changing their signatures.
func driveFindingToValidated(t *testing.T, s *Server, findingID int64) int64 {
	t.Helper()
	pg := s.m.pg
	ctx := context.Background()
	if err := pg.AttachFindingEvidence(ctx, findingID, "tool", "", "path", "poc/1", ""); err != nil {
		t.Fatal(err)
	}
	if ok, reason, err := pg.Transition(ctx, findingID, "tool", "recon", db.LifecycleCandidate, "setup", "[]"); err != nil || !ok {
		t.Fatalf("drive candidate: ok=%v reason=%q err=%v", ok, reason, err)
	}
	if _, err := pg.Exec(`INSERT INTO finding_reviews(finding_id,stage,verdict,reviewer,role,kill_conditions,gates,evidence)
VALUES ($1,'critique','survives','critic-1','validator','[{"condition":"x"}]','[]','[]')`, findingID); err != nil {
		t.Fatal(err)
	}
	if ok, reason, err := pg.Transition(ctx, findingID, "critic-1", "validator", db.LifecycleCritiqued, "setup", "[]"); err != nil || !ok {
		t.Fatalf("drive critiqued: ok=%v reason=%q err=%v", ok, reason, err)
	}
	var validationID int64
	if err := pg.QueryRow(`INSERT INTO finding_reviews(finding_id,stage,verdict,reviewer,role,kill_conditions,gates,evidence)
VALUES ($1,'validation','reproduced','validator-1','validator','[]','[{"name":"replay","result":"pass"},{"name":"impact","result":"pass"}]','[{"kind":"poc","ref":"poc/1"},{"kind":"replay","ref":"clean/1"}]') RETURNING id`, findingID).Scan(&validationID); err != nil {
		t.Fatal(err)
	}
	if ok, reason, err := pg.Transition(ctx, findingID, "validator-1", "validator", db.LifecycleValidated, "setup", "[]"); err != nil || !ok {
		t.Fatalf("drive validated: ok=%v reason=%q err=%v", ok, reason, err)
	}
	return validationID
}

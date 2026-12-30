package server

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/abdelrhmansilem/virusai/db"
)

// 024 T032: poc_verified is a canary claim, so the validation has to name the
// canary and the gateway fetch that reached it. The store decides whether the
// canary may stand behind the finding; this layer checks the claim is made.

func pocHarness(t *testing.T) (*db.DB, int64, func(string) (int, map[string]any)) {
	t.Helper()
	_, m, request := p4aHarness(t)
	pg := m.pg
	task, err := m.CreateTaskWithOptions("t032 poc", "goal", db.TaskCreateOptions{Role: "validator"})
	if err != nil {
		t.Fatal(err)
	}
	id := reviewFinding(t, pg, delegateTaskID(task.ID), "finder", db.LifecycleCandidate)
	post := func(body string) (int, map[string]any) {
		return request(http.MethodPost, fmt.Sprintf("/api/findings/%d/validate", id), body)
	}
	code, out := request(http.MethodPost, fmt.Sprintf("/api/findings/%d/critique", id),
		`{"kill_conditions":[{"condition":"the canary stops answering"}],"verdict":"survives"}`)
	if code != http.StatusOK {
		t.Fatalf("critique: code=%d out=%v", code, out)
	}
	return pg, id, post
}

// Without a canary id the claim is refused before anything is written.
func TestValidatePocNeedsACanaryID(t *testing.T) {
	pg, id, post := pocHarness(t)
	code, out := post(`{"gates":[{"name":"replay","result":"pass"},{"name":"impact","result":"pass"}],` +
		`"poc_artifact":"poc/9","replay_artifact":"clean/9","verdict":"reproduced","tier":"poc_verified",` +
		`"gateway_evidence":"gateway/9"}`)
	if code != http.StatusForbidden {
		t.Fatalf("want 403, got %d (%v)", code, out)
	}
	if reason, _ := out["error"].(string); !strings.Contains(reason, "canary_id") {
		t.Fatalf("refusal does not name canary_id: %v", out)
	}
	rows, err := pg.ListFindingReviews(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 {
		t.Fatalf("a refused claim wrote a review row: %+v", rows)
	}
}

// The gateway fetch is the second half of the claim: a canary id alone does not
// say how it was reached.
func TestValidatePocNeedsGatewayEvidence(t *testing.T) {
	pg, id, post := pocHarness(t)
	code, out := post(`{"gates":[{"name":"replay","result":"pass"},{"name":"impact","result":"pass"}],` +
		`"poc_artifact":"poc/10","replay_artifact":"clean/10","verdict":"reproduced","tier":"poc_verified",` +
		`"canary_id":1}`)
	if code != http.StatusForbidden {
		t.Fatalf("want 403, got %d (%v)", code, out)
	}
	if reason, _ := out["error"].(string); !strings.Contains(reason, "gateway_evidence") {
		t.Fatalf("refusal does not name gateway_evidence: %v", out)
	}
	if rows, _ := pg.ListFindingReviews(context.Background(), id); len(rows) != 1 {
		t.Fatalf("a refused claim wrote a review row: %+v", rows)
	}
}

// A live enrolled canary carries the claim, and the row records the fetch.
func TestValidatePocWithAnEnrolledCanary(t *testing.T) {
	pg, id, post := pocHarness(t)
	ctx := context.Background()
	t.Cleanup(func() { _, _ = pg.Exec(`DELETE FROM canaries WHERE host='poc-api.example.test'`) })
	if ok, reason, err := pg.SetTier(ctx, id, "finder", "recon", db.TierSpecialistValidated, "mine", "[]", true); err != nil || !ok {
		t.Fatalf("specialist_validated: %s %v", reason, err)
	}
	c, err := pg.EnrollCanary(ctx, db.CanaryEnroll{Host: "poc-api.example.test", Token: "poc-api-token-1", Actor: "subject=owner"})
	if err != nil {
		t.Fatal(err)
	}
	// T032c: the guard's own record is what makes the fetch a fact.
	var taskID int64
	if err := pg.QueryRow(`SELECT COALESCE(task_id, 0) FROM findings WHERE id=$1`, id).Scan(&taskID); err != nil {
		t.Fatal(err)
	}
	if err := pg.InsertGuardAudit(ctx, taskID, time.Now().Unix(), "WebFetch", "allow", "", "curl https://poc-api.example.test/p"); err != nil {
		t.Fatal(err)
	}

	code, out := post(fmt.Sprintf(`{"gates":[{"name":"replay","result":"pass"},{"name":"impact","result":"pass"}],`+
		`"poc_artifact":"poc/11","replay_artifact":"clean/11","verdict":"reproduced","tier":"poc_verified",`+
		`"canary_id":%d,"gateway_evidence":"gateway/11"}`, c.ID))
	if code != http.StatusOK {
		t.Fatalf("validate: code=%d out=%v", code, out)
	}
	if got, _ := out["tier"].(string); got != db.TierPocVerified {
		t.Fatalf("response tier = %v", out["tier"])
	}
	if _, blocked := out["poc_blocked_reason"]; blocked {
		t.Fatalf("a live canary was reported blocked: %v", out)
	}
	var tier string
	if err := pg.QueryRow(`SELECT COALESCE(validation_tier,'') FROM findings WHERE id=$1`, id).Scan(&tier); err != nil {
		t.Fatal(err)
	}
	if tier != db.TierPocVerified {
		t.Fatalf("finding tier = %q", tier)
	}
	rows, err := pg.ListFindingReviews(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	last := rows[len(rows)-1]
	if last.Tier != db.TierPocVerified || !strings.Contains(last.Evidence, "gateway_fetch") {
		t.Fatalf("review row = %+v", last)
	}
}

// No enrolled canary at all: the review stands, the tier claim does not, and the
// response says why instead of pretending the finding is merely weak.
func TestValidatePocWithoutAnyCanaryExplainsItself(t *testing.T) {
	pg, id, post := pocHarness(t)
	ctx := context.Background()
	if ok, reason, err := pg.SetTier(ctx, id, "finder", "recon", db.TierSpecialistValidated, "mine", "[]", true); err != nil || !ok {
		t.Fatalf("specialist_validated: %s %v", reason, err)
	}
	code, out := post(`{"gates":[{"name":"replay","result":"pass"},{"name":"impact","result":"pass"}],` +
		`"poc_artifact":"poc/12","replay_artifact":"clean/12","verdict":"reproduced","tier":"poc_verified",` +
		`"canary_id":424242,"gateway_evidence":"gateway/12"}`)
	if code != http.StatusOK {
		t.Fatalf("the review itself should stand: code=%d out=%v", code, out)
	}
	reason, _ := out["poc_blocked_reason"].(string)
	if !strings.Contains(reason, "not enrolled") {
		t.Fatalf("poc_blocked_reason = %v", out["poc_blocked_reason"])
	}
	if got, _ := out["tier"].(string); got != "" {
		t.Fatalf("the response still claims a tier: %v", out["tier"])
	}
	var tier, blocked string
	if err := pg.QueryRow(`SELECT COALESCE(validation_tier,''), poc_blocked_reason FROM findings WHERE id=$1`, id).Scan(&tier, &blocked); err != nil {
		t.Fatal(err)
	}
	if tier != db.TierSpecialistValidated || !strings.Contains(blocked, "not enrolled") {
		t.Fatalf("finding tier=%q blocked=%q", tier, blocked)
	}
}

// With a live canary but no guard record of the fetch, the claim is refused with
// a reason that names the task and the host.
func TestValidatePocWithoutAGuardWitness(t *testing.T) {
	pg, id, post := pocHarness(t)
	ctx := context.Background()
	t.Cleanup(func() { _, _ = pg.Exec(`DELETE FROM canaries WHERE host='poc-noguard.example.test'`) })
	if ok, reason, err := pg.SetTier(ctx, id, "finder", "recon", db.TierSpecialistValidated, "mine", "[]", true); err != nil || !ok {
		t.Fatalf("specialist_validated: %s %v", reason, err)
	}
	c, err := pg.EnrollCanary(ctx, db.CanaryEnroll{Host: "poc-noguard.example.test", Token: "poc-noguard-tok-1", Actor: "subject=owner"})
	if err != nil {
		t.Fatal(err)
	}
	code, out := post(fmt.Sprintf(`{"gates":[{"name":"replay","result":"pass"},{"name":"impact","result":"pass"}],`+
		`"poc_artifact":"poc/13","replay_artifact":"clean/13","verdict":"reproduced","tier":"poc_verified",`+
		`"canary_id":%d,"gateway_evidence":"gateway/13"}`, c.ID))
	if code != http.StatusOK {
		t.Fatalf("the review itself should stand: code=%d out=%v", code, out)
	}
	reason, _ := out["poc_blocked_reason"].(string)
	if !strings.Contains(reason, "no allowed guard_audit entry") || !strings.Contains(reason, "poc-noguard.example.test") {
		t.Fatalf("poc_blocked_reason = %q", reason)
	}
	var tier string
	if err := pg.QueryRow(`SELECT COALESCE(validation_tier,'') FROM findings WHERE id=$1`, id).Scan(&tier); err != nil {
		t.Fatal(err)
	}
	if tier != db.TierSpecialistValidated {
		t.Fatalf("tier moved without a witness: %q", tier)
	}
}

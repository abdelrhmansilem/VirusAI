package server

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	pgdb "github.com/abdelrhmansilem/virusai/db"
	"github.com/golang-jwt/jwt/v5"
)

func newTierServer(t *testing.T) (*Server, int64) {
	t.Helper()
	dsn, _, err := pgdb.DSN()
	if err != nil {
		t.Skip("test postgres not configured")
	}
	pg, err := pgdb.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pg.Close() })

	var expID, taskID int64
	if err := pg.QueryRow(`INSERT INTO explorations (description, goal) VALUES ('tier test', 'tier test') RETURNING id`).Scan(&expID); err != nil {
		t.Fatal(err)
	}
	if err := pg.QueryRow(`INSERT INTO tasks (name, description, goal, exploration_id)
		VALUES ('tier test', '', 'tier test', $1) RETURNING id`, expID).Scan(&taskID); err != nil {
		t.Fatal(err)
	}
	var fid int64
	if err := pg.QueryRow(`INSERT INTO findings(task_id, worker, vulnclass, name, severity, summary, evidence, found_by)
		VALUES ($1, 'hunter-a', 'sqli', 'SQL injection', 'high', 'summary', 'proof', 'hunter-a') RETURNING id`, taskID).Scan(&fid); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = pg.Exec(`DELETE FROM findings WHERE id=$1`, fid) })

	key := []byte("0123456789abcdef0123456789abcdef")
	s := &Server{ctx: context.Background(), m: &Manager{pg: pg}, jwtKey: key}
	return s, fid
}

// aSessionToken mints a token the way authLogin does, with a session id.
func aSessionToken(t *testing.T, s *Server) string {
	t.Helper()
	claims := jwt.RegisteredClaims{
		Subject:   "VirusAI",
		ID:        "session-under-test",
		IssuedAt:  jwt.NewNumericDate(time.Now()),
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
	}
	tok, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(s.getJWTKey())
	if err != nil {
		t.Fatal(err)
	}
	return tok
}

func postTierDecision(t *testing.T, s *Server, id int64, token string, body any) *httptest.ResponseRecorder {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/findings/"+itoa(id)+"/tier", bytes.NewReader(raw))
	req.SetPathValue("id", itoa(id))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	s.findingTierDecision(rec, req)
	return rec
}

func itoa(n int64) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}

// moveToManualReview walks the finding to manual_review through the store, which
// is what the validator path does, so the endpoint is tested on the state it will
// actually see.
func moveToManualReview(t *testing.T, s *Server, id int64) {
	t.Helper()
	ctx := context.Background()
	pg := s.m.PG()
	if ok, reason, err := pg.SetTier(ctx, id, "hunter-a", "family-injection", pgdb.TierSpecialistValidated, "mine", "", true); err != nil || !ok {
		t.Fatalf("specialist_validated: %s %v", reason, err)
	}
	if ok, reason, err := pg.SetTier(ctx, id, "validator-b", "validator", pgdb.TierManualReview, "reviewed", "", false); err != nil || !ok {
		t.Fatalf("manual_review: %s %v", reason, err)
	}
}

// The endpoint approves, and the row it writes names the principal that pressed,
// not an actor string from the body.
func TestTierDecisionRecordsThePrincipal(t *testing.T) {
	s, id := newTierServer(t)
	moveToManualReview(t, s, id)

	rec := postTierDecision(t, s, id, aSessionToken(t, s), map[string]any{
		"decision": "approved",
		"reason":   "the canary answers from an independent host",
		"evidence": []string{"evidence/canary.txt"},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d (%s)", rec.Code, rec.Body.String())
	}
	var got struct {
		Tier      string `json:"tier"`
		Principal string `json:"principal"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Tier != pgdb.TierApproved {
		t.Errorf("tier: want approved, got %q", got.Tier)
	}
	if got.Principal == "" || got.Principal == "operator" {
		t.Errorf("principal is not derived from the session: %q", got.Principal)
	}
	events, err := s.m.PG().TierHistory(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	last := events[len(events)-1]
	if last.Principal != got.Principal || last.ToTier != pgdb.TierApproved {
		t.Fatalf("the stored decision row does not name the principal: %+v", last)
	}
	if last.Reason == "" {
		t.Error("the decision row has no reason")
	}
}

// Without a session there is nobody to attribute the decision to.
func TestTierDecisionNeedsASession(t *testing.T) {
	s, id := newTierServer(t)
	moveToManualReview(t, s, id)
	rec := postTierDecision(t, s, id, "", map[string]any{"decision": "approved", "reason": "trust me"})
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("an anonymous decision was accepted: %d (%s)", rec.Code, rec.Body.String())
	}
	if got, _ := s.m.PG().GetFindingView(context.Background(), id); got.LifecycleState == "" {
		t.Fatal("unexpected")
	}
}

// A reason is required, and only the two decision values are accepted.
func TestTierDecisionValidatesItsBody(t *testing.T) {
	s, id := newTierServer(t)
	moveToManualReview(t, s, id)
	token := aSessionToken(t, s)
	cases := map[string]map[string]any{
		"no reason":        {"decision": "approved"},
		"unknown decision": {"decision": "probably_fine", "reason": "because"},
		"middle tier":      {"decision": "poc_verified", "reason": "because"},
	}
	for name, body := range cases {
		rec := postTierDecision(t, s, id, token, body)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("%s: want 400, got %d (%s)", name, rec.Code, rec.Body.String())
		}
	}
}

// A decision on a finding that is not in manual_review is a conflict, not a
// silent approval.
func TestTierDecisionRequiresManualReview(t *testing.T) {
	s, id := newTierServer(t)
	rec := postTierDecision(t, s, id, aSessionToken(t, s), map[string]any{
		"decision": "approved", "reason": "looks fine",
	})
	if rec.Code != http.StatusConflict {
		t.Fatalf("approving a candidate-tier finding: want 409, got %d (%s)", rec.Code, rec.Body.String())
	}
}

// The route is mounted.
func TestTierDecisionRouteIsMounted(t *testing.T) {
	s, id := newTierServer(t)
	moveToManualReview(t, s, id)
	mux := http.NewServeMux()
	s.registerRoutes(mux)
	raw, _ := json.Marshal(map[string]any{"decision": "rejected", "reason": "not reproducible"})
	req := httptest.NewRequest(http.MethodPost, "/api/findings/"+itoa(id)+"/tier", bytes.NewReader(raw))
	req.Header.Set("Authorization", "Bearer "+aSessionToken(t, s))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /api/findings/{id}/tier: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}
}

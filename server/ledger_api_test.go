package server

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	pgdb "github.com/abdelrhmansilem/virusai/db"
)

// newLedgerServer builds the smallest server that can serve the ledger: a
// manager holding a real database, and nothing else. It skips when no test
// database is configured, like the other DB-backed handler tests.
func newLedgerServer(t *testing.T) *Server {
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
	// Each test gets its own ledger: the table is shared, so a leftover row from
	// another test would change what "duplicate" means.
	if _, err := pg.Exec(`DELETE FROM candidates`); err != nil {
		t.Fatal(err)
	}
	return &Server{ctx: context.Background(), m: &Manager{pg: pg}}
}

func postLedger(t *testing.T, s *Server, body any) (*httptest.ResponseRecorder, ledgerSubmitResponse) {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	s.ledgerSubmit(rec, httptest.NewRequest(http.MethodPost, "/api/ledger/submissions", bytes.NewReader(raw)))
	var out ledgerSubmitResponse
	if rec.Code == http.StatusOK {
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("response is not the submit JSON: %v (%s)", err, rec.Body.String())
		}
	}
	return rec, out
}

// SC-003 through the endpoint: three actors, one candidate, three submissions.
func TestLedgerEndpointThreeActors(t *testing.T) {
	s := newLedgerServer(t)
	body := map[string]any{
		"class":      "sqli",
		"target":     "https://app.example/search",
		"root_cause": "the q parameter is concatenated into the query",
		"evidence":   []string{"evidence/req-1.txt"},
	}
	actors := []struct{ actor, role string }{
		{"recon-a", "recon"},
		{"family-injection-b", "family-injection"},
		{"code-auditor-c", "code-auditor"},
	}
	var firstID int64
	wantOutcome := []string{"new", "duplicate", "duplicate"}
	for i, a := range actors {
		req := map[string]any{}
		for k, v := range body {
			req[k] = v
		}
		req["actor"], req["role"] = a.actor, a.role
		rec, got := postLedger(t, s, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("actor %s: status %d (%s)", a.actor, rec.Code, rec.Body.String())
		}
		if i == 0 {
			firstID = got.CandidateID
		}
		if got.CandidateID != firstID {
			t.Errorf("actor %s landed on candidate %d, want %d", a.actor, got.CandidateID, firstID)
		}
		if got.Outcome != wantOutcome[i] {
			t.Errorf("actor %s outcome: want %q, got %q", a.actor, wantOutcome[i], got.Outcome)
		}
		// The owner is derived from the manifest, not from the request.
		if got.OwnerRole != "family-injection" {
			t.Errorf("actor %s owner_role: want family-injection, got %q", a.actor, got.OwnerRole)
		}
	}
	subs, err := s.m.PG().SubmissionsFor(context.Background(), firstID)
	if err != nil {
		t.Fatal(err)
	}
	if len(subs) != 3 {
		t.Fatalf("submissions: want 3, got %d", len(subs))
	}
}

// A caller cannot file its own owner_role: the endpoint ignores what the body
// says and asks the manifest.
func TestLedgerEndpointIgnoresAClaimedOwner(t *testing.T) {
	s := newLedgerServer(t)
	rec, got := postLedger(t, s, map[string]any{
		"class": "sqli", "target": "https://app.example/x",
		"root_cause": "unparameterised q", "actor": "recon-a",
		"owner_role": "family-api", // a lie: sqli belongs to family-injection
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d (%s)", rec.Code, rec.Body.String())
	}
	if got.OwnerRole != "family-injection" {
		t.Fatalf("the request decided the owner: got %q", got.OwnerRole)
	}
}

// An unowned class is still a candidate; it just has no owner role (FR-003).
func TestLedgerEndpointUnownedClassHasNoOwner(t *testing.T) {
	s := newLedgerServer(t)
	rec, got := postLedger(t, s, map[string]any{
		"class": "not-a-real-class", "target": "https://app.example/x",
		"root_cause": "something nobody classified", "actor": "recon-a",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d (%s)", rec.Code, rec.Body.String())
	}
	if got.OwnerRole != "" {
		t.Fatalf("an unowned class got owner %q", got.OwnerRole)
	}
}

// A submission that cannot identify a candidate is a 400, not a nameless row.
func TestLedgerEndpointRejectsIncomplete(t *testing.T) {
	s := newLedgerServer(t)
	cases := map[string]map[string]any{
		"no class":      {"target": "https://app.example", "root_cause": "x", "actor": "a"},
		"no target":     {"class": "sqli", "root_cause": "x", "actor": "a"},
		"no root cause": {"class": "sqli", "target": "https://app.example", "actor": "a"},
		"no actor":      {"class": "sqli", "target": "https://app.example", "root_cause": "x"},
	}
	for name, body := range cases {
		rec, _ := postLedger(t, s, body)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("%s: want 400, got %d (%s)", name, rec.Code, rec.Body.String())
		}
	}
}

// A body that is not JSON is a 400 with the reason, not a 500.
func TestLedgerEndpointRejectsBadJSON(t *testing.T) {
	s := newLedgerServer(t)
	rec := httptest.NewRecorder()
	s.ledgerSubmit(rec, httptest.NewRequest(http.MethodPost, "/api/ledger/submissions", bytes.NewReader([]byte("{"))))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("want 400, got %d (%s)", rec.Code, rec.Body.String())
	}
}

// The route is mounted, so a client has something to call.
func TestLedgerRouteIsMounted(t *testing.T) {
	s := newLedgerServer(t)
	mux := http.NewServeMux()
	s.registerRoutes(mux)
	raw, _ := json.Marshal(map[string]any{
		"class": "sqli", "target": "https://app.example/mounted",
		"root_cause": "unparameterised q", "actor": "recon-a",
	})
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/ledger/submissions", bytes.NewReader(raw)))
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /api/ledger/submissions: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}
}

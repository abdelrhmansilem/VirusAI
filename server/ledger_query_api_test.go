package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	pgdb "github.com/abdelrhmansilem/virusai/db"
)

// newLedgerQueryServer is the smallest server that can serve the grouped ledger.
func newLedgerQueryServer(t *testing.T) *Server {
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
	if _, err := pg.Exec(`DELETE FROM candidates`); err != nil {
		t.Fatal(err)
	}
	return &Server{m: &Manager{pg: pg}}
}

func seedTwoCauses(t *testing.T, s *Server) {
	t.Helper()
	pg := s.m.PG()
	var id int64
	if err := pg.QueryRow(`INSERT INTO candidates(dedup_key, class, target, root_cause, owner_role)
		VALUES ('q-1', 'sqli', 'https://app.example/search', 'the q parameter is concatenated', 'family-injection') RETURNING id`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	for _, actor := range []string{"recon-a", "family-injection-b"} {
		if _, err := pg.Exec(`INSERT INTO ledger_submissions(candidate_id, actor, role, dedup_outcome)
			VALUES ($1, $2, 'recon', 'new')`, id, actor); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := pg.Exec(`INSERT INTO candidates(dedup_key, class, target, root_cause, owner_role)
		VALUES ('q-2', 'idor', 'https://app.example/invoices/2', 'the invoice id is not ownership-checked', 'family-access-auth')`); err != nil {
		t.Fatal(err)
	}
}

// The endpoint returns the documented shape: groups by root cause, candidates
// inside, submissions attached, and totals that match.
func TestLedgerCandidatesShape(t *testing.T) {
	s := newLedgerQueryServer(t)
	seedTwoCauses(t, s)

	rec := httptest.NewRecorder()
	s.ledgerCandidates(rec, httptest.NewRequest(http.MethodGet, "/api/ledger/candidates", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d (%s)", rec.Code, rec.Body.String())
	}

	var got struct {
		Groups []struct {
			RootCause  string `json:"root_cause"`
			Candidates []struct {
				ID          int64    `json:"id"`
				DedupKey    string   `json:"dedup_key"`
				Class       string   `json:"class"`
				Target      string   `json:"target"`
				OwnerRole   string   `json:"owner_role"`
				State       string   `json:"state"`
				Evidence    []string `json:"evidence"`
				Submissions []struct {
					Actor        string `json:"actor"`
					Role         string `json:"role"`
					DedupOutcome string `json:"dedup_outcome"`
				} `json:"submissions"`
			} `json:"candidates"`
		} `json:"groups"`
		TotalCandidates  int `json:"total_candidates"`
		TotalSubmissions int `json:"total_submissions"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("response is not the documented shape: %v (%s)", err, rec.Body.String())
	}
	if len(got.Groups) != 2 {
		t.Fatalf("groups: want 2, got %d", len(got.Groups))
	}
	if got.TotalCandidates != 2 || got.TotalSubmissions != 2 {
		t.Errorf("totals: want 2 candidates and 2 submissions, got %d and %d", got.TotalCandidates, got.TotalSubmissions)
	}
	first := got.Groups[0]
	if first.RootCause != "the invoice id is not ownership-checked" {
		t.Errorf("groups are not ordered by root cause: first is %q", first.RootCause)
	}
	second := got.Groups[1]
	if len(second.Candidates) != 1 {
		t.Fatalf("the sqli group holds %d candidates", len(second.Candidates))
	}
	c := second.Candidates[0]
	if c.OwnerRole != "family-injection" || c.State != "candidate" {
		t.Errorf("candidate shape: owner %q state %q", c.OwnerRole, c.State)
	}
	if c.Evidence == nil {
		t.Error("evidence is null; it should be an empty list")
	}
	if len(c.Submissions) != 2 {
		t.Fatalf("submissions: want 2, got %d", len(c.Submissions))
	}
}

// An empty ledger is an empty array, not null, so a first-day view renders.
func TestLedgerCandidatesEmpty(t *testing.T) {
	s := newLedgerQueryServer(t)
	rec := httptest.NewRecorder()
	s.ledgerCandidates(rec, httptest.NewRequest(http.MethodGet, "/api/ledger/candidates", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	if body := rec.Body.String(); body == "" || body[0] != '{' {
		t.Fatalf("unexpected body %q", body)
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
		t.Fatal(err)
	}
	if string(raw["groups"]) != "[]" {
		t.Errorf("groups is %s, want []", raw["groups"])
	}
}

// The route is mounted.
func TestLedgerCandidatesRouteIsMounted(t *testing.T) {
	s := newLedgerQueryServer(t)
	mux := http.NewServeMux()
	s.registerRoutes(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/ledger/candidates", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/ledger/candidates: want 200, got %d", rec.Code)
	}
}

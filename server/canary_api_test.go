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

// 024 T032a: the operator routes for the canary registry. Only an authenticated
// operator enrolls, lists or revokes one; the store-level rules live in
// db/canary_test.go.

func newCanaryServer(t *testing.T) *Server {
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
	return &Server{ctx: context.Background(), m: &Manager{pg: pg}, jwtKey: []byte("0123456789abcdef0123456789abcdef")}
}

func postCanary(t *testing.T, s *Server, token string, body any) *httptest.ResponseRecorder {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/canaries", bytes.NewReader(raw))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	s.canaryEnroll(rec, req)
	return rec
}

func cleanupCanary(t *testing.T, s *Server, host string) {
	t.Helper()
	t.Cleanup(func() { _, _ = s.m.PG().Exec(`DELETE FROM canaries WHERE host=$1`, host) })
}

// An operator enrolls a canary and the row names the session that did it.
func TestCanaryEnrollRecordsTheOperator(t *testing.T) {
	s := newCanaryServer(t)
	cleanupCanary(t, s, "canary.example.test")
	rec := postCanary(t, s, aSessionToken(t, s), map[string]any{
		"host":  "Canary.Example.Test",
		"path":  "/t032",
		"token": "t032-canary-token",
		"note":  "disposable canary in the owner's staging app",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d (%s)", rec.Code, rec.Body.String())
	}
	var got struct {
		Canary    pgdb.Canary `json:"canary"`
		Principal string      `json:"principal"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Canary.ID <= 0 || got.Canary.Host != "canary.example.test" || got.Canary.Path != "/t032" {
		t.Fatalf("canary = %+v", got.Canary)
	}
	if got.Canary.EnrolledBy == "" || got.Canary.EnrolledBy != got.Principal {
		t.Errorf("enrolment does not name its operator: %+v", got)
	}
}

// Every route refuses an anonymous caller: an unattributable canary is a canary
// nobody can be asked about later.
func TestCanaryRoutesNeedASession(t *testing.T) {
	s := newCanaryServer(t)
	cleanupCanary(t, s, "anon.example.test")
	if rec := postCanary(t, s, "", map[string]any{"host": "anon.example.test", "token": "anon-token-1"}); rec.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous enrol: %d (%s)", rec.Code, rec.Body.String())
	}
	listReq := httptest.NewRequest(http.MethodGet, "/api/canaries", nil)
	listRec := httptest.NewRecorder()
	s.canaryList(listRec, listReq)
	if listRec.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous list: %d (%s)", listRec.Code, listRec.Body.String())
	}
	revokeReq := httptest.NewRequest(http.MethodPost, "/api/canaries/1/revoke", nil)
	revokeReq.SetPathValue("id", "1")
	revokeRec := httptest.NewRecorder()
	s.canaryRevoke(revokeRec, revokeReq)
	if revokeRec.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous revoke: %d (%s)", revokeRec.Code, revokeRec.Body.String())
	}
	var n int
	if err := s.m.PG().QueryRow(`SELECT count(*) FROM canaries WHERE host='anon.example.test'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("an anonymous enrolment wrote %d rows", n)
	}
}

// A refused enrolment is the operator's own input, so it is a 400 with the
// reason, not a 500.
func TestCanaryEnrollValidatesItsBody(t *testing.T) {
	s := newCanaryServer(t)
	token := aSessionToken(t, s)
	cases := map[string]map[string]any{
		"no host":         {"token": "long-enough-token"},
		"host is a URL":   {"host": "https://canary.example.test/x", "token": "long-enough-token"},
		"token too short": {"host": "short.example.test", "token": "abc"},
	}
	for name, body := range cases {
		if rec := postCanary(t, s, token, body); rec.Code != http.StatusBadRequest {
			t.Errorf("%s: want 400, got %d (%s)", name, rec.Code, rec.Body.String())
		}
	}
}

// The list shows what was enrolled and what was taken down, and a second revoke
// is a conflict rather than a silent success.
func TestCanaryListAndRevoke(t *testing.T) {
	s := newCanaryServer(t)
	cleanupCanary(t, s, "revoke.example.test")
	session := aSessionToken(t, s)
	rec := postCanary(t, s, session, map[string]any{"host": "revoke.example.test", "token": "revoke-token-01"})
	if rec.Code != http.StatusOK {
		t.Fatalf("enrol: %d (%s)", rec.Code, rec.Body.String())
	}
	var created struct {
		Canary pgdb.Canary `json:"canary"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &created)

	revoke := func() *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/api/canaries/1/revoke", nil)
		req.SetPathValue("id", itoa(created.Canary.ID))
		req.Header.Set("Authorization", "Bearer "+session)
		out := httptest.NewRecorder()
		s.canaryRevoke(out, req)
		return out
	}
	if out := revoke(); out.Code != http.StatusOK {
		t.Fatalf("revoke: %d (%s)", out.Code, out.Body.String())
	}
	if out := revoke(); out.Code != http.StatusConflict {
		t.Fatalf("second revoke: want 409, got %d (%s)", out.Code, out.Body.String())
	}

	req := httptest.NewRequest(http.MethodGet, "/api/canaries", nil)
	req.Header.Set("Authorization", "Bearer "+session)
	listRec := httptest.NewRecorder()
	s.canaryList(listRec, req)
	if listRec.Code != http.StatusOK {
		t.Fatalf("list: %d (%s)", listRec.Code, listRec.Body.String())
	}
	var list struct {
		Canaries []pgdb.Canary `json:"canaries"`
	}
	if err := json.Unmarshal(listRec.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, c := range list.Canaries {
		if c.ID == created.Canary.ID {
			found = true
			if c.RevokedAt == nil {
				t.Errorf("list dropped the revocation: %+v", c)
			}
		}
	}
	if !found {
		t.Fatal("revoked canary is missing from the list")
	}
}

package server

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	"github.com/abdelrhmansilem/virusai/db"
	"github.com/abdelrhmansilem/virusai/intercept"
)

// delegateTestServer uses the standard New harness (cancelled ctx = no real
// engine loops) so the run context, asset store and launch path all exist.
func delegateTestServer(t *testing.T) (*Server, *db.DB) {
	t.Helper()
	skipWithoutDSN(t)
	m, err := NewManager(t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel() // no engine loops; we assert DB state, not a live run
	s := New(ctx, m, t.TempDir(), t.TempDir(), t.TempDir())
	t.Cleanup(func() {
		cancel()
		_ = m.Close()
	})
	return s, s.m.PG()
}

func delegateParent(t *testing.T, s *Server, role string) int64 {
	t.Helper()
	opts := db.TaskCreateOptions{}
	if role != "" {
		opts.Role = role
	}
	parent, err := s.m.CreateTaskWithOptions("delegate parent", "compose a squad", opts)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.m.Assets().AddAgentScope(delegateTaskID(parent.ID), "subdomain", "example.com", "test scope", "manual"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.m.PG().DeleteTask(delegateTaskID(parent.ID)) })
	return delegateTaskID(parent.ID)
}

func delegateCtx(parentID int64, actor string) context.Context {
	return intercept.WithTaskContext(context.Background(), strconv.FormatInt(parentID, 10), actor, nil)
}

func callDelegate(t *testing.T, s *Server, ctx context.Context, input string) (string, bool) {
	t.Helper()
	res, err := s.toolDelegate().Call(ctx, json.RawMessage(input), nil)
	if err != nil {
		t.Fatalf("delegate tool returned an error: %v", err)
	}
	return res.Flatten(), res.IsError
}

func childOf(t *testing.T, pg *db.DB, parentID int64) int64 {
	t.Helper()
	var id int64
	err := pg.QueryRow(`SELECT id FROM tasks WHERE delegated_by=$1 AND deleted_at IS NULL ORDER BY id DESC LIMIT 1`, parentID).Scan(&id)
	if err != nil {
		t.Fatalf("no child task for parent %d: %v", parentID, err)
	}
	return id
}

func TestDelegateUnknownRoleRefusedWithKnownRoles(t *testing.T) {
	s, _ := delegateTestServer(t)
	parent := delegateParent(t, s, "manager")
	out, isErr := callDelegate(t, s, delegateCtx(parent, "manager"),
		`{"role":"nosuch-role","goal":"map it","scope":[{"kind":"subdomain","value":"api.example.com"}]}`)
	if !isErr {
		t.Fatalf("unknown role must be refused, got %s", out)
	}
	if !strings.Contains(out, "known roles") || !strings.Contains(out, "recon") {
		t.Fatalf("refusal must list known roles, got %s", out)
	}
}

func TestDelegateScopeWideningRefusedNarrowerRuns(t *testing.T) {
	s, _ := delegateTestServer(t)
	parent := delegateParent(t, s, "manager")

	// Widening: evil.test is not inside the parent's example.com scope.
	out, isErr := callDelegate(t, s, delegateCtx(parent, "manager"),
		`{"role":"recon","goal":"map it","scope":[{"kind":"subdomain","value":"evil.test"}]}`)
	if !isErr || !strings.Contains(out, "widening") {
		t.Fatalf("widening delegation must be refused, got isErr=%v %s", isErr, out)
	}

	// Narrower: api.example.com is inside example.com and runs.
	out, isErr = callDelegate(t, s, delegateCtx(parent, "manager"),
		`{"role":"recon","goal":"map api","scope":[{"kind":"subdomain","value":"api.example.com"}]}`)
	if isErr || !strings.Contains(out, "task_id") {
		t.Fatalf("narrower delegation must run and return a structured result, got %s", out)
	}
	child := childOf(t, s.m.PG(), parent)
	var roleStr string
	var delegatedBy int64
	_ = s.m.PG().QueryRow(`SELECT COALESCE(role,''), delegated_by FROM tasks WHERE id=$1`, child).Scan(&roleStr, &delegatedBy)
	if roleStr != "recon" || delegatedBy != parent {
		t.Fatalf("child role/delegated_by = (%q,%d), want (recon,%d)", roleStr, delegatedBy, parent)
	}
	rows, err := s.m.Assets().ListTaskScope(child)
	if err != nil || len(rows) != 1 || rows[0].Domain != "api.example.com" {
		t.Fatalf("child scope = %+v err=%v, want the narrower copied scope", rows, err)
	}
}

func TestDelegateNonHostScopeWideningRefused(t *testing.T) {
	s, pg := delegateTestServer(t)
	parent := delegateParent(t, s, "manager") // only a subdomain example.com row

	// G-scope: a company row absent from the parent may not be added to the
	// child. This used to slip through because host-less entries skipped the
	// subset check entirely.
	out, isErr := callDelegate(t, s, delegateCtx(parent, "manager"),
		`{"role":"recon","goal":"map it","scope":[{"kind":"company","value":"9999"}]}`)
	if !isErr || !strings.Contains(out, "widening is not allowed") {
		t.Fatalf("company widening must be refused, got isErr=%v %s", isErr, out)
	}
	// No child task may have been created by a refused delegation.
	var n int
	_ = pg.QueryRow(`SELECT count(*) FROM tasks WHERE delegated_by=$1 AND deleted_at IS NULL`, parent).Scan(&n)
	if n != 0 {
		t.Fatalf("refused delegation created %d child task(s)", n)
	}

	// Kind confusion: a keyword row whose value equals a parent HOST row. The
	// old host-only gate admitted it and then wrote a keyword row the parent
	// never declared — this is the widening path the row-level check closes.
	out, isErr = callDelegate(t, s, delegateCtx(parent, "manager"),
		`{"role":"recon","goal":"map it","scope":[{"kind":"keyword","value":"example.com"}]}`)
	if !isErr || !strings.Contains(out, "widening is not allowed") {
		t.Fatalf("non-host row matching a parent host must be refused, got isErr=%v %s", isErr, out)
	}

	// An unknown kind is refused explicitly rather than silently stored.
	out, isErr = callDelegate(t, s, delegateCtx(parent, "manager"),
		`{"role":"recon","goal":"map it","scope":[{"kind":"bogus","value":"x"}]}`)
	if !isErr || !strings.Contains(out, "invalid scope kind") {
		t.Fatalf("unknown scope kind must be refused, got isErr=%v %s", isErr, out)
	}

	// A legitimate equal non-host row still runs: add a keyword to the parent,
	// then delegate the same (kind,value) to a child.
	if _, err := s.m.Assets().AddAgentScope(parent, "keyword", "acme-widget", "parent keyword", "manual"); err != nil {
		t.Fatal(err)
	}
	out, isErr = callDelegate(t, s, delegateCtx(parent, "manager"),
		`{"role":"recon","goal":"map keyword","scope":[{"kind":"keyword","value":"acme-widget"}]}`)
	if isErr || !strings.Contains(out, "task_id") {
		t.Fatalf("equal non-host subset must run, got %s", out)
	}
	child := childOf(t, pg, parent)
	rows, err := s.m.Assets().ListTaskScope(child)
	if err != nil || len(rows) != 1 || rows[0].Kind != "keyword" || rows[0].Value != "acme-widget" {
		t.Fatalf("child non-host scope = %+v err=%v, want the equal keyword row", rows, err)
	}
}

func TestDelegateParentFromContextNotModel(t *testing.T) {
	s, pg := delegateTestServer(t)
	parent := delegateParent(t, s, "manager")
	other := delegateParent(t, s, "manager")

	// A model-supplied task_id / parent_ref must be ignored; the child is linked
	// to the run-context parent only.
	out, isErr := callDelegate(t, s, delegateCtx(parent, "manager"),
		`{"role":"recon","goal":"map it","task_id":"`+strconv.FormatInt(other, 10)+`","parent_ref":"`+strconv.FormatInt(other, 10)+`"}`)
	if isErr || !strings.Contains(out, "task_id") {
		t.Fatalf("delegate failed: %s", out)
	}
	child := childOf(t, pg, parent)
	var delegatedBy int64
	_ = pg.QueryRow(`SELECT delegated_by FROM tasks WHERE id=$1`, child).Scan(&delegatedBy)
	if delegatedBy != parent {
		t.Fatalf("delegated_by = %d, want context parent %d (model task_id ignored)", delegatedBy, parent)
	}
}

func TestDelegateRoleFromDBNotModel(t *testing.T) {
	s, _ := delegateTestServer(t)
	// A finder-role caller has no `manage` capability; a forged manage claim in
	// the arguments cannot change the role loaded from the task row.
	parent := delegateParent(t, s, "recon")
	out, isErr := callDelegate(t, s, delegateCtx(parent, "manager"),
		`{"role":"recon","goal":"map it","role_claim":"manager"}`)
	if !isErr || !strings.Contains(out, "manage") {
		t.Fatalf("role from DB must gate delegation, got isErr=%v %s", isErr, out)
	}
}

func TestDelegateDepthAndWidthCaps(t *testing.T) {
	s, pg := delegateTestServer(t)
	parent := delegateParent(t, s, "manager")

	// Depth cap 1: a depth-1 task cannot delegate again (a depth-0 parent may).
	setDelegateSetting(t, pg, settingDelegateMaxDepth, "1")
	child1, err := pg.CreateTaskWithOptions("depth child", "one level down", db.TaskCreateOptions{Role: "manager", DelegatedBy: parent})
	if err != nil {
		t.Fatal(err)
	}
	out, isErr := callDelegate(t, s, delegateCtx(child1.ID, "manager"), `{"role":"recon","goal":"map it"}`)
	if !isErr || !strings.Contains(out, "depth cap") {
		t.Fatalf("depth cap must refuse, got %s", out)
	}

	// Width cap 1: on a fresh parent, one child allowed, the second refused.
	setDelegateSetting(t, pg, settingDelegateMaxDepth, strconv.Itoa(defaultDelegateMaxDepth))
	setDelegateSetting(t, pg, settingDelegateMaxChildren, "1")
	parentWidth := delegateParent(t, s, "manager")
	out, isErr = callDelegate(t, s, delegateCtx(parentWidth, "manager"), `{"role":"recon","goal":"child one"}`)
	if isErr {
		t.Fatalf("first child must be allowed: %s", out)
	}
	out, isErr = callDelegate(t, s, delegateCtx(parentWidth, "manager"), `{"role":"webapp","goal":"child two"}`)
	if !isErr || !strings.Contains(out, "width cap") {
		t.Fatalf("width cap must refuse the second child, got %s", out)
	}
}

func setDelegateSetting(t *testing.T, pg *db.DB, key, value string) {
	t.Helper()
	if err := pg.SetSetting(key, value); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = pg.Exec(`DELETE FROM settings WHERE key=$1`, key) })
}

func TestDelegateStructuredResultComesFromRows(t *testing.T) {
	s, pg := delegateTestServer(t)
	parent := delegateParent(t, s, "manager")
	out, isErr := callDelegate(t, s, delegateCtx(parent, "manager"), `{"role":"recon","goal":"map it"}`)
	if isErr {
		t.Fatalf("delegate failed: %s", out)
	}
	child := childOf(t, pg, parent)

	// Write a finding + coverage row AFTER delegation. Its DB-assigned id and
	// worker cannot have come from the prompt text.
	const marker = "DB-ONLY-MARKER-90210"
	fid, err := pg.AddFinding(child, 0, "sqli", marker, "high", "summary", "proof", "worker-db-only", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := pg.UpsertCoverage(child, "api.example.com", "xss", db.CoverageTested, "checked"); err != nil {
		t.Fatal(err)
	}

	res, err := buildDelegateResult(context.Background(), pg, child, "recon")
	if err != nil {
		t.Fatal(err)
	}
	if res.Role != "recon" || res.TaskID != strconv.FormatInt(child, 10) {
		t.Fatalf("result header = (%q,%q), want (recon,%d)", res.Role, res.TaskID, child)
	}
	if len(res.Candidates) != 1 || res.Candidates[0].FindingID != fid ||
		res.Candidates[0].Name != marker || res.Candidates[0].Worker != "worker-db-only" {
		t.Fatalf("candidates must come from DB rows, got %+v", res.Candidates)
	}
	if res.CoverageSummary == nil || res.CoverageSummary.Tested != 1 || res.CoverageSummary.Total != 1 {
		t.Fatalf("coverage_summary = %+v, want 1/1 tested", res.CoverageSummary)
	}
}

func TestDelegateResultIncludesAttachedEvidence(t *testing.T) {
	s, pg := delegateTestServer(t)
	parent := delegateParent(t, s, "manager")
	out, isErr := callDelegate(t, s, delegateCtx(parent, "manager"), `{"role":"recon","goal":"map it"}`)
	if isErr {
		t.Fatalf("delegate failed: %s", out)
	}
	child := childOf(t, pg, parent)

	fid, err := pg.AddFinding(child, 0, "sqli", "evidence result", "high", "summary", "proof", "worker-db-only", nil)
	if err != nil {
		t.Fatal(err)
	}
	// This is the exact schema the production AttachFindingEvidence writer uses.
	const ref = "poc/repro.sh"
	if err := pg.AttachFindingEvidence(context.Background(), fid, "critic-actor", "critic", "path", ref, ""); err != nil {
		t.Fatal(err)
	}

	res, err := buildDelegateResult(context.Background(), pg, child, "recon")
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, e := range res.Evidence {
		if e.FindingID == fid && e.Ref == ref {
			found = true
		}
	}
	if !found {
		t.Fatalf("delegateResult.Evidence must carry the attached ref %q: %+v", ref, res.Evidence)
	}
}

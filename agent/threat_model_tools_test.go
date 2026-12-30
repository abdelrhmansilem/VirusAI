package agent

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/abdelrhmansilem/virusai/db"
)

func fullModelBody() string {
	return `# Target: acme

## Scope
Everything under acme.example.

## Assets
Session cookies, the billing export.

## Trust boundaries
Browser to edge, edge to app.

## Attack surfaces
/login, /export.

## Out of scope
Third-party SSO.
`
}

// T006/FR-003: a complete model passes, and every missing section is named.
func TestThreatModelSectionsRequired(t *testing.T) {
	if err := ValidateThreatModelBody(fullModelBody()); err != nil {
		t.Fatalf("complete model refused: %v", err)
	}
	// Case, surrounding space and a trailing colon are formatting, not a
	// different section.
	loose := strings.Replace(fullModelBody(), "## Trust boundaries", "##   trust boundaries:", 1)
	if err := ValidateThreatModelBody(loose); err != nil {
		t.Fatalf("formatting variant refused: %v", err)
	}

	// A passing mention in prose is not a section.
	prose := strings.Replace(fullModelBody(), "## Attack surfaces\n/login, /export.", "Attack surfaces: /login, /export.", 1)
	err := ValidateThreatModelBody(prose)
	if err == nil {
		t.Fatal("model without an Attack surfaces heading was accepted")
	}
	if !strings.Contains(err.Error(), "Attack surfaces") {
		t.Fatalf("refusal does not name the missing section: %v", err)
	}

	// Two missing: both named, in the declared order.
	two := strings.Replace(fullModelBody(), "## Assets\nSession cookies, the billing export.\n\n", "", 1)
	two = strings.Replace(two, "## Out of scope\nThird-party SSO.\n", "", 1)
	err = ValidateThreatModelBody(two)
	if err == nil {
		t.Fatal("model missing two sections was accepted")
	}
	msg := err.Error()
	if !strings.Contains(msg, "Assets, Out of scope") {
		t.Fatalf("refusal must name both missing sections in order: %v", msg)
	}
	if !strings.Contains(msg, "2 required section") {
		t.Fatalf("refusal must say how many: %v", msg)
	}

	if err := ValidateThreatModelBody("   \n\t\n"); err == nil {
		t.Fatal("empty model accepted")
	}
}

// Every section the validator requires has to come from the one list, so a
// spec revision is a one-line change.
func TestRequiredSectionsComeFromOneList(t *testing.T) {
	body := "# T\n"
	for _, s := range RequiredThreatModelSections {
		body += "\n## " + s + "\nplaceholder\n"
	}
	if err := ValidateThreatModelBody(body); err != nil {
		t.Fatalf("body built from RequiredThreatModelSections was refused: %v", err)
	}
}

// T010/FR-004: folding adds amendments and never rewrites the body.
func TestFoldAmendments(t *testing.T) {
	body := fullModelBody()
	folded := FoldThreatModel(body, []*db.ThreatModelAmendment{
		{ID: 7, AgentID: "hunter-a", Body: "New boundary: the webhook ingress."},
		{ID: 8, AgentID: "hunter-b", Body: "Surface: /admin/export."},
	})
	if !strings.HasPrefix(folded, strings.TrimRight(body, "\n")) {
		t.Fatal("fold rewrote the original body")
	}
	for _, want := range []string{"## Amendments", "Amendment 7 (hunter-a)", "New boundary: the webhook ingress.", "Amendment 8 (hunter-b)", "Surface: /admin/export."} {
		if !strings.Contains(folded, want) {
			t.Fatalf("folded body missing %q:\n%s", want, folded)
		}
	}
	// Order is append order, not map order.
	if strings.Index(folded, "Amendment 7") > strings.Index(folded, "Amendment 8") {
		t.Fatal("amendments not in append order")
	}
	if got := FoldThreatModel(body, nil); got != body {
		t.Fatal("folding no amendments changed the body")
	}
}

// T009/FR-016: finish is refused while an amendment is unfolded, and accepted
// amendments stop blocking.
func TestFinishBlocker(t *testing.T) {
	now := time.Now()
	amds := []*db.ThreatModelAmendment{
		{ID: 1, AgentID: "hunter-a", Body: "x"},
		{ID: 2, AgentID: "hunter-b", Body: "y", AcceptedAt: &now, AcceptedReason: "covered by the Scope rewrite"},
	}
	err := FinishBlocker("acme", amds)
	if err == nil {
		t.Fatal("finish allowed with an unfolded amendment")
	}
	if !strings.Contains(err.Error(), "1 by hunter-a") || strings.Contains(err.Error(), "2 by hunter-b") {
		t.Fatalf("refusal must name exactly the unfolded amendment: %v", err)
	}
	if !strings.Contains(err.Error(), `"acme"`) {
		t.Fatalf("refusal must name the target: %v", err)
	}

	amds[0].AcceptedAt = &now
	amds[0].AcceptedReason = "folded by the root at finish"
	if err := FinishBlocker("acme", amds); err != nil {
		t.Fatalf("accepted amendments still block: %v", err)
	}
	if err := FinishBlocker("acme", nil); err != nil {
		t.Fatalf("no amendments blocked: %v", err)
	}

	// Acceptance without a reason is not acceptance.
	if err := AcceptAmendmentReason("   "); err == nil {
		t.Fatal("empty acceptance reason accepted")
	}
	if err := AcceptAmendmentReason("root reviewed it"); err != nil {
		t.Fatalf("real reason refused: %v", err)
	}
}

// T005/FR-002: a missing model is a named not_found that carries the key, and
// reading never creates one.
func TestGetThreatModelDoesNotCreate(t *testing.T) {
	_, err := BuildThreatModelView(nil, nil, "acme.example")
	if err == nil {
		t.Fatal("missing model returned no error")
	}
	var nf *ThreatModelNotStoredError
	if !errors.As(err, &nf) {
		t.Fatalf("not_found is not the named type: %v", err)
	}
	if nf.TargetKey != "acme.example" {
		t.Fatalf("not_found lost the target key: %q", nf.TargetKey)
	}
	if !strings.Contains(err.Error(), `"acme.example"`) {
		t.Fatalf("not_found does not name the key: %v", err)
	}

	now := time.Now()
	model := &db.ThreatModel{ID: 3, TaskID: 1, TargetKey: "acme.example", Body: fullModelBody(), Mode: "standard", CreatedAt: now, UpdatedAt: now}
	amds := []*db.ThreatModelAmendment{
		{ID: 1, AgentID: "hunter-a", Body: "webhook ingress"},
		{ID: 2, AgentID: "hunter-b", Body: "old note", AcceptedAt: &now, AcceptedReason: "covered"},
	}
	view, err := BuildThreatModelView(model, amds, "acme.example")
	if err != nil {
		t.Fatal(err)
	}
	if view.Body != fullModelBody() || len(view.Amendments) != 2 || view.Unfolded != 1 || view.Mode != "standard" {
		t.Fatalf("view wrong: %+v", view)
	}
	text := RenderThreatModelText(view)
	for _, want := range []string{`threat model for "acme.example"`, "unfolded amendments (1)", "1 by hunter-a", "webhook ingress"} {
		if !strings.Contains(text, want) {
			t.Fatalf("rendered text missing %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "old note") {
		t.Fatal("an accepted amendment was reported as unfolded")
	}
	if got := RenderThreatModelText(ThreatModelView{TargetKey: "x", Body: "b", Mode: ""}); !strings.Contains(got, "amendments: none unfolded") {
		t.Fatalf("no-amendment text wrong:\n%s", got)
	}
}

// fakeAmendmentStore records what the tool asked for and can never write a body.
type fakeAmendmentStore struct {
	gotModelID int64
	gotAgent   string
	gotBody    string
	calls      int
}

func (f *fakeAmendmentStore) AddAmendment(ctx context.Context, modelID int64, agentID, body string) (*db.ThreatModelAmendment, error) {
	f.calls++
	f.gotModelID, f.gotAgent, f.gotBody = modelID, agentID, body
	return &db.ThreatModelAmendment{ID: 11, ModelID: modelID, AgentID: agentID, Body: body}, nil
}

// T007/FR-004: the addendum is appended with the caller's id, and nothing else
// is written.
func TestAmendAttributesAndRefusesEmpty(t *testing.T) {
	ctx := context.Background()
	model := &db.ThreatModel{ID: 4, TaskID: 1, TargetKey: "acme.example", Body: fullModelBody()}

	store := &fakeAmendmentStore{}
	a, err := AmendThreatModel(ctx, store, model, "hunter-a", "  New boundary: webhook ingress.  ", "acme.example")
	if err != nil {
		t.Fatal(err)
	}
	if store.gotModelID != 4 || store.gotAgent != "hunter-a" || store.gotBody != "New boundary: webhook ingress." {
		t.Fatalf("amend store call wrong: %+v", store)
	}
	if a.AgentID != "hunter-a" || a.Body != "New boundary: webhook ingress." {
		t.Fatalf("amendment not attributed: %+v", a)
	}

	// An anonymous addendum would break the attribution the fold depends on.
	if _, err := AmendThreatModel(ctx, store, model, "   ", "text", "acme.example"); err == nil || !strings.Contains(err.Error(), "agent id") {
		t.Fatalf("empty agent id accepted: %v", err)
	}
	if _, err := AmendThreatModel(ctx, store, model, "hunter-a", "   \n\t ", "acme.example"); err == nil || !strings.Contains(err.Error(), "empty addendum") {
		t.Fatalf("empty addendum accepted: %v", err)
	}
	// Amending a model that does not exist is not_found, not a create.
	_, err = AmendThreatModel(ctx, store, nil, "hunter-a", "text", "acme.example")
	var nf *ThreatModelNotStoredError
	if !errors.As(err, &nf) || nf.TargetKey != "acme.example" {
		t.Fatalf("amend on a missing model must be named not_found: %v", err)
	}
	if store.calls != 1 {
		t.Fatalf("refused amendments still hit the store: %d calls", store.calls)
	}
}

// T010: TestAmendDoesNotOverwrite, against the real store.
func TestAmendDoesNotOverwrite(t *testing.T) {
	d := testDB(t)
	ctx := context.Background()
	task, err := d.CreateTask("019c amend test", "goal", nil, 0, 300)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = d.Exec(`DELETE FROM tasks WHERE id=$1`, task.ID) })
	model, err := d.SaveThreatModel(ctx, db.ThreatModel{TaskID: task.ID, TargetKey: "acme.example", Body: fullModelBody(), Mode: "standard"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := AmendThreatModel(ctx, d, model, "hunter-a", "New boundary: webhook ingress.", "acme.example"); err != nil {
		t.Fatal(err)
	}
	if _, err := AmendThreatModel(ctx, d, model, "hunter-b", "Surface: /admin/export.", "acme.example"); err != nil {
		t.Fatal(err)
	}
	after, err := d.GetThreatModel(ctx, task.ID, "acme.example")
	if err != nil {
		t.Fatal(err)
	}
	if after.Body != fullModelBody() {
		t.Fatalf("amend overwrote the body:\n%s", after.Body)
	}
	amds, err := d.ListAmendments(ctx, model.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(amds) != 2 || amds[0].AgentID != "hunter-a" || amds[1].AgentID != "hunter-b" {
		t.Fatalf("amendments not appended in order with attribution: %+v", amds)
	}
	folded := FoldThreatModel(after.Body, amds)
	if !strings.HasPrefix(folded, strings.TrimRight(fullModelBody(), "\n")) {
		t.Fatalf("fold of stored amendments rewrote the body:\n%s", folded)
	}
	// Amendment ids come from a shared sequence, so the fold is checked against
	// the ids the store actually returned, not against 1 and 2.
	for _, a := range amds {
		if !strings.Contains(folded, fmt.Sprintf("Amendment %d (%s)", a.ID, a.AgentID)) {
			t.Fatalf("folded body missing amendment %d by %s:\n%s", a.ID, a.AgentID, folded)
		}
	}
	if err := FinishBlocker("acme.example", amds); err == nil || !strings.Contains(err.Error(), "2 unfolded") {
		t.Fatalf("finish gate wrong after amend: %v", err)
	}
}

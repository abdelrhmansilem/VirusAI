package db

import (
	"errors"
	"testing"
)

// TestAddAutoScopeRefusalIsNamed: an observed host outside the operator's scope
// is not recorded as scope (the ceiling must not move), but the refusal comes
// back as a named reason instead of a silent nil, so coverage coming up short
// can say why.
func TestAddAutoScopeRefusalIsNamed(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		t.Skipf("postgres unavailable: %v", err)
	}
	defer d.Close()

	task, err := d.CreateTask("auto scope refusal", "goal", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer d.DeleteTask(task.ID)

	as := d.Assets()
	if _, err := as.AddAgentScope(task.ID, "root_domain", "example.com", "operator target", "manual"); err != nil {
		t.Fatal(err)
	}

	if err := as.AddAutoScope(task.ID, "subdomain", "app.example.com", "", ""); err != nil {
		t.Fatalf("in-scope host refused: %v", err)
	}

	err = as.AddAutoScope(task.ID, "subdomain", "evil.test", "", "")
	if err == nil {
		t.Fatal("out-of-scope host was recorded without a refusal")
	}
	if !errors.Is(err, ErrAutoScopeRefused) {
		t.Fatalf("err = %v, want ErrAutoScopeRefused", err)
	}
	if !errors.Is(err, ErrAgentScopeWidening) {
		t.Fatalf("the refusal lost the ceiling reason it wraps: %v", err)
	}

	rows, err := as.ListTaskScope(task.ID)
	if err != nil {
		t.Fatal(err)
	}
	recorded := false
	for _, r := range rows {
		if r.Domain == "evil.test" {
			t.Fatal("the refused host was recorded as scope")
		}
		if r.Domain == "app.example.com" {
			recorded = true
		}
	}
	if !recorded {
		t.Fatal("the in-scope host was not recorded")
	}
}

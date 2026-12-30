package db

import (
	"errors"
	"testing"
)

// 018 T-031 follow-up: a host that is about to be stored as a scope row or an
// asset domain is checked for shape before any statement runs.
func TestNormalizeHost(t *testing.T) {
	ok := []struct{ in, want string }{
		{"example.com", "example.com"},
		{"EXAMPLE.com.", "example.com"},
		{"  example.com  ", "example.com"},
		{"a-b.example.com", "a-b.example.com"},
		{"10.0.0.1", "10.0.0.1"},
		{"::1", "::1"},
		{"2001:DB8::1", "2001:db8::1"},
		{"localhost", "localhost"},
		{"xn--80ak6aa92e.com", "xn--80ak6aa92e.com"},
	}
	for _, tc := range ok {
		got, err := NormalizeHost(tc.in)
		if err != nil {
			t.Fatalf("NormalizeHost(%q) rejected a valid host: %v", tc.in, err)
		}
		if got != tc.want {
			t.Fatalf("NormalizeHost(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}

	bad := []struct{ name, in string }{
		{"NUL byte", "example\x00.com"},
		{"tab", "exa\tmple.com"},
		{"embedded newline", "example\n.com"},
		{"scheme", "https://example.com"},
		{"path traversal", "example.com/../../etc/passwd"},
		{"backslash", `example.com\path`},
		{"query", "example.com?x=1"},
		{"fragment", "example.com#x"},
		{"userinfo", "user:pw@example.com"},
		{"port", "example.com:443"},
		{"leading dot", ".example.com"},
		{"double dot", "example..com"},
		{"homoglyph", "exаmple.com"},
		{"leading hyphen", "-example.com"},
		{"trailing hyphen label", "example-.com"},
		{"space inside", "exa mple.com"},
		{"empty", ""},
		{"only a dot", "."},
	}
	for _, tc := range bad {
		if got, err := NormalizeHost(tc.in); err == nil {
			t.Fatalf("%s: NormalizeHost(%q) = %q, want a refusal", tc.name, tc.in, got)
		} else if !errors.Is(err, ErrHostInvalid) {
			t.Fatalf("%s: err = %v, want ErrHostInvalid", tc.name, err)
		}
	}
}

func TestValidateTextRefusesControlBytes(t *testing.T) {
	if err := ValidateText("page_title", "login page"); err != nil {
		t.Fatalf("plain text refused: %v", err)
	}
	if err := ValidateText("description", "line one\nline two\ttabbed"); err != nil {
		t.Fatalf("tab/newline refused: %v", err)
	}
	for _, v := range []string{"a\x00b", "a\x01b", "a\x7fb"} {
		if err := ValidateText("page_title", v); err == nil {
			t.Fatalf("ValidateText(%q) accepted a control byte", v)
		} else if !errors.Is(err, ErrTextInvalid) {
			t.Fatalf("ValidateText(%q) err = %v, want ErrTextInvalid", v, err)
		}
	}
}

// TestAssetBatchSurvivesABadItem is the reported bug: a NUL in one item aborted
// the surrounding transaction with SQLSTATE 25P02 and took the batch with it.
// Validation now refuses the item before any statement runs, so the transaction
// stays usable and the next item commits.
func TestAssetBatchSurvivesABadItem(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		t.Skipf("postgres unavailable: %v", err)
	}
	defer d.Close()

	task, err := d.CreateTask("asset batch validation", "goal", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer d.DeleteTask(task.ID)

	tx, err := d.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	base := d.Assets()
	as := &AssetStore{db: d, company: base.company, tx: tx}

	if _, err := as.UpsertSubdomain(UpsertSubdomainReq{Domain: "bad\x00.example.com", TaskID: task.ID}); !errors.Is(err, ErrHostInvalid) {
		t.Fatalf("NUL host: err = %v, want ErrHostInvalid", err)
	}
	if _, err := as.UpsertHTTPService(UpsertHTTPServiceReq{URL: "https://good.example.com/", PageTitle: "bad\x00title", TaskID: task.ID}); !errors.Is(err, ErrTextInvalid) {
		t.Fatalf("NUL page title: err = %v, want ErrTextInvalid", err)
	}

	// The transaction must still be alive after the two refusals.
	id, err := as.UpsertSubdomain(UpsertSubdomainReq{Domain: "good.example.com", TaskID: task.ID})
	if err != nil {
		t.Fatalf("the batch died after a refused item: %v", err)
	}
	if id == 0 {
		t.Fatal("good item did not get an id")
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit: %v", err)
	}

	var n int
	if err := d.QueryRow(`SELECT count(*) FROM assets WHERE domain = 'good.example.com'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("good.example.com rows = %d, want 1", n)
	}
	if err := d.QueryRow(`SELECT count(*) FROM assets WHERE domain LIKE 'bad%'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("a refused host was stored: %d rows", n)
	}
}

// TestAddAgentScopeRefusesBadHost covers the spawn-scope and add_task_scope
// path: the value never becomes a scope row, and a valid host is normalized
// instead of stored as typed.
func TestAddAgentScopeRefusesBadHost(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		t.Skipf("postgres unavailable: %v", err)
	}
	defer d.Close()

	task, err := d.CreateTask("scope host validation", "goal", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer d.DeleteTask(task.ID)

	as := d.Assets()
	for _, bad := range []string{"evil\x00.example.com", "https://example.com/x", "user@example.com", "exаmple.com"} {
		if _, err := as.AddAgentScope(task.ID, "root_domain", bad, "test", "agent"); !errors.Is(err, ErrHostInvalid) {
			t.Fatalf("AddAgentScope(%q) err = %v, want ErrHostInvalid", bad, err)
		}
	}
	rows, err := as.ListTaskScope(task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 0 {
		t.Fatalf("refused hosts left %d scope rows", len(rows))
	}

	ts, err := as.AddAgentScope(task.ID, "subdomain", "  EXAMPLE.com.  ", "test", "agent")
	if err != nil {
		t.Fatal(err)
	}
	if ts.Domain != "example.com" {
		t.Fatalf("stored domain = %q, want the normalized example.com", ts.Domain)
	}
}

package db

import (
	"context"
	"strings"
	"testing"
)

// 024 T032a: the canary registry at the store level. The store records what the
// owner enrolled and refuses an enrolment it could not stand behind later; it
// never invents a canary of its own.

func TestCanaryEnrollAndRead(t *testing.T) {
	d, _ := openBackfillTestDB(t)
	ctx := context.Background()
	t.Cleanup(func() { _, _ = d.Exec(`DELETE FROM canaries WHERE host='store.example.test'`) })

	c, err := d.EnrollCanary(ctx, CanaryEnroll{
		Host:  "  Store.Example.Test  ",
		Path:  "/t032",
		Token: "store-canary-token",
		Note:  "owner's staging app",
		Actor: "subject=owner; session=s1",
	})
	if err != nil {
		t.Fatalf("enrol: %v", err)
	}
	if c.ID <= 0 || c.Host != "store.example.test" || c.Path != "/t032" {
		t.Fatalf("canary = %+v", c)
	}
	if c.EnrolledBy != "subject=owner; session=s1" || c.EnrolledAt.IsZero() {
		t.Fatalf("enrolment lost its operator or time: %+v", c)
	}
	if c.RevokedAt != nil {
		t.Fatalf("a new canary is revoked: %+v", c)
	}

	got, err := d.CanaryByID(ctx, c.ID)
	if err != nil {
		t.Fatalf("read back: %v", err)
	}
	if got.Token != "store-canary-token" || got.TaskID != 0 {
		t.Fatalf("read back = %+v", got)
	}
}

// The store refuses an enrolment it cannot defend: no host, a URL where a host
// belongs, a token short enough to guess, a path that is not a path, and an
// enrolment with no operator behind it.
func TestCanaryEnrollRefusals(t *testing.T) {
	d, _ := openBackfillTestDB(t)
	ctx := context.Background()
	cases := map[string]CanaryEnroll{
		"no host":           {Token: "long-enough-token", Actor: "op"},
		"host is a URL":     {Host: "https://x.example.test/a", Token: "long-enough-token", Actor: "op"},
		"token too short":   {Host: "short.example.test", Token: "abc", Actor: "op"},
		"path not a path":   {Host: "path.example.test", Path: "t032", Token: "long-enough-token", Actor: "op"},
		"no actor":          {Host: "actor.example.test", Token: "long-enough-token"},
		"blank token space": {Host: "space.example.test", Token: "        ", Actor: "op"},
	}
	for name, in := range cases {
		if _, err := d.EnrollCanary(ctx, in); err == nil {
			t.Errorf("%s: enrolment was accepted", name)
		}
	}
	var n int
	if err := d.QueryRowContext(ctx, `SELECT count(*) FROM canaries WHERE host LIKE '%example.test' AND enrolled_by NOT LIKE 'subject=%'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("a refused enrolment wrote %d rows", n)
	}
}

// The same live canary cannot be enrolled twice; once revoked it can be, because
// re-creating the artifact makes it a new one.
func TestCanaryDuplicateAndReEnrol(t *testing.T) {
	d, _ := openBackfillTestDB(t)
	ctx := context.Background()
	t.Cleanup(func() { _, _ = d.Exec(`DELETE FROM canaries WHERE host='dupstore.example.test'`) })
	in := CanaryEnroll{Host: "dupstore.example.test", Path: "/d", Token: "dupstore-token-1", Actor: "op"}

	c, err := d.EnrollCanary(ctx, in)
	if err != nil {
		t.Fatalf("first enrol: %v", err)
	}
	if _, err := d.EnrollCanary(ctx, in); err == nil || !strings.Contains(err.Error(), "already enrolled") {
		t.Fatalf("duplicate enrol: %v", err)
	}
	if ok, err := d.RevokeCanary(ctx, c.ID, "op"); err != nil || !ok {
		t.Fatalf("revoke: ok=%v err=%v", ok, err)
	}
	if ok, err := d.RevokeCanary(ctx, c.ID, "op"); err != nil || ok {
		t.Fatalf("second revoke must report no live canary: ok=%v err=%v", ok, err)
	}
	if _, err := d.EnrollCanary(ctx, in); err != nil {
		t.Fatalf("re-enrol after revoke: %v", err)
	}
}

// Revoking keeps the row: a canary that verified a finding has to stay readable
// after the owner takes it down, with who took it down and when.
func TestCanaryRevokeKeepsTheRecord(t *testing.T) {
	d, _ := openBackfillTestDB(t)
	ctx := context.Background()
	t.Cleanup(func() { _, _ = d.Exec(`DELETE FROM canaries WHERE host='keep.example.test'`) })

	c, err := d.EnrollCanary(ctx, CanaryEnroll{Host: "keep.example.test", Token: "keep-token-0001", Actor: "subject=owner"})
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := d.RevokeCanary(ctx, c.ID, "subject=owner; session=s2"); err != nil || !ok {
		t.Fatalf("revoke: ok=%v err=%v", ok, err)
	}
	got, err := d.CanaryByID(ctx, c.ID)
	if err != nil {
		t.Fatalf("read after revoke: %v", err)
	}
	if got.RevokedAt == nil || got.RevokedBy != "subject=owner; session=s2" {
		t.Fatalf("revocation record = %+v", got)
	}
	all, err := d.ListCanaries(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, row := range all {
		if row.ID == c.ID {
			found = true
		}
	}
	if !found {
		t.Fatal("a revoked canary disappeared from the list")
	}
}

// A canary can be scoped to one engagement.
func TestCanaryScopedToATask(t *testing.T) {
	d, _ := openBackfillTestDB(t)
	ctx := context.Background()
	t.Cleanup(func() { _, _ = d.Exec(`DELETE FROM canaries WHERE host='task.example.test'`) })
	taskID := seedHuntingTask(t, d)
	c, err := d.EnrollCanary(ctx, CanaryEnroll{Host: "task.example.test", Token: "task-token-0001", TaskID: taskID, Actor: "op"})
	if err != nil {
		t.Fatalf("enrol: %v", err)
	}
	if c.TaskID != taskID {
		t.Fatalf("canary task = %d, want %d", c.TaskID, taskID)
	}
}

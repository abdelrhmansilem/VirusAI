package guard

import (
	"testing"
	"time"
)

func TestAuditSinkReceivesRecordedEntries(t *testing.T) {
	ch := make(chan AuditEntry, 1)
	g := New()
	g.SetAuditSink(func(e AuditEntry) { ch <- e })
	g.record("Bash", "allow", "", "id")
	select {
	case e := <-ch:
		if e.Tool != "Bash" || e.Action != "allow" || e.Command != "id" {
			t.Fatalf("unexpected audit entry: %+v", e)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("audit sink was not called")
	}
}

func TestAuditSinkPanicIsContained(t *testing.T) {
	g := New()
	called := make(chan struct{})
	g.SetAuditSink(func(AuditEntry) {
		close(called)
		panic("sink boom")
	})
	g.record("Bash", "allow", "", "id")
	select {
	case <-called:
	case <-time.After(2 * time.Second):
		t.Fatal("audit sink was not called")
	}
	// The panic must be recovered inside the goroutine; if it were not, the
	// test process would have crashed by now.
	time.Sleep(20 * time.Millisecond)
}

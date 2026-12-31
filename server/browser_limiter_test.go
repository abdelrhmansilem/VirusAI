package server

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/abdelrhmansilem/virusai/intercept"
)

// 024 T042: the browser path is counted by the same limiter as every tool path.
//
// The proof is not "it is wrapped in something" but "it waits on the same
// counter": hold the shared per-host slot and the browser transport must block,
// release it and the same request must go through.
func TestBrowserTransportSharesTheSharedLimiter(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "ok")
	}))
	defer srv.Close()

	// The shared limiter is process-global, and it is not always FR-009's shape:
	// a stored budgets row is applied by NewManager at startup, so a test that ran
	// earlier in this package (or a value left in the database) can give a host
	// more than one slot - and then "one slot held" stops meaning "the next request
	// waits", which is the whole premise here. Pin the shape this test is about and
	// put back whatever was in force.
	prev := currentBudgets()
	pinned := prev
	pinned.PerHostParallel = 1
	pinned.PerHostRate = 0 // unpaced: the slot, not the pacer, must be what delays
	applyBudgets(pinned)
	t.Cleanup(func() { applyBudgets(prev) })
	rt := browserTransport(http.DefaultTransport)
	if !intercept.IsLimited(rt) {
		t.Fatal("the browser transport is not wrapped in the limiter")
	}
	host := intercept.HostKey(strings.TrimPrefix(srv.URL, "http://"))

	release, err := intercept.DefaultParallelLimits().Acquire(context.Background(), host)
	if err != nil {
		t.Fatalf("take the shared slot: %v", err)
	}

	// Check the premise before relying on it: with that slot held, a second acquire
	// must not be granted. If the limiter in force is not the one pinned above, say
	// so here instead of failing below with a message that blames the transport.
	probeCtx, probeCancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	if second, err := intercept.DefaultParallelLimits().Acquire(probeCtx, host); err == nil {
		second()
		probeCancel()
		release()
		t.Fatalf("the shared limiter granted a second per-host slot (budgets in force: %+v)", currentBudgets())
	}
	probeCancel()
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := rt.RoundTrip(req); err == nil {
		release()
		t.Fatalf("the browser transport ignored the shared per-host slot (budgets in force: %+v)", currentBudgets())
	}
	release()

	// A deadline on the allowed request too: if the slot was not really released,
	// this fails here with the reason instead of hanging until the package timeout.
	ctx2, cancel2 := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel2()
	req, err = http.NewRequestWithContext(ctx2, http.MethodGet, srv.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := rt.RoundTrip(req)
	if err != nil {
		t.Fatalf("the browser transport still refused after the slot was released: %v", err)
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	_ = resp.Body.Close()
}

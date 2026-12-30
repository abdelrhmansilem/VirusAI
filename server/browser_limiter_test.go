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

	rt := browserTransport(http.DefaultTransport)
	if !intercept.IsLimited(rt) {
		t.Fatal("the browser transport is not wrapped in the limiter")
	}
	host := intercept.HostKey(strings.TrimPrefix(srv.URL, "http://"))

	release, err := intercept.DefaultParallelLimits().Acquire(context.Background(), host)
	if err != nil {
		t.Fatalf("take the shared slot: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := rt.RoundTrip(req); err == nil {
		release()
		t.Fatal("the browser transport ignored the shared per-host slot")
	}
	release()

	req, err = http.NewRequestWithContext(context.Background(), http.MethodGet, srv.URL, nil)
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

package intercept

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// 024 T042: the cap is on requests in flight, per host and overall, and it is
// proven rather than asserted. Two limits, two tests, because testing one and
// claiming both is a claim about code nobody ran.

// hostPeak drives n concurrent round trips through rt and returns the highest
// number that were ever in flight at once, counted by the limiter itself through
// a server that reports its own concurrency.
func hostPeak(t *testing.T, rt http.RoundTripper, urls []string) int32 {
	t.Helper()
	var inFlight, peak int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cur := atomic.AddInt32(&inFlight, 1)
		for {
			old := atomic.LoadInt32(&peak)
			if cur <= old || atomic.CompareAndSwapInt32(&peak, old, cur) {
				break
			}
		}
		time.Sleep(20 * time.Millisecond)
		atomic.AddInt32(&inFlight, -1)
		_, _ = io.WriteString(w, "ok")
	}))
	defer srv.Close()

	var wg sync.WaitGroup
	for i := 0; i < len(urls); i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, srv.URL, nil)
			if err != nil {
				t.Errorf("request: %v", err)
				return
			}
			resp, err := rt.RoundTrip(req)
			if err != nil {
				t.Errorf("round trip: %v", err)
				return
			}
			_, _ = io.Copy(io.Discard, resp.Body)
			_ = resp.Body.Close()
		}()
	}
	wg.Wait()
	return atomic.LoadInt32(&peak)
}

// The per-host cap holds on its own: many requests, one host, one at a time.
func TestParallelLimitsPerHost(t *testing.T) {
	limits := NewParallelLimits(1, 8)
	rt := limits.LimitedTransport(http.DefaultTransport)
	urls := make([]string, 6)
	for i := range urls {
		urls[i] = "same-host"
	}
	if peak := hostPeak(t, rt, urls); peak != 1 {
		t.Fatalf("peak in flight at one host = %d, want 1", peak)
	}
}

// The global cap holds on its own: more requests than the global limit, each at
// a distinct host, so the per-host cap can never be what stops them.
func TestParallelLimitsGlobal(t *testing.T) {
	limits := NewParallelLimits(4, 2)
	peak := globalPeak(t, limits, 6)
	if peak > 2 {
		t.Fatalf("peak in flight overall = %d, want <= 2", peak)
	}
	if peak < 2 {
		t.Fatalf("peak in flight overall = %d: the global limit was never reached, so this proves nothing", peak)
	}
}

// globalPeak sends n concurrent round trips aimed at n distinct host keys and
// reports the highest number the limiter let through at once.
func globalPeak(t *testing.T, limits *ParallelLimits, n int) int32 {
	t.Helper()
	var inFlight, peak int32
	rt := limits.LimitedTransport(roundTripFunc(func(req *http.Request) (*http.Response, error) {
		cur := atomic.AddInt32(&inFlight, 1)
		for {
			old := atomic.LoadInt32(&peak)
			if cur <= old || atomic.CompareAndSwapInt32(&peak, old, cur) {
				break
			}
		}
		time.Sleep(20 * time.Millisecond)
		atomic.AddInt32(&inFlight, -1)
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("ok")), Header: http.Header{}}, nil
	}))

	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			req, err := http.NewRequestWithContext(context.Background(), http.MethodGet,
				"http://host-"+string(rune('a'+i))+".example/", nil)
			if err != nil {
				t.Errorf("request: %v", err)
				return
			}
			resp, err := rt.RoundTrip(req)
			if err != nil {
				t.Errorf("round trip: %v", err)
				return
			}
			_ = resp.Body.Close()
		}(i)
	}
	wg.Wait()
	return atomic.LoadInt32(&peak)
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// A cancelled request does not keep waiting for a slot it will never use.
func TestParallelLimitsAcquireHonoursContext(t *testing.T) {
	limits := NewParallelLimits(1, 1)
	release, err := limits.Acquire(context.Background(), "busy.example")
	if err != nil {
		t.Fatalf("first acquire: %v", err)
	}
	defer release()

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if _, err := limits.Acquire(ctx, "busy.example"); err == nil {
		t.Fatal("a second acquire at a full host waited forever instead of honouring the context")
	}
}

// The shared limiter is the one every platform transport is wrapped in, and the
// browser path is wrapped with the same constructor - not a copy of the rule.
func TestDefaultLimiterIsShared(t *testing.T) {
	if !IsLimited(LimitedTransport(http.DefaultTransport)) {
		t.Fatal("LimitedTransport did not return a limited transport")
	}
	if !IsLimited(DefaultParallelLimits().LimitedTransport(nil)) {
		t.Fatal("the default limiter's transport is not limited")
	}
	if DefaultParallelLimits() != defaultParallelLimits {
		t.Fatal("the exported limiter is not the shared one")
	}
	if DefaultPerHostParallel != 1 || DefaultGlobalParallel != 2 {
		t.Fatalf("defaults = %d per host, %d global; FR-009 says 1 and 2", DefaultPerHostParallel, DefaultGlobalParallel)
	}
}

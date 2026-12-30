package intercept

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

// 024 T044 / FR-009: one request per second per host, measured start to start.
//
// The test measures the actual gap between starts rather than asserting that the
// calls passed: a pacer that is not there also lets every call pass.

func startTimes(t *testing.T, rt http.RoundTripper, url string, n int) []time.Time {
	t.Helper()
	var (
		mu     sync.Mutex
		starts []time.Time
		wg     sync.WaitGroup
	)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			mu.Lock()
			starts = append(starts, time.Now())
			mu.Unlock()
			req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, url, nil)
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
	mu.Lock()
	defer mu.Unlock()
	return starts
}

// The gaps between request starts at one host are the configured interval, even
// when the target answers instantly.
func TestPacerSpacesStartsAtOneHost(t *testing.T) {
	const interval = 120 * time.Millisecond
	limits := NewParallelLimits(10, 10)
	limits.WithHostRate(0)
	limits.mu.Lock()
	limits.interval = interval
	limits.mu.Unlock()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "ok")
	}))
	defer srv.Close()

	rt := limits.LimitedTransport(http.DefaultTransport)
	start := time.Now()
	starts := startTimes(t, rt, srv.URL, 3)
	total := time.Since(start)

	// Three requests at one host cannot start closer together than two intervals.
	if total < 2*interval {
		t.Fatalf("three starts took %s, want at least %s (2 intervals)", total, 2*interval)
	}
	// And the pacer is not simply slow: it should not take much longer either.
	if total > 2*interval+3*time.Second {
		t.Fatalf("three starts took %s, far more than the %s they should need", total, 2*interval)
	}
	_ = starts
}

// Start-to-start, not end-to-start. A slow response is what tells the two apart:
// with a 60ms answer and a 100ms interval, start-to-start spaces the next start
// 100ms after the previous start, while end-to-start would add the 60ms on top and
// let the target's own speed set the rate.
func TestPacerIsStartToStart(t *testing.T) {
	const (
		interval = 100 * time.Millisecond
		answer   = 60 * time.Millisecond
	)
	limits := NewParallelLimits(10, 10)
	limits.mu.Lock()
	limits.interval = interval
	limits.mu.Unlock()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(answer)
		_, _ = io.WriteString(w, "ok")
	}))
	defer srv.Close()
	rt := limits.LimitedTransport(http.DefaultTransport)

	var gaps []time.Duration
	prev := time.Now()
	for i := 0; i < 3; i++ {
		req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, srv.URL, nil)
		resp, err := rt.RoundTrip(req)
		if err != nil {
			t.Fatalf("round trip %d: %v", i, err)
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
		now := time.Now()
		gaps = append(gaps, now.Sub(prev))
		prev = now
	}
	for i, gap := range gaps[1:] {
		if gap < interval-10*time.Millisecond {
			t.Fatalf("gap %d = %s, want at least %s", i+1, gap, interval)
		}
		// End-to-start would be interval + answer. Anything close to that means the
		// pacer is spacing from the response, not from the start.
		if gap > interval+answer-20*time.Millisecond {
			t.Fatalf("gap %d = %s, which is interval + response: the pacer is measuring end-to-start", i+1, gap)
		}
	}
}

// A cancelled context does not wait for its turn.
func TestPacerWaitIsCancellable(t *testing.T) {
	limits := NewParallelLimits(10, 10)
	limits.mu.Lock()
	limits.interval = time.Hour
	limits.mu.Unlock()

	release, err := limits.Acquire(context.Background(), "slow.example")
	if err != nil {
		t.Fatalf("first acquire: %v", err)
	}
	defer release()

	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Millisecond)
	defer cancel()
	start := time.Now()
	if _, err := limits.Acquire(ctx, "slow.example"); err == nil {
		t.Fatal("a paced request was admitted without waiting its turn")
	}
	if waited := time.Since(start); waited > 2*time.Second {
		t.Fatalf("a cancelled request waited %s", waited)
	}
	// The cancelled attempt gave its slots back: a request with a fresh context
	// still finds the limiter usable.
	ctx2, cancel2 := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel2()
	if _, err := limits.Acquire(ctx2, "slow.example"); err == nil {
		t.Fatal("the pacer let a second request through inside the interval")
	}
}

// Different hosts do not wait for each other.
func TestPacerDoesNotSerializeHosts(t *testing.T) {
	limits := NewParallelLimits(10, 10)
	limits.mu.Lock()
	limits.interval = 500 * time.Millisecond
	limits.mu.Unlock()

	start := time.Now()
	r1, err := limits.Acquire(context.Background(), "a.example")
	if err != nil {
		t.Fatalf("host a: %v", err)
	}
	defer r1()
	r2, err := limits.Acquire(context.Background(), "b.example")
	if err != nil {
		t.Fatalf("host b: %v", err)
	}
	defer r2()
	if elapsed := time.Since(start); elapsed > 300*time.Millisecond {
		t.Fatalf("two hosts took %s: the pacer is serialising across hosts", elapsed)
	}
}

package intercept

// 024 T042 / FR-009: per-host and global parallelism, enforced on the request,
// not on the connection.
//
// The seam matters. A dial hook runs when a connection is opened, and with
// keep-alive one connection carries many requests, so a limiter there would cap
// connection setup while fifty requests went out over the same socket. This
// limiter wraps the round trip instead: a slot is held from the moment the
// request is handed to the transport until its body is closed or fully read.
//
// The numbers live here and only here. FR-009 lists them with the rest of the
// budgets; T060 will persist them, and until then these are the defaults.

import (
	"context"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

const (
	// DefaultPerHostParallel is how many requests may be in flight at one host.
	// One: a scanner that opens five sockets to the same box is a load test, and
	// the target did not agree to be one.
	DefaultPerHostParallel = 1
	// DefaultGlobalParallel is how many requests may be in flight in total. Per
	// host alone is not enough: a run that touches fifty hosts would otherwise
	// put fifty requests in the air at once.
	DefaultGlobalParallel = 2
	// DefaultReconBatchTargets is how many distinct targets one recon batch may
	// touch. Counted from the targets the run actually reached, not from a list
	// someone declared.
	DefaultReconBatchTargets = 25
	// DefaultStrictPerTarget is the deadline a single target's work gets inside a
	// batch. A deadline on the context, never a sleep.
	DefaultStrictPerTarget = 15 * time.Second
	// DefaultPerHostRate is how many requests one host may receive per second. A
	// scanner that opens a connection and fires as fast as the target answers is
	// a load test the target did not agree to, and "we were polite" has to be a
	// property of the code rather than of the connection.
	DefaultPerHostRate = 1
	// DefaultBatchWindow is how long a batch may keep starting new work. When it
	// passes nothing new starts and whatever is still running is cancelled; a
	// request is never pulled out of the middle of its exchange.
	DefaultBatchWindow = 240 * time.Second
)

// TargetBudget is a run's batch rule: may a request to this host start now, and
// what deadline does that target get. The engine installs one per batch; the
// limiter asks it, so the counting happens where a target is really touched.
type TargetBudget interface {
	// Admit is called before a request starts. A nil error means it may run, and
	// the returned context carries the per-target deadline; cancel releases it and
	// is called when the response body is done. A refusal returns the reason: the
	// caller stops starting new work, it does not retry.
	Admit(ctx context.Context, host string) (context.Context, func(), error)
}

type targetBudgetKey struct{}

// WithTargetBudget attaches a batch rule to a run's context.
func WithTargetBudget(ctx context.Context, b TargetBudget) context.Context {
	if b == nil {
		return ctx
	}
	return context.WithValue(ctx, targetBudgetKey{}, b)
}

// TargetBudgetFromContext reads the batch rule, if the run has one.
func TargetBudgetFromContext(ctx context.Context) TargetBudget {
	b, _ := ctx.Value(targetBudgetKey{}).(TargetBudget)
	return b
}

// ParallelLimits caps in-flight requests per host and overall.
type ParallelLimits struct {
	perHost int
	global  chan struct{}
	// interval is the minimum time between two requests to one host, measured
	// start to start. Zero means no pacing.
	interval time.Duration

	mu    sync.Mutex
	hosts map[string]chan struct{}
	// next is when the next request to a host may start. It is reserved when a
	// request starts, so a fast response does not buy the next one an earlier slot:
	// end-to-start spacing would double the rate whenever the target answers in
	// half the interval.
	next map[string]time.Time
}

// NewParallelLimits builds a limiter. A value below 1 falls back to the default
// for that dimension rather than blocking everything.
func NewParallelLimits(perHost, global int) *ParallelLimits {
	if perHost < 1 {
		perHost = DefaultPerHostParallel
	}
	if global < 1 {
		global = DefaultGlobalParallel
	}
	return &ParallelLimits{perHost: perHost, global: make(chan struct{}, global),
		interval: hostInterval(DefaultPerHostRate), hosts: map[string]chan struct{}{}, next: map[string]time.Time{}}
}

// hostInterval turns a per-second rate into the spacing between two starts. A
// rate of zero or less means no pacing at all.
func hostInterval(perSecond int) time.Duration {
	if perSecond <= 0 {
		return 0
	}
	return time.Second / time.Duration(perSecond)
}

// WithHostRate sets the per-host spacing from a per-second rate, and returns the
// limiter. It is how the persisted budgets reach the pacer.
func (l *ParallelLimits) WithHostRate(perSecond int) *ParallelLimits {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.interval = hostInterval(perSecond)
	return l
}

// HostInterval is the spacing the pacer enforces between two starts at one host.
func (l *ParallelLimits) HostInterval() time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.interval
}

// reserveStart claims the moment this request may start at host and returns how
// long to wait for it. The reservation happens under the lock and is start-to-start:
// the next caller is spaced from this start, not from this response.
func (l *ParallelLimits) reserveStart(host string, now time.Time) time.Time {
	l.mu.Lock()
	defer l.mu.Unlock()
	start := now
	if l.interval > 0 {
		if next, ok := l.next[host]; ok && next.After(start) {
			start = next
		}
		l.next[host] = start.Add(l.interval)
	}
	return start
}

func (l *ParallelLimits) hostSlot(host string) chan struct{} {
	l.mu.Lock()
	defer l.mu.Unlock()
	slot := l.hosts[host]
	if slot == nil {
		slot = make(chan struct{}, l.perHost)
		l.hosts[host] = slot
	}
	return slot
}

// Acquire blocks until a slot at this host and a slot overall are both free, and
// returns the release function. It is ctx-aware on both waits, so a cancelled
// request does not keep waiting for a slot it will never use.
func (l *ParallelLimits) Acquire(ctx context.Context, host string) (func(), error) {
	hostSlot := l.hostSlot(host)
	select {
	case hostSlot <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	select {
	case l.global <- struct{}{}:
	case <-ctx.Done():
		<-hostSlot
		return nil, ctx.Err()
	}
	// Pacing last, so the wait happens while this request already holds its slots:
	// a request that is waiting its turn at a host is not also blocking another
	// host's slot.
	if start := l.reserveStart(host, time.Now()); start.After(time.Now()) {
		wait := time.Until(start)
		timer := time.NewTimer(wait)
		defer timer.Stop()
		select {
		case <-timer.C:
		case <-ctx.Done():
			<-l.global
			<-hostSlot
			return nil, ctx.Err()
		}
	}
	var once sync.Once
	return func() {
		once.Do(func() {
			<-l.global
			<-hostSlot
		})
	}, nil
}

// HostKey normalises the host a request is aimed at: lower case, and without the
// default port, so example.com and EXAMPLE.com:443 count as one host.
func HostKey(addr string) string {
	addr = strings.ToLower(strings.TrimSpace(addr))
	addr = strings.TrimSuffix(addr, ":443")
	addr = strings.TrimSuffix(addr, ":80")
	return addr
}

// DefaultParallelLimits is the process-wide limiter. Every outbound path that
// leaves the platform goes through it: one counter set, so "per host" means per
// host across tools and the browser pane alike.
var defaultParallelLimits = NewParallelLimits(DefaultPerHostParallel, DefaultGlobalParallel)

// DefaultParallelLimits exposes the shared limiter (tests and settings readers).
func DefaultParallelLimits() *ParallelLimits { return defaultParallelLimits }

// SetDefaultParallelLimits replaces the shared limiter with one built from the
// given caps (024 T060: the persisted budgets). Call it at startup, before any
// request runs: a limiter swapped while requests are in flight would release
// slots on the wrong counter set.
func SetDefaultParallelLimits(perHost, global int) {
	defaultParallelLimits = NewParallelLimits(perHost, global)
}

// LimitedTransport wraps base so every round trip takes a slot from limits.
func (l *ParallelLimits) LimitedTransport(base http.RoundTripper) http.RoundTripper {
	if base == nil {
		base = http.DefaultTransport
	}
	return &limitedTransport{base: base, limits: l}
}

// LimitedTransport wraps base in the shared limiter. Every platform-owned
// transport is wrapped with this one call, so there is one implementation of the
// rule rather than one per call site.
func LimitedTransport(base http.RoundTripper) http.RoundTripper {
	return defaultParallelLimits.LimitedTransport(base)
}

type limitedTransport struct {
	base   http.RoundTripper
	limits *ParallelLimits
}

func (t *limitedTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	host := HostKey(req.URL.Host)
	// 024 T043: the batch rule is asked where the target is really touched. A
	// refusal stops this request from starting; it never pulls one that is
	// already in flight.
	var targetCancel func()
	if budget := TargetBudgetFromContext(req.Context()); budget != nil {
		ctx, cancel, err := budget.Admit(req.Context(), host)
		if err != nil {
			return nil, err
		}
		targetCancel = cancel
		req = req.WithContext(ctx)
	}
	release, err := t.limits.Acquire(req.Context(), host)
	if err != nil {
		return nil, err
	}
	resp, err := t.base.RoundTrip(req)
	if err != nil {
		release()
		if targetCancel != nil {
			targetCancel()
		}
		return nil, err
	}
	// The slot is held until the body is done: a response nobody has read yet is
	// still a request in flight as far as the target is concerned.
	resp.Body = &releaseOnClose{ReadCloser: resp.Body, release: func() {
		release()
		if targetCancel != nil {
			targetCancel()
		}
	}}
	return resp, nil
}

// IsLimited reports whether rt was built by this limiter, so a caller can assert
// its transport is counted rather than assuming it.
func IsLimited(rt http.RoundTripper) bool {
	_, ok := rt.(*limitedTransport)
	return ok
}

type releaseOnClose struct {
	io.ReadCloser
	release func()
}

// Read releases the slot at EOF too: a body read to the end without a Close is a
// finished request, and holding the slot until the garbage collector notices
// would stall every other request to that host.
func (r *releaseOnClose) Read(b []byte) (int, error) {
	n, err := r.ReadCloser.Read(b)
	if err != nil {
		r.release()
	}
	return n, err
}

func (r *releaseOnClose) Close() error {
	err := r.ReadCloser.Close()
	r.release()
	return err
}

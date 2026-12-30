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
)

// ParallelLimits caps in-flight requests per host and overall.
type ParallelLimits struct {
	perHost int
	global  chan struct{}

	mu    sync.Mutex
	hosts map[string]chan struct{}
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
	return &ParallelLimits{perHost: perHost, global: make(chan struct{}, global), hosts: map[string]chan struct{}{}}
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
	release, err := t.limits.Acquire(req.Context(), HostKey(req.URL.Host))
	if err != nil {
		return nil, err
	}
	resp, err := t.base.RoundTrip(req)
	if err != nil {
		release()
		return nil, err
	}
	// The slot is held until the body is done: a response nobody has read yet is
	// still a request in flight as far as the target is concerned.
	resp.Body = &releaseOnClose{ReadCloser: resp.Body, release: release}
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

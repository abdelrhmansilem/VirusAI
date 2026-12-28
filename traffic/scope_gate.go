package traffic

import (
	"encoding/json"
	"fmt"
	"html"
	"log"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"

	mproxy "github.com/lqqyt2423/go-mitmproxy/proxy"
)

// ScopeLoader answers whether a host may be proxied for the current task.
// allowed=false with a non-empty reason is an explicit refusal (no active task,
// empty scope, host out of scope); err != nil means the check itself failed.
// Both are fail closed — the gate denies either way. reason and err must be
// short and must never contain request URLs, query strings or credentials.
type ScopeLoader func(host string) (allowed bool, reason string, err error)

// ScopeLoaderWithTask answers whether a host may be proxied for a given task hint
// (or the active task if taskHint is empty).
type ScopeLoaderWithTask func(host string, taskHint string) (allowed bool, reason string, err error)

// ScopeExempt reports whether an exact host:port authority is an engine-owned
// endpoint (the proxy's own loopback address) or a configured LLM host. It must
// match exactly — never by suffix, wildcard or subnet — so it cannot open a hole
// in the scope boundary. Nil means no exemptions.
type ScopeExempt func(authority string) bool

// scopeGate is a go-mitmproxy addon that short-circuits any request the current
// task's declared scope does not admit. It runs in Requestheaders, before the
// request body is read and before the upstream is dialed, so an out-of-scope
// request never reaches its target (attacker.go replies directly on a non-nil
// f.Response and returns).
//
// There is deliberately no shared state with the AI-side target gate: this is a
// proxy-level boundary with its own injected loader. The loader and exemption
// closure are set by the server after Open but before Start, so once the proxy is
// listening every request is decided by the loader — which denies when there is
// no active task, an empty scope, or a load error. With no loader the gate is
// inert (only reachable from recorder unit tests that never start the app).
type scopeGate struct {
	mproxy.BaseAddon
	// t links the gate to the recording Traffic so an allowed flow's task
	// attribution reaches record(); nil keeps the gate usable standalone in tests.
	t              *Traffic
	loader         ScopeLoader
	loaderWithTask ScopeLoaderWithTask
	exempt         ScopeExempt
	blocked        atomic.Int64
	lastReason     atomic.Value // string
}

// ScopeStats is the small, privacy-safe counter set exposed to the operator
// UI. It intentionally has no URL, headers, or request body: the detailed
// reason belongs in a local client error, not an API poll response.
type ScopeStats struct {
	Blocked         int64  `json:"blocked"`
	LastBlockReason string `json:"last_block_reason,omitempty"`
}

func (g *scopeGate) SetLoader(l ScopeLoader)                 { g.loader = l }
func (g *scopeGate) SetLoaderWithTask(l ScopeLoaderWithTask) { g.loaderWithTask = l }
func (g *scopeGate) SetExempt(e ScopeExempt)                 { g.exempt = e }

// annotateFlow records the flow's task attribution (015) so the recording sink
// can stamp exchanges with the producing task. Called for every flow that is
// allowed through (or exempt), with the parsed id, or 0 when the request carries
// no usable attribution.
func (g *scopeGate) annotateFlow(f *mproxy.Flow, taskID int64) {
	if g.t == nil || f == nil {
		return
	}
	if taskID > 0 {
		g.t.flowTasks.Store(f, taskID)
	}
}

// ClientConnected forces lazy upstream dialing. With the library default
// (UpstreamCert=true) go-mitmproxy opens a TLS connection to the target to fetch
// its certificate before Requestheaders runs — that would contact an out-of-scope
// host even though the request is about to be denied. Lazy dialing defers the
// upstream connection until after the scope decision (see entry.go:
// httpsDialLazyAttack). This is the pattern the library documents for addons that
// generate a response directly instead of forwarding (examples/close-conn).
func (g *scopeGate) ClientConnected(c *mproxy.ClientConn) {
	c.UpstreamCert = false
}

// Requestheaders is the enforcement point. On a denial it installs a 403
// response, which makes go-mitmproxy reply to the client immediately and skip the
// upstream dial and the recording sink's Response hook.
func (g *scopeGate) Requestheaders(f *mproxy.Flow) {
	// Strip internal task routing headers at the very top, before ANY early
	// return (denial, exempt, unconfigured gate). In particular the exempt path
	// is a real target — a configured LLM host or the proxy loopback — and must
	// never receive a sink-set task header or have it captured by the recording
	// sink. Read the hint first: the loader still needs it to key the decision.
	taskHint := ""
	if f != nil && f.Request != nil && f.Request.Header != nil {
		taskHint = f.Request.Header.Get("X-VirusAI-Task")
		if taskHint == "" {
			taskHint = f.Request.Header.Get("X-Task-ID")
		}
		f.Request.Header.Del("X-VirusAI-Task")
		f.Request.Header.Del("X-Task-ID")
	}
	// Attribution (015): keep the parsed task id for the recording sink before
	// any control path continues. Denied flows never reach record(), so they
	// need none.
	g.annotateFlow(f, parseTaskHint(taskHint))

	host, authority, ok := flowAuthority(f)
	if !ok {
		g.deny(f, "missing request host")
		log.Printf("[scope] denied <unknown>: missing request host")
		return
	}
	if g.exempt != nil && g.exempt(authority) {
		return
	}
	if g.loader == nil && g.loaderWithTask == nil {
		// Gate not configured yet. The server always injects the loader before
		// Start(), so no proxied request in the running app reaches this branch;
		// it exists only so recorder unit tests that call Open() directly (with no
		// server/manager) still exercise the recording path unbothered.
		return
	}

	var allowed bool
	var reason string
	var err error

	if g.loaderWithTask != nil {
		allowed, reason, err = g.loaderWithTask(host, taskHint)
	} else {
		allowed, reason, err = g.loader(host)
	}
	if err != nil {
		g.deny(f, "scope check failed")
		log.Printf("[scope] denied %s: scope check failed: %v", host, err)
		return
	}
	if !allowed {
		if reason == "" {
			reason = "host not in task scope"
		}
		g.deny(f, reason)
		log.Printf("[scope] denied %s: %s", host, reason)
		return
	}
}

// parseTaskHint converts a routing-header task hint ("12") into its id. Non-numeric
// or non-positive hints yield 0 (unattributed).
func parseTaskHint(hint string) int64 {
	hint = strings.TrimSpace(hint)
	if hint == "" {
		return 0
	}
	id, err := strconv.ParseInt(hint, 10, 64)
	if err != nil || id <= 0 {
		return 0
	}
	return id
}

// deny installs an actionable 403. The response matches the caller's expected
// representation: browsers receive a compact HTML page, while API clients get
// JSON with a remediation hint. Only the reason and (in the log line, emitted
// by Requestheaders) the bare host are used — never the full URL, headers or
// body, which may carry tokens or credentials.
func (g *scopeGate) deny(f *mproxy.Flow, reason string) {
	g.recordBlock(reason)
	h := make(http.Header)
	accept := ""
	if f != nil && f.Request != nil {
		accept = f.Request.Header.Get("Accept")
	}
	if strings.Contains(strings.ToLower(accept), "text/html") {
		h.Set("Content-Type", "text/html; charset=utf-8")
		body := fmt.Sprintf("<!doctype html><title>Blocked by VirusAI</title><h1>Request blocked by scope gate</h1><p>%s</p><p>Select the correct task and add the host to its approved scope before retrying.</p>", html.EscapeString(reason))
		f.Response = &mproxy.Response{StatusCode: http.StatusForbidden, Header: h, Body: []byte(body)}
		return
	}
	h.Set("Content-Type", "application/json; charset=utf-8")
	body, _ := json.Marshal(map[string]string{
		"error":       "scope_blocked",
		"reason":      reason,
		"remediation": "Select the correct task and add the host to its approved scope before retrying.",
	})
	f.Response = &mproxy.Response{
		StatusCode: http.StatusForbidden,
		Header:     h,
		Body:       body,
	}
}

func (g *scopeGate) recordBlock(reason string) {
	g.blocked.Add(1)
	g.lastReason.Store(reason)
}

func (g *scopeGate) stats() ScopeStats {
	stats := ScopeStats{Blocked: g.blocked.Load()}
	if reason, ok := g.lastReason.Load().(string); ok {
		stats.LastBlockReason = reason
	}
	return stats
}

// flowAuthority returns the lowercase bare host and its exact host:port
// authority. A missing port is resolved from the scheme so an exemption always
// compares complete host:port pairs (https/wss → 443, everything else → 80).
func flowAuthority(f *mproxy.Flow) (host, authority string, ok bool) {
	if f == nil || f.Request == nil || f.Request.URL == nil {
		return "", "", false
	}
	host = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(f.Request.URL.Hostname()), "."))
	if host == "" {
		return "", "", false
	}
	port := f.Request.URL.Port()
	if port == "" {
		switch strings.ToLower(f.Request.URL.Scheme) {
		case "https", "wss":
			port = "443"
		default:
			port = "80"
		}
	}
	return host, net.JoinHostPort(host, port), true
}

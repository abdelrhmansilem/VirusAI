package traffic

import (
	"errors"
	"net"
	"net/http"
	"strings"

	"github.com/abdelrhmansilem/virusai/egress"
)

// errAttributionRequired is what the proxy-auth hook returns for a request that
// carries no attribution marker. go-mitmproxy answers it with
// `407 Proxy Authentication Required` plus `Proxy-Authenticate: Basic`, which is
// the only shape that makes a Chromium client retry the request with
// Proxy-Authorization (a plain 403 does not: Chromium never invents credentials
// for a proxy that did not challenge it).
var errAttributionRequired = errors.New("proxy attribution required: select a task in the Proxy workbench")

// EnableAttributionChallenge installs the proxy-auth hook. Without it a
// Chromium client cannot attribute its traffic at all: the browser can only
// learn that the proxy wants credentials from a 407 challenge, and Electron
// answers that challenge with the pace marker (desktop/src/main/proxy-auth.ts).
//
// The hook is the pre-gate half of the same fail-closed rule, not an
// alternative to it: it admits exactly the connections that carry the pace
// marker (or that address an exempt engine-owned endpoint) and refuses
// everything else, so an unanswered challenge still ends un-attributed and the
// scope gate still denies it. It never consults the active task.
//
// The server calls it once the scope loader and exemptions are injected. It is
// deliberately not part of Open(): a recording proxy used without a scope gate
// (unit tests, the recorder alone) must keep accepting unmarked requests.
func (t *Traffic) EnableAttributionChallenge() {
	if t == nil || t.proxy == nil {
		return
	}
	t.proxy.SetAuthProxy(t.attributionChallenge)
}

// attributionChallenge is the proxy-auth hook itself. It runs for every request
// the proxy receives, CONNECT included, before the tunnel is opened and before
// the scope gate sees anything.
func (t *Traffic) attributionChallenge(_ http.ResponseWriter, req *http.Request) (bool, error) {
	if req == nil {
		return false, errAttributionRequired
	}
	if egress.IsPaceMarker(req.Header.Get("Proxy-Authorization")) {
		return true, nil
	}
	g := t.scopeGate
	if g == nil {
		return false, errAttributionRequired
	}
	// Engine-owned endpoints (the engine's own loopback API, configured LLM
	// hosts) are reached without a task, exactly as the gate exempts them.
	if authority := requestAuthority(req); authority != "" && g.exempts(authority) {
		return true, nil
	}
	// Counted like a gate refusal so the operator UI shows the refusal that
	// actually happened: the client never identified itself.
	g.recordBlock("no task attribution")
	return false, errAttributionRequired
}

// exempts reports whether authority is one of the injected exemptions.
func (g *scopeGate) exempts(authority string) bool {
	return g != nil && g.exempt != nil && authority != "" && g.exempt(authority)
}

// requestAuthority returns the lowercase host:port a proxy request addresses.
// CONNECT carries the authority in Host; a plain proxied request carries it in
// the absolute URL. A missing port is resolved from the scheme, matching
// flowAuthority so an exemption compares complete host:port pairs.
func requestAuthority(req *http.Request) string {
	if req == nil {
		return ""
	}
	hostport := strings.TrimSpace(req.Host)
	scheme := ""
	if req.URL != nil {
		scheme = strings.ToLower(req.URL.Scheme)
		if h := strings.TrimSpace(req.URL.Host); h != "" {
			hostport = h
		}
	}
	host, port, err := net.SplitHostPort(hostport)
	if err != nil {
		host, port = hostport, ""
	}
	host = strings.ToLower(strings.TrimSuffix(strings.Trim(host, "[]"), "."))
	if host == "" {
		return ""
	}
	if port == "" {
		switch scheme {
		case "https", "wss":
			port = "443"
		default:
			port = "80"
		}
	}
	return net.JoinHostPort(host, port)
}

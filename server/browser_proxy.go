package server

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/abdelrhmansilem/virusai/intercept"
)

// browserProxyView proxies an arbitrary target URL for the web app's Security Browser iframe.
// It strips framing blockers (X-Frame-Options, Content-Security-Policy frame-ancestors, COOP)
// and injects a <base href="..."> tag + client-side request interceptors so relative assets,
// fonts, APIs, and links load seamlessly without CORS or navigation crashes.
//
// Security hardening (FR-SH-001..FR-SH-007):
//   - JWT tokens are NEVER embedded in proxied HTML, injected scripts, or iframe URLs.
//   - Strict scheme enforcement (http/https only).
//   - SSRF protection via intercept.IsBlockedOrPrivate (RFC1918, loopback, link-local, cloud metadata).
//   - DNS pre-resolution validation + net.Dialer.Control IP check preventing DNS rebinding.
//   - All redirect hops are validated.
//   - TLS validation enforced; proxy CA loaded into RootCAs when proxied=1; InsecureSkipVerify removed.
func (s *Server) browserProxyView(w http.ResponseWriter, r *http.Request) {
	// Security (FR-SH-003): every response of this handler is sandboxed. The CSP
	// sandbox directive gives the document an opaque origin even when it is
	// opened as a top-level page (window.open or a pasted proxy-view URL), so
	// target JS can never read engine-origin credentials or reach /api/* and
	// the PTY WebSocket same-origin. The iframe's own sandbox attribute does
	// not cover the top-level case; the resource itself must. no-referrer and
	// nosniff apply to the landing and error pages too, not only proxied HTML.
	w.Header().Set("Content-Security-Policy", "sandbox allow-scripts allow-forms allow-popups allow-modals")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Content-Type-Options", "nosniff")

	serverScheme := "http"
	if r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https" {
		serverScheme = "https"
	}
	proxyRoot := fmt.Sprintf("%s://%s", serverScheme, r.Host)

	rawTarget := strings.TrimSpace(r.URL.Query().Get("url"))
	if rawTarget == "" {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		fmt.Fprint(w, `<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<title>VirusAI Security Browser</title>
<style>
  body {
    margin: 0; padding: 40px 24px; background: #0B0B0C; color: #E4E4E7;
    font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, monospace;
    display: flex; flex-direction: column; align-items: center; justify-content: center; min-height: 80vh;
  }
  .card {
    max-width: 580px; width: 100%; text-align: center; background: #121316;
    border: 1px solid rgba(255,255,255,0.08); border-radius: 12px; padding: 32px 24px;
    box-shadow: 0 12px 32px rgba(0,0,0,0.5);
  }
  h2 { color: #C8102E; margin: 0 0 8px; font-size: 20px; font-weight: 700; letter-spacing: 0.5px; }
  p { color: #8A8D93; font-size: 13px; margin: 0 0 24px; }
  .form { display: flex; gap: 8px; margin-bottom: 24px; }
  input {
    flex: 1; background: #08080A; border: 1px solid #27272A; border-radius: 6px;
    padding: 10px 14px; color: #fff; font-family: monospace; font-size: 13px; outline: none;
  }
  input:focus { border-color: #C8102E; box-shadow: 0 0 0 1px #C8102E; }
  button {
    background: #C8102E; color: white; border: none; border-radius: 6px;
    padding: 10px 18px; font-weight: 600; font-size: 13px; cursor: pointer; transition: background 0.15s;
  }
  button:hover { background: #A00D24; }
  .shortcuts { display: flex; flex-wrap: wrap; gap: 8px; justify-content: center; }
  .chip {
    background: rgba(255,255,255,0.04); border: 1px solid rgba(255,255,255,0.08);
    border-radius: 6px; padding: 6px 12px; font-size: 12px; color: #A1A1AA; cursor: pointer;
    text-decoration: none; font-family: monospace; transition: all 0.15s;
  }
  .chip:hover { background: rgba(200,16,46,0.15); border-color: rgba(200,16,46,0.4); color: #fff; }
</style>
</head>
<body>
<div class="card">
  <h2>VirusAI Security Browser</h2>
  <p>Enter a target URL or select a shortcut to begin inspection.</p>
`)
		fmt.Fprintf(w, `  <form class="form" onsubmit="event.preventDefault(); var v=document.getElementById('target').value.trim(); if(v){ if(!/^https?:\\/\\//i.test(v)) v='https://'+v; try{window.parent.postMessage({type:'virusai-browser-navigate',url:v},'%s');}catch(e){} window.location.href='%s/api/browser/proxy-view?url='+encodeURIComponent(v); }">
    <input id="target" type="text" placeholder="https://example.com or domain.com" autofocus autocomplete="off" />
    <button type="submit">Browse</button>
  </form>
  <div class="shortcuts">
    <a class="chip" href="%s/api/browser/proxy-view?url=https%%3A%%2F%%2Fhttpbin.org" onclick="try{window.parent.postMessage({type:'virusai-browser-navigate',url:'https://httpbin.org'},'%s');}catch(e){}">HTTPBin (Testing)</a>
    <a class="chip" href="%s/api/browser/proxy-view?url=https%%3A%%2F%%2Fowasp.org" onclick="try{window.parent.postMessage({type:'virusai-browser-navigate',url:'https://owasp.org'},'%s');}catch(e){}">OWASP</a>
    <a class="chip" href="%s/api/browser/proxy-view?url=https%%3A%%2F%%2Fportswigger.net" onclick="try{window.parent.postMessage({type:'virusai-browser-navigate',url:'https://portswigger.net'},'%s');}catch(e){}">PortSwigger</a>
  </div>
</div>
</body>
</html>`, proxyRoot, proxyRoot, proxyRoot, proxyRoot, proxyRoot, proxyRoot, proxyRoot, proxyRoot)
		return
	}

	if !strings.HasPrefix(rawTarget, "http://") && !strings.HasPrefix(rawTarget, "https://") {
		rawTarget = "https://" + rawTarget
	}

	parsed, err := url.Parse(rawTarget)
	if err != nil || parsed.Host == "" {
		writeErr(w, http.StatusBadRequest, "invalid target URL")
		return
	}

	// Security: Only http and https schemes are permitted (FR-SH-006)
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		writeErr(w, http.StatusBadRequest, "scheme must be http or https")
		return
	}

	// Security: Validate target host and prevent SSRF to loopback, private RFC1918, and cloud metadata (FR-SH-004, FR-SH-005)
	if err := validateTargetHost(r.Context(), parsed.Hostname()); err != nil {
		writeErr(w, http.StatusForbidden, err.Error())
		return
	}

	// Always route through the recording proxy when active so the task scope
	// gate is enforced on every request and redirect hop (cwe-918). Callers may
	// not bypass scope enforcement by omitting ?proxied=1 or passing ?proxied=0.
	isProxied := s.m != nil && s.m.ProxyAddr() != ""

	// Dialer with Control callback ensuring the actual socket connects to an allowed IP (FR-SH-005)
	dialer := &net.Dialer{
		Timeout: 10 * time.Second,
		Control: func(network, address string, c syscall.RawConn) error {
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				host = address
			}
			if intercept.IsBlockedOrPrivate(host) {
				return fmt.Errorf("connection to forbidden address %s is refused", host)
			}
			return nil
		},
	}

	transport := &http.Transport{
		DialContext: dialer.DialContext,
	}

	// TLS Configuration: InsecureSkipVerify removed (FR-SH-007).
	// When using recording proxy, trust proxy CA cert. The recording proxy's
	// actual address comes from the manager (the engine's -proxy flag, which
	// the desktop rewrites when its configured port collides) — never the
	// default port literal, which breaks proxied browsing whenever 8791 is
	// taken by another process (P1-1).
	if isProxied {
		proxyAddr := "127.0.0.1:8791"
		if s.m != nil {
			if addr := s.m.ProxyAddr(); addr != "" {
				proxyAddr = addr
			}
		}
		proxyURL, err := url.Parse("http://" + proxyAddr)
		if err == nil {
			transport.Proxy = http.ProxyURL(proxyURL)
		}
		if s.m != nil {
			caFile := s.m.ProxyCACert()
			if caFile != "" {
				if pem, err := os.ReadFile(caFile); err == nil {
					pool := x509.NewCertPool()
					if pool.AppendCertsFromPEM(pem) {
						transport.TLSClientConfig = &tls.Config{RootCAs: pool}
					}
				}
			}
		}
	}

	client := &http.Client{
		Transport: browserTransport(transport),
		Timeout:   30 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 10 {
				return fmt.Errorf("stopped after 10 redirects")
			}
			if req.URL.Scheme != "http" && req.URL.Scheme != "https" {
				return fmt.Errorf("redirect to forbidden scheme %s", req.URL.Scheme)
			}
			if err := validateTargetHost(req.Context(), req.URL.Hostname()); err != nil {
				return fmt.Errorf("redirect to forbidden address %s: %w", req.URL.Hostname(), err)
			}
			return nil
		},
	}

	req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, rawTarget, nil)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}

	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36 VirusAI/2.2")
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,image/avif,image/webp,*/*;q=0.8")
	req.Header.Set("Accept-Language", "en-US,en;q=0.9")

	resp, err := client.Do(req)
	if err != nil {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusBadGateway)
		fmt.Fprintf(w, `<div style="font-family: monospace; padding: 24px; color: #ff6b81; background: #0B0B0C; height: 100vh; box-sizing: border-box;">
			<h3 style="color: #C8102E; margin-top: 0;">VirusAI Security Gateway</h3>
			<p>Failed to connect to: <strong style="color: #fff;">%s</strong></p>
			<pre style="background: #111215; padding: 12px; border: 1px solid rgba(255,255,255,0.1); border-radius: 4px; color: #8A8D93; white-space: pre-wrap;">%s</pre>
		</div>`, safeHTML(rawTarget), safeHTML(err.Error()))
		return
	}
	defer resp.Body.Close()

	// Fail-closed enforcement: if proxy blocked target as out-of-scope, maintain block
	if resp.StatusCode == http.StatusForbidden && isProxied {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusForbidden)
		fmt.Fprintf(w, `<div style="font-family: monospace; padding: 24px; color: #ff6b81; background: #0B0B0C; height: 100vh; box-sizing: border-box;">
			<h3 style="color: #C8102E; margin-top: 0;">VirusAI Fail-Closed Scope Gate</h3>
			<p>Target is out of declared scope: <strong style="color: #fff;">%s</strong></p>
			<p style="color: #8A8D93;">Traffic to out-of-scope targets is strictly dropped to preserve authorization boundaries.</p>
		</div>`, safeHTML(rawTarget))
		return
	}

	// Copy headers, stripping framing restrictions and stale content length
	for k, vv := range resp.Header {
		lk := strings.ToLower(k)
		if lk == "x-frame-options" ||
			lk == "content-security-policy" ||
			lk == "content-security-policy-report-only" ||
			lk == "cross-origin-opener-policy" ||
			lk == "cross-origin-embedder-policy" ||
			lk == "cross-origin-resource-policy" ||
			lk == "content-length" {
			continue // Strip framing & cross-origin isolation restrictions
		}
		for _, v := range vv {
			w.Header().Add(k, v)
		}
	}

	// Strip framing blocker to allow preview within VirusAI
	w.Header().Del("X-Frame-Options")
	// no-referrer and nosniff are set at the top of the handler for every response

	contentType := resp.Header.Get("Content-Type")
	isHTML := strings.Contains(strings.ToLower(contentType), "text/html")

	if isHTML {
		bodyBytes, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
		if err != nil {
			w.WriteHeader(resp.StatusCode)
			return
		}

		targetOrigin := parsed.Scheme + "://" + parsed.Host
		interceptor := buildProxyInterceptor(targetOrigin, proxyRoot)

		bodyStr := string(bodyBytes)

		// Strip crossorigin attributes from link/preload tags so fonts/styles
		// don't trigger cross-origin preflight errors against the proxy. The
		// removals are attribute-shaped on purpose: a blanket replace of the
		// bare word corrupted every script/JSON string containing it (P2-1),
		// so "use-credentials" is removed per form instead of a catch-all.
		bodyStr = strings.ReplaceAll(bodyStr, "crossorigin=\"\"", "")
		bodyStr = strings.ReplaceAll(bodyStr, "crossorigin=\"anonymous\"", "")
		bodyStr = strings.ReplaceAll(bodyStr, "crossorigin='anonymous'", "")
		bodyStr = strings.ReplaceAll(bodyStr, "crossorigin=\"use-credentials\"", "")
		bodyStr = strings.ReplaceAll(bodyStr, "crossorigin='use-credentials'", "")

		// Inject interceptor after <head> or at start of HTML
		headIdx := strings.Index(strings.ToLower(bodyStr), "<head>")
		if headIdx != -1 {
			bodyStr = bodyStr[:headIdx+6] + "\n" + interceptor + "\n" + bodyStr[headIdx+6:]
		} else {
			headWithAttrs := strings.Index(strings.ToLower(bodyStr), "<head ")
			if headWithAttrs != -1 {
				endHead := strings.Index(bodyStr[headWithAttrs:], ">")
				if endHead != -1 {
					pos := headWithAttrs + endHead + 1
					bodyStr = bodyStr[:pos] + "\n" + interceptor + "\n" + bodyStr[pos:]
				} else {
					bodyStr = interceptor + "\n" + bodyStr
				}
			} else {
				bodyStr = interceptor + "\n" + bodyStr
			}
		}

		outBytes := []byte(bodyStr)
		w.Header().Set("Content-Length", strconv.Itoa(len(outBytes)))
		w.WriteHeader(resp.StatusCode)
		w.Write(outBytes)
	} else {
		w.WriteHeader(resp.StatusCode)
		io.Copy(w, resp.Body)
	}
}

func safeHTML(s string) string {
	s = strings.ReplaceAll(s, "&", "&amp;")
	s = strings.ReplaceAll(s, "<", "&lt;")
	s = strings.ReplaceAll(s, ">", "&gt;")
	s = strings.ReplaceAll(s, "\"", "&quot;")
	return s
}

// buildProxyInterceptor returns the client-side script injected into every
// proxied HTML page. targetOrigin is the target site's origin (for rewriting
// relative URLs) and proxyRoot is the engine's own origin — the postMessage
// target (P0-2): messages go to the app on the engine origin only, never to a
// wildcard listener. Extracted as a function so tests can scan the script for
// wildcard targets and leaked secrets (017 T07 scan style).
func buildProxyInterceptor(targetOrigin, proxyRoot string) string {
	return fmt.Sprintf(`
<base href="%s/">
<script>
(function() {
  var targetOrigin = "%s";
  var proxyRoot = "%s";
  var proxyBase = proxyRoot + "/api/browser/proxy-view?url=";

  function toProxy(u) {
    if (!u || typeof u !== 'string') return u;
    if (u.startsWith(proxyBase)) return u;
    if (u.startsWith(proxyRoot + '/api/browser/proxy-view')) return u;
    if (u.startsWith('/api/browser/proxy-view')) return proxyRoot + u;
    if (u.startsWith('/')) {
      return proxyBase + encodeURIComponent(targetOrigin + u);
    }
    if (u.startsWith('http://') || u.startsWith('https://')) {
      return proxyBase + encodeURIComponent(u);
    }
    return u;
  }

  // Intercept fetch
  if (window.fetch) {
    var origFetch = window.fetch;
    window.fetch = function(input, init) {
      if (typeof input === 'string') {
        input = toProxy(input);
      } else if (input && input.url) {
        input = new Request(toProxy(input.url), input);
      }
      return origFetch.call(this, input, init);
    };
  }

  // Intercept XMLHttpRequest
  if (window.XMLHttpRequest) {
    var origOpen = XMLHttpRequest.prototype.open;
    XMLHttpRequest.prototype.open = function(method, url, async, user, password) {
      return origOpen.call(this, method, toProxy(String(url)), async !== false, user, password);
    };
  }

  // Intercept history to sync with parent address bar
  try {
    var origPush = history.pushState;
    history.pushState = function(state, title, url) {
      if (typeof url === 'string') {
        var full = url.startsWith('/') ? targetOrigin + url : url;
        try { window.parent.postMessage({ type: 'virusai-browser-navigate', url: full }, proxyRoot); } catch(e) {}
        return origPush.call(this, state, title, toProxy(url));
      }
      return origPush.apply(this, arguments);
    };
    var origReplace = history.replaceState;
    history.replaceState = function(state, title, url) {
      if (typeof url === 'string') {
        var full = url.startsWith('/') ? targetOrigin + url : url;
        try { window.parent.postMessage({ type: 'virusai-browser-navigate', url: full }, proxyRoot); } catch(e) {}
        return origReplace.call(this, state, title, toProxy(url));
      }
      return origReplace.apply(this, arguments);
    };
  } catch(e) {}

  // Intercept link clicks
  document.addEventListener('click', function(e) {
    var a = e.target && e.target.closest ? e.target.closest('a') : null;
    if (!a || !a.href) return;
    var rawHref = a.getAttribute('href');
    if (!rawHref || rawHref.startsWith('#') || rawHref.startsWith('javascript:')) return;
    if (rawHref.startsWith('/') || rawHref.startsWith('http://') || rawHref.startsWith('https://')) {
      e.preventDefault();
      var full = rawHref.startsWith('/') ? targetOrigin + rawHref : rawHref;
      try { window.parent.postMessage({ type: 'virusai-browser-navigate', url: full }, proxyRoot); } catch(err) {}
      window.location.href = toProxy(full);
    }
  }, true);

  // Sync title to parent
  setInterval(function() {
    try {
      if (document.title) {
        window.parent.postMessage({ type: 'virusai-browser-title', title: document.title }, proxyRoot);
      }
    } catch(e) {}
  }, 700);
})();
</script>
`, targetOrigin, targetOrigin, proxyRoot)
}

// lookupHost resolves a hostname to its IP addresses. A package variable so
// tests can script DNS without a network.
var lookupHost = func(ctx context.Context, host string) ([]net.IP, error) {
	return net.DefaultResolver.LookupIP(ctx, "ip", host)
}

// validateTargetHost verifies that a target host is safe to connect to (FR-SH-004, FR-SH-005).
// It rejects loopback, RFC1918 private subnets, link-local metadata, unspecified, multicast,
// and cloud provider metadata addresses. For domain names, it resolves DNS and validates all
// returned IP addresses before dial.
//
// intercept.IsBlockedOrPrivate is an IP check (netip.ParseAddr): it reports any
// non-IP string as blocked, so it must only ever see literal IPs here. Calling
// it on a hostname rejects every domain — the 2026-11-21 regression that made
// the web Security Browser 403 on all named sites. A hostname is therefore
// checked after resolution below, and again at dial time by the Transport's
// Control callback, which sees the address the socket actually opens.
func validateTargetHost(ctx context.Context, host string) error {
	h := strings.TrimSpace(host)
	if h == "" {
		return fmt.Errorf("target host cannot be empty")
	}
	if err := intercept.ValidateExemptionHost(h); err != nil {
		return err
	}
	if ip := net.ParseIP(h); ip != nil {
		if intercept.IsBlockedOrPrivate(h) {
			return fmt.Errorf("access to loopback, link-local, private RFC1918, or cloud metadata addresses is forbidden (%s)", h)
		}
		return nil
	}

	// Resolve domain name and check all returned IP addresses
	ips, err := lookupHost(ctx, h)
	if err != nil {
		return fmt.Errorf("resolve target host %s: %w", h, err)
	}
	if len(ips) == 0 {
		return fmt.Errorf("target host %s resolved to no IP addresses", h)
	}
	for _, ip := range ips {
		if intercept.IsBlockedOrPrivate(ip.String()) {
			return fmt.Errorf("target host %s resolves to forbidden private or internal address %s", h, ip.String())
		}
	}
	return nil
}

func isBlockedHost(host string) bool {
	return validateTargetHost(context.Background(), host) != nil
}

// browserTransport wraps the browser's base transport in the shared per-host /
// global limiter (024 T042). Browser traffic is counted by the same counter set
// as every tool path: exempting it would mean a run could hammer a host from the
// browser pane while the counter said everything was fine.
func browserTransport(base http.RoundTripper) http.RoundTripper {
	return intercept.LimitedTransport(base)
}

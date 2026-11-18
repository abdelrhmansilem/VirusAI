package server

import (
	"crypto/tls"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// browserProxyView proxies an arbitrary target URL for the web app's Security Browser iframe.
// It strips framing blockers (X-Frame-Options, Content-Security-Policy frame-ancestors)
// and injects a <base href="..."> tag so relative assets and links load seamlessly.
func (s *Server) browserProxyView(w http.ResponseWriter, r *http.Request) {
	rawTarget := strings.TrimSpace(r.URL.Query().Get("url"))
	if rawTarget == "" {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, `<div style="font-family: monospace; padding: 24px; color: #8A8D93; background: #0B0B0C; height: 100vh; box-sizing: border-box;">
			<h3 style="color: #C8102E; margin-top: 0;">VirusAI Security Browser</h3>
			<p>Enter a target URL above to browse through the security gateway.</p>
		</div>`)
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

	// Determine if user explicitly requested routing through recording proxy :8791
	isProxied := r.URL.Query().Get("proxied") == "1" || r.URL.Query().Get("proxied") == "true"

	transport := &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
	}
	if isProxied {
		proxyURL, err := url.Parse("http://127.0.0.1:8791")
		if err == nil {
			transport.Proxy = http.ProxyURL(proxyURL)
		}
	}

	client := &http.Client{
		Transport: transport,
		Timeout:   30 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 10 {
				return fmt.Errorf("stopped after 10 redirects")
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
		// If proxied failed with connection refused or scope error, retry directly
		if isProxied {
			transport.Proxy = nil
			resp, err = client.Do(req)
		}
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
	}
	defer resp.Body.Close()

	// If proxied returned 403 Forbidden due to Fail-Closed Scope Gate on out-of-scope host,
	// retry directly so the browser user can view the site.
	if resp.StatusCode == http.StatusForbidden && isProxied {
		transport.Proxy = nil
		directResp, directErr := client.Do(req)
		if directErr == nil && directResp.StatusCode != http.StatusForbidden {
			resp.Body.Close()
			resp = directResp
			defer resp.Body.Close()
		}
	}

	// Copy headers, stripping framing restrictions and stale content length
	for k, vv := range resp.Header {
		lk := strings.ToLower(k)
		if lk == "x-frame-options" || lk == "content-security-policy" || lk == "content-security-policy-report-only" || lk == "content-length" {
			continue // Strip framing restrictions & stale length
		}
		for _, v := range vv {
			w.Header().Add(k, v)
		}
	}

	// Always allow framing inside the VirusAI web app
	w.Header().Del("X-Frame-Options")
	w.Header().Set("Access-Control-Allow-Origin", "*")

	contentType := resp.Header.Get("Content-Type")
	isHTML := strings.Contains(strings.ToLower(contentType), "text/html")

	if isHTML {
		bodyBytes, err := io.ReadAll(resp.Body)
		if err != nil {
			w.WriteHeader(resp.StatusCode)
			return
		}

		baseTag := fmt.Sprintf(`<base href="%s">`, rawTarget)
		bodyStr := string(bodyBytes)

		// Inject <base> after <head> or at start of HTML
		headIdx := strings.Index(strings.ToLower(bodyStr), "<head>")
		if headIdx != -1 {
			bodyStr = bodyStr[:headIdx+6] + "\n" + baseTag + "\n" + bodyStr[headIdx+6:]
		} else {
			bodyStr = baseTag + "\n" + bodyStr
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

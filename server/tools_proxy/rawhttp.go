package tools_proxy

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"

	actool "github.com/Autumn-27/norma/tool"
	"github.com/abdelrhmansilem/virusai/intercept"
	"github.com/abdelrhmansilem/virusai/traffic"
)

// Request / Response are the transport DTOs between a proxy tool and
// its sender. Kept as plain data so a test can inject a fake sender without a
// socket, while the production sender maps them onto net/http one-to-one.
type Request struct {
	Method string
	URL    string
	Header map[string]string
	Body   string
}

type Response struct {
	Status int
	Header map[string]string
	Body   string
}

const (
	// MaxRepeaterRequestBytes and MaxRepeaterResponseBytes are deliberately
	// higher than the model-tool caps below. The operator workbench is a local
	// diagnostic surface, but it must still have bounded memory use.
	MaxRepeaterRequestBytes  = 2 << 20  // 2 MiB
	MaxRepeaterResponseBytes = 10 << 20 // 10 MiB
)

// rawRequest is a parsed HTTP/1.1 request as captured by the proxy workbench
// repeater: request line, headers (including Host) and body.
type rawRequest struct {
	Method string
	Path   string
	Proto  string
	Header map[string]string // lower-case name -> value
	Body   string
	order  []string // header order, for a stable diff
}

// parseRawRequest parses raw HTTP/1.1 text. CRLF and LF are both accepted, the
// same normalisation the operator repeater applies.
func parseRawRequest(raw string) (*rawRequest, error) {
	raw = strings.ReplaceAll(raw, "\r\n", "\n")
	idx := strings.Index(raw, "\n\n")
	head, body := raw, ""
	if idx >= 0 {
		head, body = raw[:idx], raw[idx+2:]
	}
	lines := strings.Split(head, "\n")
	parts := strings.Fields(strings.TrimSpace(lines[0]))
	req := &rawRequest{Method: "GET", Path: "/", Proto: "HTTP/1.1", Header: map[string]string{}}
	if len(parts) >= 1 {
		req.Method = strings.ToUpper(parts[0])
	}
	if len(parts) >= 2 {
		req.Path = parts[1]
	}
	if len(parts) >= 3 {
		req.Proto = parts[2]
	}
	for _, line := range lines[1:] {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		colon := strings.Index(line, ":")
		if colon <= 0 {
			continue
		}
		k := strings.ToLower(strings.TrimSpace(line[:colon]))
		v := strings.TrimSpace(line[colon+1:])
		if k == "" {
			continue
		}
		if _, seen := req.Header[k]; !seen {
			req.order = append(req.order, k)
		}
		req.Header[k] = v
	}
	req.Body = body
	return req, nil
}

// url resolves the absolute URL the client will dial, the same way the
// operator repeater does: an absolute request line wins, else scheme://Host +
// request-target, with the scheme taken from the caller (default https).
func (r *rawRequest) url(scheme string) string {
	if strings.HasPrefix(r.Path, "http://") || strings.HasPrefix(r.Path, "https://") {
		return r.Path
	}
	host := r.Header["host"]
	if host == "" {
		return ""
	}
	if scheme == "" {
		scheme = "https"
	}
	path := r.Path
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	return scheme + "://" + host + path
}

// headerMap returns the headers with canonical casing for storage.
func (r *rawRequest) headerMap() map[string]string {
	out := make(map[string]string, len(r.Header))
	for k, v := range r.Header {
		out[http.CanonicalHeaderKey(k)] = v
	}
	return out
}

// overrides are the editable fields of a replay/send: a header change (the
// SC-003 case), a body change, a method change or a full URL change.
type overrides struct {
	Method  string            `json:"method"`
	URL     string            `json:"url"`
	Scheme  string            `json:"scheme"`
	Headers map[string]string `json:"headers"`
	Body    *string           `json:"body"`
	Query   map[string]string `json:"query"`
}

func (o *overrides) apply(r *rawRequest) {
	if o == nil {
		return
	}
	if o.Method != "" {
		r.Method = strings.ToUpper(o.Method)
	}
	for k, v := range o.Headers {
		lk := strings.ToLower(strings.TrimSpace(k))
		if _, seen := r.Header[lk]; !seen {
			r.order = append(r.order, lk)
		}
		r.Header[lk] = v
	}
	if o.Body != nil {
		r.Body = *o.Body
	}
	if len(o.Query) > 0 && !strings.HasPrefix(r.Path, "http://") && !strings.HasPrefix(r.Path, "https://") {
		u, err := url.Parse(r.Path)
		if err == nil {
			q := u.Query()
			for k, v := range o.Query {
				q.Set(k, v)
			}
			u.RawQuery = q.Encode()
			r.Path = u.String()
		}
	}
}

func (r *rawRequest) resolvedURL(o *overrides) string {
	if o != nil && o.URL != "" {
		return o.URL
	}
	scheme := ""
	if o != nil {
		scheme = o.Scheme
	}
	return r.url(scheme)
}

// toHTTPRequest builds the transport DTO. The Host header is restored from
// the URL because net/http carries it on Request.Host, not in Header.
func (r *rawRequest) toHTTPRequest(fullURL string) *Request {
	h := r.headerMap()
	if u, err := url.Parse(fullURL); err == nil && u.Host != "" {
		if _, ok := h["Host"]; !ok {
			h["Host"] = u.Host
		}
	}
	return &Request{Method: r.Method, URL: fullURL, Header: h, Body: r.Body}
}

// RequestFromRaw converts the raw HTTP editor content into a transport
// request. A non-empty fallbackURL is the operator's explicit target override;
// otherwise the raw absolute request target or Host header is used.
// The byte cap is applied before parsing so a local request cannot make the
// server retain an unbounded body.
func RequestFromRaw(raw, fallbackURL string) (*Request, error) {
	if len(raw) > MaxRepeaterRequestBytes {
		return nil, fmt.Errorf("request exceeds the %d byte repeater limit", MaxRepeaterRequestBytes)
	}
	parsed, err := parseRawRequest(raw)
	if err != nil {
		return nil, err
	}
	fullURL := parsed.resolvedURL(&overrides{URL: strings.TrimSpace(fallbackURL)})
	if fullURL == "" {
		return nil, fmt.Errorf("request has no target URL or Host header")
	}
	if u, err := url.ParseRequestURI(fullURL); err != nil || u.Scheme == "" || u.Host == "" {
		return nil, fmt.Errorf("invalid repeater target URL")
	}
	return parsed.toHTTPRequest(fullURL), nil
}

// defaultSend sends through the same client path the operator replay uses:
// one HTTP request with method/URL/headers/body. In a gated scope the dialer is
// intercept.PinnedDialer, which runs the ONE gate again on the address it is
// about to connect to (intercept/target_dial.go). No host check is added here.
func defaultSend(ctx context.Context, toolName string, req *Request) (*Response, error) {
	return sendWithLimits(ctx, toolName, req, maxBody, intercept.RedirectCheck(toolName), true)
}

// SendRepeater performs one bounded request for the operator Repeater. It
// shares the target-gate pinned dialer with model proxy tools, never follows a
// redirect automatically, times out after 30 seconds, and rejects responses
// beyond MaxRepeaterResponseBytes instead of silently retaining them.
func SendRepeater(ctx context.Context, req *Request) (*Response, error) {
	if req == nil {
		return nil, fmt.Errorf("missing repeater request")
	}
	if len(req.Body) > MaxRepeaterRequestBytes {
		return nil, fmt.Errorf("request exceeds the %d byte repeater limit", MaxRepeaterRequestBytes)
	}
	return sendWithLimits(ctx, "proxy_repeater", req, MaxRepeaterResponseBytes, func(_ *http.Request, _ []*http.Request) error {
		return http.ErrUseLastResponse
	}, false)
}

func sendWithLimits(ctx context.Context, toolName string, req *Request, responseLimit int, checkRedirect func(*http.Request, []*http.Request) error, truncate bool) (*Response, error) {
	if req == nil {
		return nil, fmt.Errorf("missing request")
	}
	r, err := http.NewRequestWithContext(ctx, req.Method, req.URL, strings.NewReader(req.Body))
	if err != nil {
		return nil, err
	}
	for k, v := range req.Header {
		if strings.EqualFold(k, "host") {
			continue // net/http uses Request.Host
		}
		r.Header.Set(k, v)
	}
	if host := req.Header["Host"]; host != "" {
		r.Host = host
	}
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.Proxy = nil
	tr.DialContext = intercept.PinnedDialer(toolName, true)
	tr.DisableKeepAlives = true
	// 024 T042: the same shared per-host / global limiter every other path uses.
	client := &http.Client{Transport: intercept.LimitedTransport(tr), Timeout: requestTimeout, CheckRedirect: checkRedirect}
	resp, err := client.Do(r)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, int64(responseLimit)+1))
	if err != nil {
		return nil, err
	}
	if len(body) > responseLimit {
		if truncate {
			body = body[:responseLimit]
		} else {
			return nil, fmt.Errorf("response exceeds the %d byte repeater limit", responseLimit)
		}
	}
	out := &Response{Status: resp.StatusCode, Header: map[string]string{}}
	for k := range resp.Header {
		out.Header[k] = resp.Header.Get(k)
	}
	out.Body = string(body)
	return out, nil
}

func (d *Deps) send(ctx context.Context, toolName string, req *Request) (*Response, error) {
	if d.Send != nil {
		return d.Send(ctx, toolName, req)
	}
	return defaultSend(ctx, toolName, req)
}

// recordExchange stores one replay/send result with FR-008 attribution and
// writes the optional activity row. Best effort on activity: a failed audit
// write must not fail the tool (FR-010). The exchange write does fail the tool
// because losing evidence silently is worse than reporting the error.
func (d *Deps) recordExchange(ctx context.Context, tool, taskID string, req *Request, resp *Response) (string, error) {
	if d.Recorder == nil {
		return "", fmt.Errorf("no exchange recorder configured")
	}
	h := map[string]string{}
	for k, v := range req.Header {
		h[k] = v
	}
	for k, v := range attributionHeaders(tool, taskID) {
		h[k] = v
	}
	e := traffic.ExternalExchange{
		Method:          req.Method,
		URL:             req.URL,
		Status:          resp.Status,
		RequestHeaders:  h,
		RequestBody:     req.Body,
		ResponseHeaders: resp.Header,
		ResponseBody:    resp.Body,
	}
	if err := d.Recorder.Record(ctx, e); err != nil {
		return "", err
	}
	if d.RecordActivity != nil {
		d.RecordActivity(ctx, tool, taskID, hostOf(req.URL), "ok")
	}
	return e.URL, nil
}

func hostOf(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return rawURL
	}
	return u.Host
}

// sortedKeys is used by tests and tooling to produce a stable header diff.
func sortedKeys(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// blockResult is the model-facing text for a gate refusal. It carries the
// gate's code verbatim so proxy_send, proxy_replay and browser_navigate share
// one error contract (SC-005).
func blockResult(tool string, res intercept.TargetResult) (actool.Result, error) {
	return fail("%s blocked by target gate: %s (%s:%d)", tool, res.Code, res.Host, res.Port)
}

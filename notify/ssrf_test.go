package notify

import (
	"context"
	"encoding/binary"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync/atomic"
	"testing"
)

// This file covers two related hardenings:
//   ① delivery addresses must not turn the server into a springboard into
//     intranets / cloud metadata (SSRF)
//   ② error messages from address validation must not carry the credentials
//     embedded in the address
//
// About the test environment: many cases in this package use httptest fake
// receivers on 127.0.0.1, which the guard would block by default. So TestMain
// turns on AllowLocalTargetsEnv globally, while every SSRF case below explicitly
// clears it to assert the **deny-by-default** behavior.

func TestMain(m *testing.M) {
	// Let regular cases reach the local fake receivers; SSRF cases clear it
	// temporarily themselves.
	_ = os.Setenv(AllowLocalTargetsEnv, "1")
	os.Exit(m.Run())
}

// TestDialGuardRejectsLoopbackByDefault is the core assertion of SSRF
// protection: under default configuration, delivering to a loopback address must
// be refused at the **connection layer**.
func TestDialGuardRejectsLoopbackByDefault(t *testing.T) {
	var hit bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hit = true
		_, _ = io.WriteString(w, `{"errcode":0}`)
	}))
	defer srv.Close()

	t.Setenv(AllowLocalTargetsEnv, "") // closing the escape hatch = default behavior
	_, err := (dingTalkChannel{}).Send(context.Background(),
		map[string]any{"webhook": srv.URL + "/robot/send"}, Message{Items: []Item{{Severity: "high"}}})
	if err == nil {
		t.Fatal("delivery to loopback addresses should not be allowed by default")
	}
	if hit {
		t.Fatal("the request already hit the local service — the guard did not work")
	}
	// The error message must be able to guide the user on how to opt in (a local
	// SMTP relay is a legitimate configuration).
	if !strings.Contains(err.Error(), AllowLocalTargetsEnv) {
		t.Errorf("the refusal message should explain how to explicitly opt in: %v", err)
	}
}

// TestDialGuardAllowsLoopbackWhenOptedIn is the counterpart: once explicitly
// enabled it must work, otherwise legitimate deployments like a local postfix /
// intranet relay would be killed by an across-the-board ban.
func TestDialGuardAllowsLoopbackWhenOptedIn(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"errcode":0,"errmsg":"ok"}`)
	}))
	defer srv.Close()

	t.Setenv(AllowLocalTargetsEnv, "1")
	if _, err := (dingTalkChannel{}).Send(context.Background(),
		map[string]any{"webhook": srv.URL + "/robot/send"}, Message{Items: []Item{{Severity: "high"}}}); err != nil {
		t.Fatalf("delivery should work once explicitly allowed: %v", err)
	}
}

func TestIsBlockedDialIP(t *testing.T) {
	blocked := []string{
		"127.0.0.1", "127.1.2.3", "::1",
		"169.254.169.254", // cloud metadata endpoint — the main reason this function exists
		"169.254.1.1", "fe80::1",
		"0.0.0.0", "::",
		"224.0.0.1", "ff02::1",
		"::ffff:127.0.0.1", // the IPv4-mapped form must be converted back before the check, otherwise it is a bypass
		"",
	}
	for _, s := range blocked {
		if !isBlockedDialIP(net.ParseIP(s)) {
			t.Errorf("%s should be rejected", s)
		}
	}
	// RFC1918 private networks are **deliberately allowed**: self-hosted
	// Mattermost / SMTP relays on an intranet are common legitimate uses. This
	// assertion pins down the trade-off — if someone casually adds a private-net
	// check in the future, this fails, forcing a conscious decision (instead of
	// silently killing a batch of deployments).
	allowed := []string{"10.0.0.5", "172.16.3.4", "192.168.1.10", "8.8.8.8", "2606:4700::1111"}
	for _, s := range allowed {
		if isBlockedDialIP(net.ParseIP(s)) {
			t.Errorf("%s should be allowed (private networks are common legitimate delivery targets)", s)
		}
	}
}

// TestValidateHTTPURLRejectsLiteralPrivateTargets covers the early warning at
// configuration time: literal IPs should be rejected at save time rather than
// waiting for the first delivery to fail.
func TestValidateHTTPURLRejectsLiteralPrivateTargets(t *testing.T) {
	t.Setenv(AllowLocalTargetsEnv, "")
	for _, raw := range []string{
		"http://127.0.0.1:8080/hook",
		"http://169.254.169.254/latest/meta-data/",
		"http://[::1]:8080/hook",
	} {
		if err := validateHTTPURL(raw); err == nil {
			t.Errorf("%s should be rejected at configuration time", raw)
		}
	}
	// Public addresses and private-network addresses pass as usual (private
	// networks are left to the dial phase, which does not block them).
	for _, raw := range []string{"https://oapi.dingtalk.com/robot/send", "http://10.0.0.9/hook"} {
		if err := validateHTTPURL(raw); err != nil {
			t.Errorf("%s should pass validation: %v", raw, err)
		}
	}
}

// TestValidateHTTPURLErrorNeverLeaksCredentials is the branch the audit pointed
// out that my previous round missed.
//
// When url.Parse **fails** it returns a *url.Error whose Error() contains the
// full original address. The previous round only redacted the errors returned by
// http.Client.Do and missed this one; and the "permanent failure path" cases
// added at the time (file://, gopher://, ftp://) all actually parse fine with
// url.Parse and go down the scheme branch — so staying green proved nothing
// about this path being safe. It was a false guarantee.
func TestValidateHTTPURLErrorNeverLeaksCredentials(t *testing.T) {
	cases := []string{
		"http://127.0.0.1/%zz?access_token=" + leakProbeToken,         // invalid percent escape
		"https://a.example.com:port/x?access_token=" + leakProbeToken, // non-numeric port
		"http://[::1?access_token=" + leakProbeToken,                  // unbalanced brackets
	}
	for _, raw := range cases {
		// First confirm this input **really** makes url.Parse fail. Without this
		// step, a case could silently end up in another branch (that is exactly
		// how the previous round's false guarantee happened).
		if _, err := url.Parse(raw); err == nil {
			t.Errorf("%q should have failed to parse, otherwise this case does not cover the target branch", raw)
			continue
		}
		err := validateHTTPURL(raw)
		if err == nil {
			t.Errorf("%q should fail validation", raw)
			continue
		}
		assertNoSecret(t, err.Error(), leakProbeToken)
	}
	// Confirm the channel-layer wrapping does not leak the address either.
	t.Setenv(AllowLocalTargetsEnv, "")
	err := (dingTalkChannel{}).Validate(map[string]any{"webhook": cases[0]})
	if err == nil {
		t.Fatal("an invalid address should fail validation")
	}
	assertNoSecret(t, err.Error(), leakProbeToken)
}

// TestEmailDialGuardRejectsLoopbackByDefault covers the SMTP channel's dial
// guard.
//
// The email channel once used a bare net.Dialer, the only gap in the whole SSRF
// protection: setting host to 169.254.169.254 or 127.0.0.1 connected directly,
// and when the smtp.NewClient handshake failed it wrapped the peer's response
// line into the error, echoed back via last_error through the delivery history
// API — exactly the half-blind read primitive the other channels had already
// closed; and the timing difference between "connection refused vs timeout"
// could be used to probe ports.
//
// This package's TestMain globally enables AllowLocalTargetsEnv (many cases use
// fake receivers on 127.0.0.1), so this case must clear it itself — otherwise it
// passes whether the guard is there or not, which is exactly why the gap was
// never caught by any test back then.
func TestEmailDialGuardRejectsLoopbackByDefault(t *testing.T) {
	f := newFakeSMTP(t)
	cfg := emailCfg(t, f, nil)

	t.Setenv(AllowLocalTargetsEnv, "") // closing the escape hatch = default behavior
	_, err := (emailChannel{}).Send(context.Background(), cfg, singleMsg())
	if err == nil {
		t.Fatal("delivering email to a loopback address should not be allowed by default")
	}
	// The connection should never be established at all: the guard blocks in the
	// Control hook, and EHLO is never sent.
	if f.sawCommand("EHLO") || f.sawCommand("HELO") {
		t.Fatal("the SMTP session was already established — the guard did not work")
	}
	// The error message must be able to guide the user on how to opt in (a local
	// postfix relay is a legitimate configuration).
	if !strings.Contains(err.Error(), AllowLocalTargetsEnv) {
		t.Errorf("the refusal message should explain how to explicitly opt in: %v", err)
	}
}

// TestEmailDialGuardAllowsLoopbackWhenOptedIn is the paired counterpart: once
// explicitly enabled, delivery must work normally. Self-hosted intranet SMTP /
// local relays are very common deployments, and the guard must not ban them
// across the board.
func TestEmailDialGuardAllowsLoopbackWhenOptedIn(t *testing.T) {
	f := newFakeSMTP(t)
	cfg := emailCfg(t, f, nil)

	t.Setenv(AllowLocalTargetsEnv, "1")
	if _, err := (emailChannel{}).Send(context.Background(), cfg, singleMsg()); err != nil {
		t.Fatalf("local SMTP should be deliverable once explicitly allowed: %v", err)
	}
	if !f.sawCommand("EHLO") {
		t.Fatal("no EHLO seen — the session was never really established")
	}
}

// ---- FR-C (phase 008): notify delivery validates its target, not its proxy ----
//
// Chosen outcome: C1 — notifyTransport.Proxy = nil. With a non-nil Proxy the
// dialer's Control hook sees the PROXY address, so the SSRF guard would validate
// the proxy instead of the resolved delivery target; a target resolving to
// 169.254.169.254 could then be reached through a public/intranet proxy. C1
// forces the hook to see the resolved target and matches the existing "IM
// pushes go direct" design (notify deliberately ignores the global egress
// proxy). C2 (resolve-the-target guard while keeping a proxy) was NOT needed:
// there is no operational requirement in this codebase to honor a system proxy
// for notifications. Do not add a localhost-proxy exemption to the allowlist.

func TestNotifyTransportProxyIsNil(t *testing.T) {
	// Structural proof of C1. The transport is built at package init with no
	// Proxy function, so ProxyFromEnvironment can never run even when the
	// environment is flooded with proxy variables.
	for _, k := range []string{"HTTP_PROXY", "HTTPS_PROXY", "http_proxy", "https_proxy"} {
		t.Setenv(k, "http://127.0.0.1:9")
	}
	if notifyTransport.Proxy != nil {
		t.Fatal("FR-C C1: notifyTransport.Proxy must be nil so blockInternalDial sees the delivery target, not the proxy")
	}
}

// proxySink behaves like a forwarding proxy that is reachable but answers every
// request with a distinctive 502 body. If notify delivery ever routes through
// HTTP(S)_PROXY, this sink records the hit — that is the control/attack signal.
type proxySink struct {
	srv  *httptest.Server
	hits atomic.Int32
	body string
}

func newProxySink(t *testing.T, body string) *proxySink {
	t.Helper()
	p := &proxySink{body: body}
	p.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		p.hits.Add(1)
		w.WriteHeader(http.StatusBadGateway)
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(p.srv.Close)
	return p
}

func setNotifyProxyEnv(t *testing.T, proxyURL string) {
	t.Helper()
	for _, k := range []string{"HTTP_PROXY", "HTTPS_PROXY", "http_proxy", "https_proxy"} {
		t.Setenv(k, proxyURL)
	}
	// Clear the loopback bypass: with a non-nil Proxy, ProxyFromEnvironment
	// would otherwise send 127.0.0.1 requests direct and hide the bypass.
	for _, k := range []string{"NO_PROXY", "no_proxy"} {
		t.Setenv(k, "")
	}
}

// CONTROL: an ordinary in-scope receiver must still be delivered to while
// HTTP(S)_PROXY is set. Under C1 the proxy is ignored, delivery reaches the
// receiver through the existing path, and the proxy sink is never contacted.
func TestNotifyDeliveryControlIgnoresProxyEnv(t *testing.T) {
	proxy := newProxySink(t, "PROXY-SINK-BODY-MUST-NOT-APPEAR")
	setNotifyProxyEnv(t, proxy.srv.URL)

	var receiverHits atomic.Int32
	receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		receiverHits.Add(1)
		_, _ = io.WriteString(w, `{"errcode":0,"errmsg":"ok"}`)
	}))
	defer receiver.Close()

	// Address the receiver by a hostname, not a literal 127.0.0.1: Go's
	// ProxyFromEnvironment unconditionally exempts literal loopback hosts, so a
	// loopback URL would pass through the proxy even with the bug present and
	// make this control vacuous. Resolving a hostname to the same loopback
	// receiver means a non-nil Proxy WOULD route it through the proxy sink.
	ru, _ := url.Parse(receiver.URL)
	hook := "http://receiver.internal.test:" + ru.Port() + "/robot/send"
	restore := fakeDNSFor(t, net.ParseIP("127.0.0.1"))
	defer restore()

	t.Setenv(AllowLocalTargetsEnv, "1") // in-scope local fake receiver
	_, err := (dingTalkChannel{}).Send(context.Background(),
		map[string]any{"webhook": hook}, Message{Items: []Item{{Severity: "high"}}})
	if err != nil {
		t.Fatalf("FR-C control: in-scope delivery should still succeed: %v", err)
	}
	if receiverHits.Load() == 0 {
		t.Fatal("FR-C control: receiver not hit — delivery did not reach the target")
	}
	if n := proxy.hits.Load(); n != 0 {
		t.Fatalf("FR-C control: proxy sink hit %d time(s) — notify must ignore HTTP(S)_PROXY (C1)", n)
	}
}

// ATTACK: same proxy env, but the target hostname resolves to the cloud
// metadata address 169.254.169.254 and the local-delivery escape hatch is
// cleared. The hostname passes config-save validation (net.ParseIP == nil), so
// the refusal must happen at dial time on the RESOLVED target. Under C1 the
// dial guard sees 169.254.169.254 (not the proxy), refuses before any target
// connection, and no 4xx/5xx body can reach last_error.
func TestNotifyDeliveryAttackRefusesMetadataTargetWithProxyEnvSet(t *testing.T) {
	const bodyMarker = "METADATA-BODY-MUST-NOT-APPEAR-IN-LAST-ERROR"
	proxy := newProxySink(t, bodyMarker)
	setNotifyProxyEnv(t, proxy.srv.URL)
	t.Setenv(AllowLocalTargetsEnv, "") // escape hatch closed

	// Resolve the hostname to the metadata IP via a local in-process DNS
	// responder — no OS hosts-file edit, no external resolver, no real target.
	restore := fakeDNSFor(t, net.ParseIP("169.254.169.254"))
	defer restore()

	_, err := (dingTalkChannel{}).Send(context.Background(),
		map[string]any{"webhook": "http://metadata.internal.test/latest/meta-data/iam/security-credentials/"},
		Message{Items: []Item{{Severity: "high"}}})
	if err == nil {
		t.Fatal("FR-C attack: delivery to a metadata-resolving target must be refused")
	}
	msg := err.Error()
	if !strings.Contains(msg, AllowLocalTargetsEnv) {
		t.Errorf("refusal must come from the dial-time guard on the resolved target: %q", msg)
	}
	if strings.Contains(msg, bodyMarker) || strings.Contains(msg, "HTTP 4") || strings.Contains(msg, "HTTP 5") {
		t.Errorf("no response body/status snippet may reach last_error: %q", msg)
	}
	if n := proxy.hits.Load(); n != 0 {
		t.Errorf("FR-C attack: proxy sink hit %d time(s) — guard must run on the target, not the proxy", n)
	}
}

// Direct guard assertion: the same address the resolver hands the dialer must
// be refused. This pins down that 169.254.169.254 is the blocked value even
// when it arrived from DNS rather than a literal configured IP.
func TestBlockInternalDialRejectsMetadataResolvedTarget(t *testing.T) {
	t.Setenv(AllowLocalTargetsEnv, "")
	if err := blockInternalDial("", "169.254.169.254:80", nil); err == nil {
		t.Fatal("dial guard must refuse the metadata address when it arrives via DNS resolution")
	}
}

// fakeDNSFor makes every hostname resolve to ip for the duration of the test
// using a tiny in-process UDP DNS responder. This reproduces the FR-C edge case
// "a hostname that passes config-save validation resolves to a blocked IP at
// dial time" without touching the OS hosts file or any external resolver. The
// returned function restores the global resolver and must be deferred.
func fakeDNSFor(t *testing.T, ip net.IP) func() {
	t.Helper()
	v4 := ip.To4()
	if v4 == nil {
		t.Fatalf("fakeDNSFor needs an IPv4 address, got %v", ip)
	}
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("fake DNS listen: %v", err)
	}
	addr := pc.LocalAddr().String()
	go func() {
		buf := make([]byte, 512)
		for {
			n, peer, err := pc.ReadFrom(buf)
			if err != nil {
				return
			}
			resp, ok := dnsAnswerA(buf[:n], v4)
			if !ok {
				continue
			}
			if _, err := pc.WriteTo(resp, peer); err != nil {
				return
			}
		}
	}()
	old := net.DefaultResolver
	net.DefaultResolver = &net.Resolver{
		PreferGo: true,
		Dial: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, "udp", addr)
		},
	}
	return func() {
		_ = pc.Close()
		net.DefaultResolver = old
	}
}

// dnsAnswerA builds a minimal DNS response echoing the query's question and
// returning one A record for v4. AAAA queries get NOERROR with no records so
// the dialer has exactly one candidate: the blocked IPv4 address.
func dnsAnswerA(query []byte, v4 net.IP) ([]byte, bool) {
	if len(query) < 17 {
		return nil, false
	}
	i := 12 // skip the DNS header
	for {
		if i >= len(query) {
			return nil, false
		}
		l := int(query[i])
		i++
		if l == 0 {
			break
		}
		i += l
	}
	if i+4 > len(query) {
		return nil, false
	}
	question := query[12 : i+4]
	qtype := binary.BigEndian.Uint16(question[len(question)-4 : len(question)-2])

	resp := make([]byte, 0, 12+len(question)+16)
	resp = append(resp, query[0], query[1]) // ID
	resp = append(resp, 0x81, 0x80)         // QR=1, RD, RA, RCODE=0
	resp = append(resp, 0x00, 0x01)         // QDCOUNT=1
	if qtype == 1 {                         // A
		resp = append(resp, 0x00, 0x01) // ANCOUNT=1
	} else {
		resp = append(resp, 0x00, 0x00) // ANCOUNT=0
	}
	resp = append(resp, 0x00, 0x00) // NSCOUNT=0
	resp = append(resp, 0x00, 0x00) // ARCOUNT=0
	resp = append(resp, question...)
	if qtype == 1 {
		resp = append(resp,
			0xc0, 0x0c, // NAME: compression pointer to offset 12
			0x00, 0x01, // TYPE A
			0x00, 0x01, // CLASS IN
			0x00, 0x00, 0x00, 0x00, // TTL
			0x00, 0x04, // RDLENGTH
			v4[0], v4[1], v4[2], v4[3],
		)
	}
	return resp, true
}

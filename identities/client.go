package identities

import (
	"context"
	"errors"
	"net"
	"net/http"
	"time"

	"github.com/abdelrhmansilem/virusai/egress"
)

// newEndpointClient builds the one direct transport used for provider traffic.
// Proxy is explicitly nil: the recording proxy listens on 8791 and the agent
// platform exports HTTP_PROXY/HTTPS_PROXY/ALL_PROXY into subprocesses. None of
// them may carry provider traffic. The allow func is the only injection seam;
// production passes the compiled-in allowHost, tests pass a local one.
func newEndpointClient(allow func(host string) error) *http.Client {
	tr := &http.Transport{
		Proxy: nil,
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			host, _, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, err
			}
			if err := allow(host); err != nil {
				return nil, err
			}
			var d net.Dialer
			return d.DialContext(ctx, network, addr)
		},
		ForceAttemptHTTP2:     true,
		MaxIdleConnsPerHost:   2,
		IdleConnTimeout:       30 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: 15 * time.Second,
	}
	return &http.Client{
		Transport: tr,
		Timeout:   30 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 3 {
				return errors.New("identities: too many redirects")
			}
			return allow(req.URL.Hostname())
		},
	}
}

// productionClient is the shipped configuration surface. There is no setter,
// env var or config key that can widen the allowlist.
// productionClient wraps the direct transport in a dedicated governor instance.
// It is separate from egress.Current(), so provider traffic adds nothing to the
// target noise counters and never inherits VIRUSAI_NOISE_PROFILE.
func productionClient() *http.Client {
	g := egress.New(egress.Profile{
		Name: "identities", RPS: 0.5, Burst: 2, MaxPerHost: 1, MaxGlobal: 2,
		Jitter: 0.3, MaxRetries: 3, BaseDelay: 3 * time.Second, MaxDelay: 30 * time.Second,
	})
	hc := newEndpointClient(allowHost)
	hc.Transport = g.Transport("identities", hc.Transport)
	return hc
}

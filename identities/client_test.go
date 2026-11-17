package identities

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestDirectTransport(t *testing.T) {
	t.Run("Allowlist", func(t *testing.T) {
		for _, h := range []string{"api.guerrillamail.com", "api.maildrop.cc"} {
			if err := allowHost(h); err != nil {
				t.Fatalf("allowHost(%s) = %v", h, err)
			}
		}
		for _, h := range []string{"evil.example", "api.guerrillamail.com.evil.tld", ""} {
			if err := allowHost(h); !errors.Is(err, ErrHostNotAllowed) {
				t.Fatalf("allowHost(%s) = %v, want ErrHostNotAllowed", h, err)
			}
		}
	})

	t.Run("IgnoresProxyEnv", func(t *testing.T) {
		sink, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		var hits atomic.Int32
		go func() {
			for {
				c, err := sink.Accept()
				if err != nil {
					return
				}
				hits.Add(1)
				c.Close()
			}
		}()
		t.Cleanup(func() { sink.Close() })
		proxy := "http://" + sink.Addr().String()
		for _, k := range []string{"HTTP_PROXY", "HTTPS_PROXY", "http_proxy", "https_proxy"} {
			t.Setenv(k, proxy)
		}
		t.Setenv("ALL_PROXY", "socks5://"+sink.Addr().String())
		t.Setenv("all_proxy", "socks5://"+sink.Addr().String())
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		}))
		defer srv.Close()
		client := newEndpointClient(func(string) error { return nil })
		fetch := func(label string) {
			t.Helper()
			resp, err := client.Get(srv.URL + "/ping")
			if err != nil {
				t.Fatalf("%s: %v", label, err)
			}
			resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				t.Fatalf("%s: status %d", label, resp.StatusCode)
			}
			if got := hits.Load(); got != 0 {
				t.Fatalf("%s: proxy sink got %d connections", label, got)
			}
		}
		fetch("no NO_PROXY")
		t.Setenv("NO_PROXY", "*")
		t.Setenv("no_proxy", "*")
		fetch("NO_PROXY=*")
	})

	t.Run("DialGuard", func(t *testing.T) {
		client := newEndpointClient(allowHost)
		_, err := client.Get("http://evil.example/x")
		if !errors.Is(err, ErrHostNotAllowed) {
			t.Fatalf("Get evil.example = %v, want ErrHostNotAllowed", err)
		}
	})

	t.Run("RedirectOffAllowlist", func(t *testing.T) {
		client := newEndpointClient(func(host string) error {
			if host == "127.0.0.1" || host == "::1" {
				return nil
			}
			return fmt.Errorf("%w: %s", ErrHostNotAllowed, host)
		})
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "http://evil.example/landing", http.StatusFound)
		}))
		defer srv.Close()
		_, err := client.Get(srv.URL + "/start")
		if err == nil || !strings.Contains(err.Error(), "evil.example") {
			t.Fatalf("redirect = %v, want allowlist refusal", err)
		}
	})
}

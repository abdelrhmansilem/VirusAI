package tools_proxy

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/abdelrhmansilem/virusai/intercept"
)

func TestRequestFromRawUsesExplicitTargetAndBoundsInput(t *testing.T) {
	req, err := RequestFromRaw("POST /api HTTP/1.1\nHost: raw.example\nX-Test: one\n\nbody", "https://target.example/override")
	if err != nil {
		t.Fatal(err)
	}
	if req.URL != "https://target.example/override" || req.Method != http.MethodPost || req.Header["X-Test"] != "one" || req.Body != "body" {
		t.Fatalf("parsed request = %#v", req)
	}
	if _, err := RequestFromRaw(strings.Repeat("x", MaxRepeaterRequestBytes+1), "https://target.example/"); err == nil {
		t.Fatal("oversized raw request was accepted")
	}
}

func TestSendRepeaterDoesNotFollowRedirects(t *testing.T) {
	var finalHits atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/final" {
			finalHits.Add(1)
			w.WriteHeader(http.StatusOK)
			return
		}
		w.Header().Set("Location", "/final")
		w.WriteHeader(http.StatusFound)
	}))
	defer target.Close()

	ctx := intercept.WithTargetScope(context.Background(), intercept.TargetScope{
		TaskID:  "test",
		Enabled: func() bool { return false },
	})
	response, err := SendRepeater(ctx, &Request{Method: http.MethodGet, URL: target.URL + "/start", Header: map[string]string{}})
	if err != nil {
		t.Fatal(err)
	}
	if response.Status != http.StatusFound || finalHits.Load() != 0 {
		t.Fatalf("repeater followed redirect: status=%d final_hits=%d", response.Status, finalHits.Load())
	}
}

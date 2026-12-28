package tools_proxy

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/abdelrhmansilem/virusai/intercept"
)

func TestSendWithLimitsTruncate(t *testing.T) {
	body := strings.Repeat("a", maxBody+100)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()

	ctx := intercept.WithTargetScope(context.Background(), intercept.TargetScope{
		TaskID:  "test",
		Enabled: func() bool { return false },
	})

	// truncate=true: body clipped to the cap, no error
	resp, err := sendWithLimits(ctx, "t", &Request{Method: http.MethodGet, URL: srv.URL, Header: map[string]string{}}, maxBody, func(*http.Request, []*http.Request) error { return nil }, true)
	if err != nil {
		t.Fatalf("truncate=true: %v", err)
	}
	if len(resp.Body) != maxBody {
		t.Fatalf("truncated len = %d, want %d", len(resp.Body), maxBody)
	}

	// truncate=false: error above the cap
	_, err = sendWithLimits(ctx, "t", &Request{Method: http.MethodGet, URL: srv.URL, Header: map[string]string{}}, maxBody, func(*http.Request, []*http.Request) error { return nil }, false)
	if err == nil {
		t.Fatal("truncate=false: expected error above cap")
	}
}

func TestDefaultSendTruncatesAndRepeaterErrors(t *testing.T) {
	body := strings.Repeat("b", maxBody+10)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()

	ctx := intercept.WithTargetScope(context.Background(), intercept.TargetScope{
		TaskID:  "test",
		Enabled: func() bool { return false },
	})

	// defaultSend truncates
	resp, err := defaultSend(ctx, "t", &Request{Method: http.MethodGet, URL: srv.URL, Header: map[string]string{}})
	if err != nil {
		t.Fatalf("defaultSend: %v", err)
	}
	if len(resp.Body) != maxBody {
		t.Fatalf("defaultSend len = %d, want %d", len(resp.Body), maxBody)
	}

	// SendRepeater errors on a body beyond its own (10 MiB) cap
	bigBody := strings.Repeat("c", MaxRepeaterResponseBytes+10)
	srv2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(bigBody))
	}))
	defer srv2.Close()
	_, err = SendRepeater(ctx, &Request{Method: http.MethodGet, URL: srv2.URL, Header: map[string]string{}})
	if err == nil {
		t.Fatal("SendRepeater: expected error above cap")
	}
}

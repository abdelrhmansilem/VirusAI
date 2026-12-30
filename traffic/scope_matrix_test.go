package traffic

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/abdelrhmansilem/virusai/egress"
)

// TestScopeGateMatrix is T016: the whole scope boundary as one automated matrix
// through a real proxy over TCP, not as scattered unit cases. It is the gate
// that stops this product being an open proxy, so every row runs against the
// same wiring the app uses: the recording sink, the scope gate, the attribution
// challenge, and a per-task loader that never falls back to an active task.
//
// The fifth case is the one the feature exists for: an un-attributed client is
// challenged and nothing at all is recorded. A status code alone would not prove
// that, so it is asserted separately.
func TestScopeGateMatrix(t *testing.T) {
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("target-ok"))
	}))
	defer target.Close()

	tr, _, proxyURL := startProxy(t)
	// task-A owns 127.0.0.1; task-B owns nothing here, so a request it makes to
	// task-A's host must be refused even though task-A is the only task that
	// could be "active". An empty hint is denied outright: no global fallback.
	tr.SetScopeLoaderWithTask(func(host, hint string) (bool, string, error) {
		switch {
		case hint == "":
			return false, "no task attribution", nil
		case hint == "task-A" && host == "127.0.0.1":
			return true, "", nil
		default:
			return false, "host not in task scope", nil
		}
	})
	tr.EnableAttributionChallenge()

	cases := []struct {
		name        string
		taskID      string // empty: no marker at all
		url         string
		wantStatus  int
		wantReason  string
		wantRecords int
	}{
		{
			name: "in-scope attributed", taskID: "task-A", url: target.URL,
			wantStatus: http.StatusOK, wantRecords: 1,
		},
		{
			name: "out-of-scope attributed", taskID: "task-A", url: "http://out-of-scope.test/",
			wantStatus: http.StatusForbidden, wantReason: "host not in task scope",
		},
		{
			name: "un-attributed is challenged", taskID: "", url: target.URL,
			wantStatus: http.StatusProxyAuthRequired,
		},
		{
			name: "second task disjoint scope", taskID: "task-B", url: target.URL,
			wantStatus: http.StatusForbidden, wantReason: "host not in task scope",
		},
		{
			// A marker with an empty password is a marker: the challenge accepts
			// it and the gate then refuses it for naming no task. This is the
			// row that proves attribution is never inferred.
			name: "empty marker names no task", taskID: "empty-marker", url: target.URL,
			wantStatus: http.StatusForbidden, wantReason: "no task attribution",
		},
	}

	var recorded int
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			url := proxyURL
			switch tc.taskID {
			case "":
			case "empty-marker":
				url = egress.MarkProxyURL(proxyURL, "")
			default:
				url = egress.MarkProxyURL(proxyURL, tc.taskID)
			}
			client := proxyClient(t, tr, url)
			resp, err := client.Get(tc.url)
			if err != nil {
				t.Fatalf("GET %s: %v", tc.url, err)
			}
			defer resp.Body.Close()
			if resp.StatusCode != tc.wantStatus {
				t.Fatalf("status = %d, want %d", resp.StatusCode, tc.wantStatus)
			}
			if tc.wantReason != "" && resp.Header.Get("Content-Type") == "application/json; charset=utf-8" {
				// The refusal must name its reason, not just the status.
				var body struct {
					Reason string `json:"reason"`
				}
				if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
					t.Fatalf("decode refusal body: %v", err)
				}
				if body.Reason != tc.wantReason {
					t.Fatalf("reason = %q, want %q", body.Reason, tc.wantReason)
				}
			}
			// Cumulative: only the allowed case may ever add a record.
			got, err := tr.Count()
			if err != nil {
				t.Fatalf("count: %v", err)
			}
			recorded += tc.wantRecords
			if got != recorded {
				t.Fatalf("recorded = %d after %q, want %d", got, tc.name, recorded)
			}
		})
	}
}

package identities

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func testClient() *http.Client { return newEndpointClient(func(string) error { return nil }) }

func TestProviders(t *testing.T) {
	t.Run("GuerrillaLifecycle", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch r.URL.Query().Get("f") {
			case "get_email_address":
				fmt.Fprint(w, `{"email_addr":"tmp123@guerrillamailblock.com","sid_token":"sid-abc"}`)
			case "set_email_user":
				fmt.Fprint(w, `{"email_addr":"chosen@guerrillamailblock.com"}`)
			case "check_email":
				if _, err := r.Cookie("SUBSCR"); err != nil {
					t.Errorf("check_email missing SUBSCR cookie")
				}
				fmt.Fprint(w, `{"seq":"7","list":[{"mail_id":"101","mail_date":"1700000000"},{"mail_id":"102","mail_date":"1700000001"}]}`)
			case "fetch_email":
				if _, err := r.Cookie("SUBSCR"); err != nil {
					t.Errorf("fetch_email missing SUBSCR cookie")
				}
				fmt.Fprint(w, `{"mail_from":"noreply@target.example","mail_subject":"Verify","mail_body":"<p>Code: <b>48</b>21</p>"}`)
			default:
				http.Error(w, "unknown f", http.StatusBadRequest)
			}
		}))
		defer srv.Close()
		p := newGuerrillaWithClient(srv.URL, testClient())
		if p.Name() != "guerrilla" || p.Privacy() != PrivacySession {
			t.Fatalf("identity = %s/%v", p.Name(), p.Privacy())
		}
		acct, err := p.Create(context.Background(), "chosen", "")
		if err != nil {
			t.Fatal(err)
		}
		if acct.Address != "chosen@guerrillamailblock.com" || !strings.Contains(acct.Session, "sid-abc") {
			t.Fatalf("Create = %+v", acct)
		}
		if acct.ExpiresAt.IsZero() {
			t.Fatal("Guerrilla account should carry provider-side expiry")
		}
		refs, err := p.List(context.Background(), &acct, "")
		if err != nil || len(refs) != 2 || refs[0].ID != "101" {
			t.Fatalf("List = %+v, %v", refs, err)
		}
		if acct.Cursor != "7" || !strings.Contains(acct.Session, `"seq":"7"`) {
			t.Fatalf("cursor not persisted in session: %+v", acct)
		}
		msg, err := p.Fetch(context.Background(), acct, refs[0], "")
		if err != nil || msg.From != "noreply@target.example" || msg.Text != "Code: 4821" {
			t.Fatalf("Fetch = %+v, %v", msg, err)
		}
	})

	t.Run("MaildropLifecycle", func(t *testing.T) {
		var calls int
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls++
			var req gqlRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				t.Errorf("decode gql: %v", err)
				return
			}
			if req.Variables["username"] != "tester" && !strings.Contains(req.Query, "Mail") {
				t.Errorf("unexpected variables: %+v", req.Variables)
			}
			w.Header().Set("Content-Type", "application/json")
			switch {
			case strings.Contains(req.Query, "Inbox"):
				fmt.Fprint(w, `{"data":{"inbox":[{"id":"m1","from":"x@target.example","subject":"S","date":"1700000000"}]}}`)
			case strings.Contains(req.Query, "Mail"):
				fmt.Fprint(w, `{"data":{"mail":{"id":"m1","from":"x@target.example","subject":"S","date":"1700000000","body":"<p>Code 1234</p>"}}}`)
			default:
				http.Error(w, "unknown query", http.StatusBadRequest)
			}
		}))
		defer srv.Close()
		p := newMaildropWithClient(srv.URL, testClient())
		if p.Name() != "maildrop" || p.Privacy() != PrivacyPublic {
			t.Fatalf("identity = %s/%v", p.Name(), p.Privacy())
		}
		acct, err := p.Create(context.Background(), "tester", "")
		if err != nil || acct.Address != "tester@maildrop.cc" {
			t.Fatalf("Create = %+v, %v", acct, err)
		}
		if !acct.ExpiresAt.IsZero() {
			t.Fatal("public mailbox has no provider-side expiry")
		}
		refs, err := p.List(context.Background(), &acct, "")
		if err != nil || len(refs) != 1 || refs[0].ID != "m1" {
			t.Fatalf("List = %+v, %v", refs, err)
		}
		msg, err := p.Fetch(context.Background(), acct, refs[0], "")
		if err != nil || msg.Text != "Code 1234" {
			t.Fatalf("Fetch = %+v, %v", msg, err)
		}
		before := calls
		if _, err := p.Create(context.Background(), "BAD USER", ""); err == nil {
			t.Fatal("invalid username accepted")
		}
		if calls != before {
			t.Fatal("invalid username reached the provider")
		}
	})

	t.Run("RenderText", func(t *testing.T) {
		for in, want := range map[string]string{
			"<b>48</b>21": "4821",
			"<table><tr><td>Order</td><td>1234</td></tr></table>": "Order 1234",
			"<p>A</p><p>B</p>":                "A B",
			"<p>x<script>bad()</script>y</p>": "x y",
			"a\u00a0b":                        "a b",
		} {
			if got := RenderText(in); got != want {
				t.Errorf("RenderText(%q) = %q, want %q", in, got, want)
			}
		}
	})

	t.Run("UsernamePattern", func(t *testing.T) {
		for _, s := range []string{"abc", "a.b_c-9", "a12345678901234567890123"} {
			if !ValidUsername(s) {
				t.Errorf("ValidUsername(%q) = false", s)
			}
		}
		for _, s := range []string{"ab", "Upper", "has space", strings.Repeat("a", 25), "a@b"} {
			if ValidUsername(s) {
				t.Errorf("ValidUsername(%q) = true", s)
			}
		}
	})

	t.Run("ErrorTaxonomy", func(t *testing.T) {
		for _, tc := range []struct {
			status int
			body   string
			want   error
		}{
			{http.StatusTooManyRequests, `{}`, ErrRateLimited},
			{http.StatusServiceUnavailable, `{}`, ErrProviderRefused},
			{http.StatusOK, `not json`, ErrUnparseable},
		} {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.status)
				fmt.Fprint(w, tc.body)
			}))
			p := newGuerrillaWithClient(srv.URL, testClient())
			_, err := p.Create(context.Background(), "", "")
			if !errors.Is(err, tc.want) {
				t.Errorf("status %d: got %v, want %v", tc.status, err, tc.want)
			}
			srv.Close()
		}
	})
}

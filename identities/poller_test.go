package identities

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/abdelrhmansilem/virusai/db"
)

func pollerTestDB(t *testing.T) *db.DB {
	t.Helper()
	raw := os.Getenv("VIRUSAI_PG_DSN")
	u, err := url.Parse(raw)
	if raw == "" || err != nil || u.Path == "" {
		t.Skip("no VIRUSAI_PG_DSN configured")
	}
	u.Path = "/virusai_identities_test"
	d, err := db.Open(u.String())
	if err != nil {
		// A migration-state mismatch means the database answered and disagrees
		// with this binary: every test in the package would run nothing, and a
		// skip would report that as a green. Only a genuinely absent database is
		// a skip.
		if errors.Is(err, db.ErrMigrationStateMismatch) {
			t.Fatalf("test database disagrees with this binary's migrations (drop it and re-run): %v", err)
		}
		t.Skipf("postgres unavailable: %v", err)
	}
	t.Setenv("VIRUSAI_SECRET_KEY", base64.StdEncoding.EncodeToString([]byte("0123456789abcdef0123456789abcdef")))
	if err := d.InitSecrets(t.TempDir()); err != nil {
		t.Fatalf("InitSecrets: %v", err)
	}
	t.Cleanup(func() { d.Close() })
	return d
}

type fakeClock struct{ t time.Time }

func (f *fakeClock) now() time.Time        { return f.t }
func (f *fakeClock) sleep(d time.Duration) { f.t = f.t.Add(d) }

type mockProvider struct {
	refs     []MessageRef
	failWith error
}

func (m *mockProvider) Name() string                                     { return "guerrilla" }
func (m *mockProvider) Privacy() Privacy                                 { return PrivacySession }
func (m *mockProvider) Available(context.Context, string) (bool, string) { return true, "" }
func (m *mockProvider) Create(context.Context, string, string) (Account, error) {
	return Account{Address: "mock@guerrillamailblock.com"}, nil
}
func (m *mockProvider) List(context.Context, *Account, string) ([]MessageRef, error) {
	if m.failWith != nil {
		return nil, m.failWith
	}
	refs := m.refs
	m.refs = nil
	return refs, nil
}
func (m *mockProvider) Fetch(_ context.Context, _ Account, ref MessageRef, _ string) (Message, error) {
	return Message{
		ProviderID: ref.ID, ReceivedAt: ref.ReceivedAt,
		From: "noreply@target.example", Subject: "Verify",
		Text: fmt.Sprintf("order 12345678 shipped. Code: 4821 ref %s", ref.ID),
		HTML: fmt.Sprintf("<p>order 12345678 shipped. Code: 4821 ref %s</p>", ref.ID),
	}, nil
}
func (m *mockProvider) Release(context.Context, Account, string) error { return nil }

type pollerFixture struct {
	store      *db.DB
	identityID int64
	provider   *mockProvider
	poller     *Poller
}

func newPollerFixture(t *testing.T, tag string) *pollerFixture {
	t.Helper()
	store := pollerTestDB(t)
	task, err := store.CreateTask("identities poller "+tag, "goal", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = store.DeleteTaskCascade(task.ID, false, true) })
	it, err := store.CreateIdentity(task.ID, db.IdentityInput{
		Provider: "guerrilla", Address: tag + "@guerrillamailblock.com",
		Session: `{"sid_token":"sid","seq":"0"}`,
	})
	if err != nil {
		t.Fatal(err)
	}
	clock := &fakeClock{t: time.Now().UTC()}
	provider := &mockProvider{}
	return &pollerFixture{
		store: store, identityID: it.ID, provider: provider,
		poller: &Poller{
			Store:       store,
			ProviderFor: func(string) (Provider, error) { return provider, nil },
			Now:         clock.now, Sleep: clock.sleep,
		},
	}
}

func TestPoller(t *testing.T) {
	t.Run("ClampWait", func(t *testing.T) {
		a := clampWait(WaitOptions{Timeout: time.Second, Interval: time.Second})
		if a.timeout != 10*time.Second || a.interval < 4*time.Second || a.maxPolls > 45 {
			t.Fatalf("clamped low = %+v", a)
		}
		b := clampWait(WaitOptions{Timeout: 900 * time.Second, Interval: time.Second})
		if b.timeout != 180*time.Second || b.maxPolls > 45 {
			t.Fatalf("clamped high = %+v", b)
		}
		c := clampWait(WaitOptions{})
		if c.timeout != defaultWaitTimeout || c.interval != defaultWaitInterval || c.want != "any" {
			t.Fatalf("defaults = %+v", c)
		}
	})

	t.Run("MessageArrivedBeforeWait", func(t *testing.T) {
		f := newPollerFixture(t, "before")
		_, _, err := f.store.IngestIdentityMessage(f.identityID, db.NewIdentityMessage{
			ProviderMsgID: "old-1", ReceivedAt: time.Now().Add(-time.Minute),
			From: "noreply@target.example", Subject: "Verify", BodyText: "code 4821",
			OTP: "4821", OTPConfidence: "high", Link: "https://target.example/verify",
			BodySHA256: "old-sha",
		})
		if err != nil {
			t.Fatal(err)
		}
		r, err := f.poller.Wait(context.Background(), f.identityID, "agent", WaitOptions{})
		if err != nil || r.Status != "received" || r.Message == nil || r.Message.ProviderMsgID != "old-1" {
			t.Fatalf("wait = %+v, %v", r, err)
		}
		if r.Polls != 1 {
			t.Fatalf("polls = %d, want 1", r.Polls)
		}
	})

	t.Run("TwoMessagesOneInterval", func(t *testing.T) {
		f := newPollerFixture(t, "two")
		now := time.Now().UTC()
		f.provider.refs = []MessageRef{{ID: "n1", ReceivedAt: now}, {ID: "n2", ReceivedAt: now.Add(time.Second)}}
		r1, err := f.poller.Wait(context.Background(), f.identityID, "agent", WaitOptions{})
		if err != nil || r1.Status != "received" || r1.Message.ProviderMsgID != "n1" {
			t.Fatalf("first wait = %+v, %v", r1, err)
		}
		r2, err := f.poller.Wait(context.Background(), f.identityID, "agent", WaitOptions{})
		if err != nil || r2.Status != "received" || r2.Message.ProviderMsgID != "n2" {
			t.Fatalf("second wait = %+v, %v", r2, err)
		}
		if r1.Message.ProviderMsgID == r2.Message.ProviderMsgID {
			t.Fatal("same message delivered twice")
		}
	})

	t.Run("Timeout", func(t *testing.T) {
		f := newPollerFixture(t, "timeout")
		r, err := f.poller.Wait(context.Background(), f.identityID, "agent", WaitOptions{Timeout: 10 * time.Second, Interval: 4 * time.Second})
		if err != nil || r.Status != "timeout" {
			t.Fatalf("wait = %+v, %v", r, err)
		}
		msgs, err := f.store.IdentityMessages(f.identityID, false)
		if err != nil || len(msgs) != 0 {
			t.Fatalf("timeout created %d rows: %+v, %v", len(msgs), msgs, err)
		}
	})

	t.Run("TaskCancelled", func(t *testing.T) {
		f := newPollerFixture(t, "cancel")
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		r, err := f.poller.Wait(ctx, f.identityID, "agent", WaitOptions{})
		if err != nil || r.Status != "timeout" || r.Reason != "cancelled" {
			t.Fatalf("wait = %+v, %v", r, err)
		}
	})

	t.Run("ProviderErrorIsNotEmpty", func(t *testing.T) {
		f := newPollerFixture(t, "provider")
		f.provider.failWith = ErrProviderRefused
		r, err := f.poller.Wait(context.Background(), f.identityID, "agent", WaitOptions{})
		if err != nil || r.Status != "provider_error" {
			t.Fatalf("wait = %+v, %v", r, err)
		}
		msgs, err := f.store.IdentityMessages(f.identityID, false)
		if err != nil || len(msgs) != 0 {
			t.Fatalf("provider error created %d rows", len(msgs))
		}
	})
}

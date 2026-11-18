package identities

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/abdelrhmansilem/virusai/db"
)

const (
	minWaitTimeout      = 10 * time.Second
	maxWaitTimeout      = 180 * time.Second
	defaultWaitTimeout  = 90 * time.Second
	minWaitInterval     = 4 * time.Second
	maxWaitInterval     = 30 * time.Second
	defaultWaitInterval = 5 * time.Second
	maxWaitPolls        = 45
)

type WaitOptions struct {
	Timeout  time.Duration
	Interval time.Duration
	Want     string // any | code | link
}

type waitPlan struct {
	timeout, interval time.Duration
	want              string
	maxPolls          int
}

// clampWait bounds the wait before any clock is read: 180s is a hard ceiling,
// there is no "0 = unlimited", and the poll count is capped independently of
// arithmetic so a clock change cannot extend a wait.
func clampWait(o WaitOptions) waitPlan {
	if o.Timeout <= 0 {
		o.Timeout = defaultWaitTimeout
	}
	if o.Timeout < minWaitTimeout {
		o.Timeout = minWaitTimeout
	}
	if o.Timeout > maxWaitTimeout {
		o.Timeout = maxWaitTimeout
	}
	if o.Interval <= 0 {
		o.Interval = defaultWaitInterval
	}
	if o.Interval < minWaitInterval {
		o.Interval = minWaitInterval
	}
	if o.Interval > maxWaitInterval {
		o.Interval = maxWaitInterval
	}
	if o.Want == "" {
		o.Want = "any"
	}
	attempts := int(o.Timeout/o.Interval) + 1
	if attempts > maxWaitPolls {
		attempts = maxWaitPolls
	}
	return waitPlan{timeout: o.Timeout, interval: o.Interval, want: o.Want, maxPolls: attempts}
}

type identityStore interface {
	GetIdentity(int64) (db.Identity, error)
	ClaimUndelivered(int64, string) (db.IdentityMessage, error)
	ClaimMessageByID(int64, int64, string) (db.IdentityMessage, error)
	IdentityMessages(int64, bool) ([]db.IdentityMessage, error)
	GetIdentityMessageByProviderID(int64, string) (db.IdentityMessage, error)
	IngestIdentityMessage(int64, db.NewIdentityMessage) (db.IdentityMessage, bool, error)
	UpdateIdentitySession(int64, string) error
}

type Poller struct {
	Store       identityStore
	ProviderFor func(name string) (Provider, error)
	Now         func() time.Time
	Sleep       func(time.Duration)
}

type WaitResult struct {
	Status        string
	WaitedSeconds float64
	Polls         int
	Message       *db.IdentityMessage
	Reason        string
}

type CheckResult struct {
	New           int
	Messages      []db.IdentityMessage
	ProviderState string
}

func (p *Poller) now() time.Time {
	if p.Now != nil {
		return p.Now()
	}
	return time.Now()
}

func (p *Poller) sleep(d time.Duration) {
	if p.Sleep != nil {
		p.Sleep(d)
		return
	}
	time.Sleep(d)
}

func (p *Poller) providerFor(name string) (Provider, error) {
	if p.ProviderFor != nil {
		return p.ProviderFor(name)
	}
	switch name {
	case "guerrilla":
		return newGuerrilla(""), nil
	case "maildrop":
		return newMaildrop(""), nil
	default:
		return nil, fmt.Errorf("identities: unknown provider %q", name)
	}
}

func matchesWant(m db.IdentityMessage, want string) bool {
	switch want {
	case "code":
		return m.OTP != ""
	case "link":
		return m.Link != ""
	default:
		return true
	}
}

// tryClaim takes the oldest undelivered message for "any"; for a filtered wait
// it peeks first so a non-matching message is not consumed.
func (p *Poller) tryClaim(identityID int64, to, want string) (*db.IdentityMessage, error) {
	if want == "any" {
		msg, err := p.Store.ClaimUndelivered(identityID, to)
		if err == nil {
			return &msg, nil
		}
		if errors.Is(err, db.ErrNoUndeliveredMessage) {
			return nil, nil
		}
		return nil, err
	}
	msgs, err := p.Store.IdentityMessages(identityID, true)
	if err != nil {
		return nil, err
	}
	for _, m := range msgs {
		if !matchesWant(m, want) {
			continue
		}
		claimed, err := p.Store.ClaimMessageByID(identityID, m.ID, to)
		if err == nil {
			return &claimed, nil
		}
		if errors.Is(err, db.ErrNoUndeliveredMessage) {
			continue
		}
		return nil, err
	}
	return nil, nil
}

// pollOnce performs one List -> Fetch -> Insert cycle. It returns the number of
// newly stored messages and all undelivered rows after the insert.
func (p *Poller) pollOnce(ctx context.Context, identityID int64, to string) (int, []db.IdentityMessage, error) {
	it, err := p.Store.GetIdentity(identityID)
	if err != nil {
		return 0, nil, err
	}
	if it.State != "active" {
		return 0, nil, fmt.Errorf("%w: identity %s", db.ErrIdentityNotFound, it.State)
	}
	if it.ExpiresAt != nil && !it.ExpiresAt.IsZero() && p.now().After(*it.ExpiresAt) {
		return 0, nil, fmt.Errorf("%w: provider expiry", ErrExpired)
	}
	provider, err := p.providerFor(it.Provider)
	if err != nil {
		return 0, nil, err
	}
	acct := Account{Address: it.Address, Session: it.SessionRef}
	refs, err := provider.List(ctx, &acct, "")
	if err != nil {
		return 0, nil, err
	}
	if acct.Session != it.SessionRef {
		if err := p.Store.UpdateIdentitySession(identityID, acct.Session); err != nil {
			return 0, nil, err
		}
	}
	newCount := 0
	for _, ref := range refs {
		if _, err := p.Store.GetIdentityMessageByProviderID(identityID, ref.ID); err == nil {
			continue
		}
		msg, err := provider.Fetch(ctx, acct, ref, "")
		if err != nil {
			return newCount, nil, err
		}
		ex := Extract(ExtractInput{Text: msg.Text, RawHTML: msg.HTML, From: msg.From})
		raw, _ := json.Marshal(ex.Score)
		var score db.IdentityScore
		_ = json.Unmarshal(raw, &score)
		_, isNew, err := p.Store.IngestIdentityMessage(identityID, db.NewIdentityMessage{
			ProviderMsgID: msg.ProviderID, ReceivedAt: msg.ReceivedAt, From: msg.From,
			Subject: msg.Subject, BodyText: msg.Text, BodyHTML: msg.HTML,
			OTP: ex.OTP, Link: ex.Link, OTPConfidence: ex.OTPConfidence,
			Score: score, RawHead: msg.RawHeaders,
		})
		if err != nil {
			return newCount, nil, err
		}
		if isNew {
			newCount++
		}
	}
	pending, err := p.Store.IdentityMessages(identityID, true)
	return newCount, pending, err
}

// Check is the non-blocking fetch used by the UI poll endpoint.
func (p *Poller) Check(ctx context.Context, identityID int64, to string) (CheckResult, error) {
	n, msgs, err := p.pollOnce(ctx, identityID, to)
	if err != nil {
		if errors.Is(err, ErrRateLimited) || errors.Is(err, ErrProviderRefused) || errors.Is(err, ErrUnparseable) {
			return CheckResult{ProviderState: "error:" + err.Error(), Messages: msgs}, nil
		}
		return CheckResult{}, err
	}
	return CheckResult{New: n, Messages: msgs, ProviderState: "ok"}, nil
} // Wait is the bounded wait. It claims first (so a message that arrived before
// the wait is returned immediately), then polls List/Fetch/Insert, and stops on
// timeout, cancellation, expiry, provider refusal or the attempt cap.
func (p *Poller) Wait(ctx context.Context, identityID int64, to string, opts WaitOptions) (WaitResult, error) {
	plan := clampWait(opts)
	start := p.now()
	result := func(status, reason string, polls int) WaitResult {
		return WaitResult{Status: status, WaitedSeconds: p.now().Sub(start).Seconds(), Polls: polls, Reason: reason}
	}
	for poll := 0; poll < plan.maxPolls; poll++ {
		select {
		case <-ctx.Done():
			return result("timeout", "cancelled", poll), nil
		default:
		}
		polls := poll + 1
		msg, err := p.tryClaim(identityID, to, plan.want)
		if err != nil {
			return WaitResult{}, err
		}
		if msg != nil {
			r := result("received", "", polls)
			r.Message = msg
			return r, nil
		}
		_, pending, err := p.pollOnce(ctx, identityID, to)
		if err != nil {
			if errors.Is(err, ErrRateLimited) || errors.Is(err, ErrProviderRefused) || errors.Is(err, ErrUnparseable) {
				return result("provider_error", err.Error(), polls), nil
			}
			if errors.Is(err, ErrExpired) {
				return result("expired", err.Error(), polls), nil
			}
			return WaitResult{}, err
		}
		_ = pending
		msg, err = p.tryClaim(identityID, to, plan.want)
		if err != nil {
			return WaitResult{}, err
		}
		if msg != nil {
			r := result("received", "", polls)
			r.Message = msg
			return r, nil
		}
		if p.now().Sub(start) >= plan.timeout {
			return result("timeout", "deadline", polls), nil
		}
		p.sleep(plan.interval)
	}
	return result("timeout", "attempt cap", plan.maxPolls), nil
}

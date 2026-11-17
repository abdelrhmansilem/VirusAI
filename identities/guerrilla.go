package identities

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const guerrillaBase = "https://api.guerrillamail.com/ajax.php"

type guerrilla struct {
	base   string
	client *http.Client
}

func newGuerrilla(base string) *guerrilla {
	if base == "" {
		base = guerrillaBase
	}
	return &guerrilla{base: base, client: productionClient()}
}

func newGuerrillaWithClient(base string, c *http.Client) *guerrilla {
	if base == "" {
		base = guerrillaBase
	}
	return &guerrilla{base: base, client: c}
}

func (g *guerrilla) Name() string                                     { return "guerrilla" }
func (g *guerrilla) Privacy() Privacy                                 { return PrivacySession }
func (g *guerrilla) Available(context.Context, string) (bool, string) { return true, "" }

type guerrillaSession struct {
	SidToken string `json:"sid_token"`
	Seq      string `json:"seq"`
}

func (g *guerrilla) session(acct Account) (guerrillaSession, error) {
	var s guerrillaSession
	if acct.Session != "" && json.Unmarshal([]byte(acct.Session), &s) != nil {
		s.SidToken = acct.Session // legacy raw token
	}
	if s.Seq == "" {
		s.Seq = "0"
	}
	if s.SidToken == "" {
		return s, fmt.Errorf("%w: guerrilla session missing sid_token", ErrUnparseable)
	}
	return s, nil
}

func jsonFlexibleString(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var n json.Number
	if json.Unmarshal(raw, &n) == nil {
		return n.String()
	}
	return ""
}

func flexibleTime(raw json.RawMessage) time.Time {
	s := jsonFlexibleString(raw)
	if s == "" {
		return time.Now().UTC()
	}
	if sec, err := strconv.ParseInt(s, 10, 64); err == nil {
		return time.Unix(sec, 0).UTC()
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t.UTC()
	}
	return time.Now().UTC()
}

func (g *guerrilla) call(ctx context.Context, params url.Values, sid string) (map[string]json.RawMessage, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, g.base+"?"+params.Encode(), nil)
	if err != nil {
		return nil, err
	}
	if sid != "" {
		req.AddCookie(&http.Cookie{Name: "SUBSCR", Value: sid})
	}
	resp, err := g.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: guerrilla: %v", ErrProviderRefused, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, fmt.Errorf("%w: guerrilla read: %v", ErrUnparseable, err)
	}
	if resp.StatusCode == http.StatusTooManyRequests {
		return nil, fmt.Errorf("%w: guerrilla status %d", ErrRateLimited, resp.StatusCode)
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("%w: guerrilla status %d", ErrProviderRefused, resp.StatusCode)
	}
	var out map[string]json.RawMessage
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, fmt.Errorf("%w: guerrilla: %v", ErrUnparseable, err)
	}
	if raw, ok := out["err"]; ok && string(raw) != "null" && string(raw) != `""` {
		return nil, fmt.Errorf("%w: guerrilla: %s", ErrProviderRefused, jsonFlexibleString(raw))
	}
	return out, nil
}

func jsonField(m map[string]json.RawMessage, key string) string {
	if raw, ok := m[key]; ok {
		return jsonFlexibleString(raw)
	}
	return ""
}

// Create mints a session-bound address. The seq cursor lives inside Session so
// it is persisted (sealed) with the identity and survives a restart.
func (g *guerrilla) Create(ctx context.Context, username, key string) (Account, error) {
	if username != "" && !ValidUsername(username) {
		return Account{}, fmt.Errorf("identities: invalid username %q", username)
	}
	resp, err := g.call(ctx, url.Values{"f": {"get_email_address"}, "lang": {"en"}}, "")
	if err != nil {
		return Account{}, err
	}
	sid := jsonField(resp, "sid_token")
	addr := jsonField(resp, "email_addr")
	if sid == "" || addr == "" {
		return Account{}, fmt.Errorf("%w: guerrilla create missing sid_token/email_addr", ErrUnparseable)
	}
	if username != "" {
		p := url.Values{"f": {"set_email_user"}, "email_user": {username}, "lang": {"en"}, "sid_token": {sid}}
		r, err := g.call(ctx, p, sid)
		if err != nil {
			return Account{}, err
		}
		if a := jsonField(r, "email_addr"); a != "" {
			addr = a
		}
	}
	now := time.Now().UTC()
	raw, _ := json.Marshal(guerrillaSession{SidToken: sid, Seq: "0"})
	return Account{Address: addr, Session: string(raw), Cursor: "0", Created: now, ExpiresAt: now.Add(time.Hour)}, nil
}

// List fetches only ids after the stored seq, then advances the cursor in place
// so the caller can persist the updated sealed session.
func (g *guerrilla) List(ctx context.Context, acct *Account, key string) ([]MessageRef, error) {
	s, err := g.session(*acct)
	if err != nil {
		return nil, err
	}
	p := url.Values{"f": {"check_email"}, "seq": {s.Seq}, "lang": {"en"}, "sid_token": {s.SidToken}}
	resp, err := g.call(ctx, p, s.SidToken)
	if err != nil {
		return nil, err
	}
	if seq := jsonField(resp, "seq"); seq != "" {
		s.Seq = seq
		acct.Cursor = seq
		if raw, mErr := json.Marshal(s); mErr == nil {
			acct.Session = string(raw)
		}
	}
	var list []struct {
		MailID   string          `json:"mail_id"`
		MailDate json.RawMessage `json:"mail_date"`
	}
	if raw, ok := resp["list"]; ok {
		if err := json.Unmarshal(raw, &list); err != nil {
			return nil, fmt.Errorf("%w: guerrilla list: %v", ErrUnparseable, err)
		}
	}
	refs := make([]MessageRef, 0, len(list))
	for _, it := range list {
		if strings.TrimSpace(it.MailID) == "" {
			continue
		}
		refs = append(refs, MessageRef{ID: it.MailID, ReceivedAt: flexibleTime(it.MailDate)})
	}
	return refs, nil
}

func (g *guerrilla) Fetch(ctx context.Context, acct Account, ref MessageRef, key string) (Message, error) {
	s, err := g.session(acct)
	if err != nil {
		return Message{}, err
	}
	p := url.Values{"f": {"fetch_email"}, "email_id": {ref.ID}, "sid_token": {s.SidToken}, "lang": {"en"}}
	resp, err := g.call(ctx, p, s.SidToken)
	if err != nil {
		return Message{}, err
	}
	body := jsonField(resp, "mail_body")
	return Message{
		ProviderID: ref.ID,
		ReceivedAt: ref.ReceivedAt,
		From:       jsonField(resp, "mail_from"),
		Subject:    jsonField(resp, "mail_subject"),
		HTML:       body,
		Text:       RenderText(body),
	}, nil
}

// Release is best-effort: a session mailbox expires on its own after an hour.
// Local state in the DB is authoritative.
func (g *guerrilla) Release(context.Context, Account, string) error { return nil }

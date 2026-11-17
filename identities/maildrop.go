package identities

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const maildropBase = "https://api.maildrop.cc/graphql"

type maildrop struct {
	base   string
	client *http.Client
}

func newMaildrop(base string) *maildrop {
	if base == "" {
		base = maildropBase
	}
	return &maildrop{base: base, client: productionClient()}
}

func newMaildropWithClient(base string, c *http.Client) *maildrop {
	if base == "" {
		base = maildropBase
	}
	return &maildrop{base: base, client: c}
}

func (m *maildrop) Name() string                                     { return "maildrop" }
func (m *maildrop) Privacy() Privacy                                 { return PrivacyPublic }
func (m *maildrop) Available(context.Context, string) (bool, string) { return true, "" }

type gqlRequest struct {
	Query     string            `json:"query"`
	Variables map[string]string `json:"variables"`
}

// call sends a parameterised GraphQL document. The username never enters the
// query string: it is validated first and passed as a variable.
func (m *maildrop) call(ctx context.Context, query string, vars map[string]string) (map[string]json.RawMessage, error) {
	payload, err := json.Marshal(gqlRequest{Query: query, Variables: vars})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, m.base, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := m.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: maildrop: %v", ErrProviderRefused, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, fmt.Errorf("%w: maildrop read: %v", ErrUnparseable, err)
	}
	if resp.StatusCode == http.StatusTooManyRequests {
		return nil, fmt.Errorf("%w: maildrop status %d", ErrRateLimited, resp.StatusCode)
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("%w: maildrop status %d", ErrProviderRefused, resp.StatusCode)
	}
	var out struct {
		Data   map[string]json.RawMessage `json:"data"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, fmt.Errorf("%w: maildrop: %v", ErrUnparseable, err)
	}
	if len(out.Errors) > 0 {
		return nil, fmt.Errorf("%w: maildrop: %s", ErrProviderRefused, out.Errors[0].Message)
	}
	if out.Data == nil {
		return nil, fmt.Errorf("%w: maildrop response has no data", ErrUnparseable)
	}
	return out.Data, nil
}

func (m *maildrop) localPart(addr string) (string, error) {
	lp := strings.SplitN(addr, "@", 2)[0]
	if !ValidUsername(lp) {
		return "", fmt.Errorf("identities: invalid maildrop local part %q", lp)
	}
	return lp, nil
}

const maildropInboxQuery = `query Inbox($username: String!) { inbox(username: $username) { id from subject date } }`

func (m *maildrop) inbox(ctx context.Context, username string) ([]MessageRef, error) {
	data, err := m.call(ctx, maildropInboxQuery, map[string]string{"username": username})
	if err != nil {
		return nil, err
	}
	raw, ok := data["inbox"]
	if !ok || string(raw) == "null" {
		return nil, fmt.Errorf("%w: maildrop inbox missing", ErrUnparseable)
	}
	var list []struct {
		ID      string          `json:"id"`
		From    string          `json:"from"`
		Subject string          `json:"subject"`
		Date    json.RawMessage `json:"date"`
	}
	if err := json.Unmarshal(raw, &list); err != nil {
		return nil, fmt.Errorf("%w: maildrop inbox: %v", ErrUnparseable, err)
	}
	refs := make([]MessageRef, 0, len(list))
	for _, it := range list {
		if strings.TrimSpace(it.ID) == "" {
			continue
		}
		refs = append(refs, MessageRef{ID: it.ID, ReceivedAt: flexibleTime(it.Date)})
	}
	return refs, nil
}

// Create performs one inbox query to prove reachability. Maildrop mailboxes are
// created on first delivery; a parse failure must not look like an empty inbox.
func (m *maildrop) Create(ctx context.Context, username, key string) (Account, error) {
	if !ValidUsername(username) {
		return Account{}, fmt.Errorf("identities: invalid username %q", username)
	}
	if _, err := m.inbox(ctx, username); err != nil {
		return Account{}, err
	}
	return Account{Address: username + "@maildrop.cc", Created: time.Now().UTC()}, nil
}

func (m *maildrop) List(ctx context.Context, acct *Account, key string) ([]MessageRef, error) {
	lp, err := m.localPart(acct.Address)
	if err != nil {
		return nil, err
	}
	return m.inbox(ctx, lp)
}

const maildropFetchQuery = `query Mail($id: String!, $username: String!) { mail(id: $id, username: $username) { id from subject date body } }`

func (m *maildrop) Fetch(ctx context.Context, acct Account, ref MessageRef, key string) (Message, error) {
	lp, err := m.localPart(acct.Address)
	if err != nil {
		return Message{}, err
	}
	data, err := m.call(ctx, maildropFetchQuery, map[string]string{"id": ref.ID, "username": lp})
	if err != nil {
		return Message{}, err
	}
	raw, ok := data["mail"]
	if !ok || string(raw) == "null" {
		return Message{}, fmt.Errorf("%w: maildrop mail %s missing", ErrUnparseable, ref.ID)
	}
	var msg struct {
		ID      string          `json:"id"`
		From    string          `json:"from"`
		Subject string          `json:"subject"`
		Date    json.RawMessage `json:"date"`
		Body    string          `json:"body"`
	}
	if err := json.Unmarshal(raw, &msg); err != nil {
		return Message{}, fmt.Errorf("%w: maildrop mail: %v", ErrUnparseable, err)
	}
	return Message{
		ProviderID: ref.ID,
		ReceivedAt: ref.ReceivedAt,
		From:       msg.From,
		Subject:    msg.Subject,
		HTML:       msg.Body,
		Text:       RenderText(msg.Body),
	}, nil
}

// Release is a no-op: a public mailbox has no session to tear down and expires
// on its own. The local DB state is authoritative.
func (m *maildrop) Release(context.Context, Account, string) error { return nil }

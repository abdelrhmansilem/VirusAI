package identities

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
)

// Privacy distinguishes a session-bound mailbox from a public one.
type Privacy int

const (
	PrivacySession Privacy = iota // Guerrilla: mailbox lives in a provider session
	PrivacyPublic                 // Maildrop: mailbox is a public local part
)

// tasks.md name for the session-bound privacy level.
const PrivacyPrivate = PrivacySession

var (
	ErrProviderRefused = errors.New("identities: provider refused the request")
	ErrRateLimited     = errors.New("identities: provider rate limited the request")
	ErrNoMessages      = errors.New("identities: no messages")
	ErrExpired         = errors.New("identities: identity expired")
	ErrUnparseable     = errors.New("identities: provider response unparseable")
	ErrHostNotAllowed  = errors.New("identities: host not allowlisted")

	// tasks.md aliases: same sentinels, so errors.Is stays coherent.
	ErrProviderDown    = ErrProviderRefused
	ErrIdentityExpired = ErrExpired
)

type Account struct {
	Address   string
	Session   string // sealed at rest by db/secrets.go
	Cursor    string // provider-side cursor, empty on first poll
	Created   time.Time
	ExpiresAt time.Time // zero = no provider-side expiry
}

type MessageRef struct {
	ID         string
	ReceivedAt time.Time
}

type Message struct {
	ProviderID string
	ReceivedAt time.Time
	From       string
	Subject    string
	Text       string
	HTML       string
	RawHeaders string
}

type Provider interface {
	Name() string
	Privacy() Privacy
	Available(ctx context.Context, key string) (bool, string)
	Create(ctx context.Context, username, key string) (Account, error)
	List(ctx context.Context, acct *Account, key string) ([]MessageRef, error)
	Fetch(ctx context.Context, acct Account, ref MessageRef, key string) (Message, error)
	Release(ctx context.Context, acct Account, key string) error
}

// allowedHosts is compiled in. No constructor argument, config key, env var or
// DB row widens it. The only injection seam is the allow func passed to
// newEndpointClient, which tests use to point at an httptest server.
var allowedHosts = map[string]bool{
	"api.guerrillamail.com": true,
	"api.maildrop.cc":       true,
}

func allowHost(host string) error {
	h := strings.ToLower(strings.TrimSpace(host))
	if allowedHosts[h] {
		return nil
	}
	return fmt.Errorf("%w: %s", ErrHostNotAllowed, host)
}

// UsernamePattern is the only free-text field that ever reaches a provider.
// It is validated before a request or a GraphQL document is built, so no
// identity parameter can be turned into a URL or an injected query fragment.
var UsernamePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{2,23}$`)

func ValidUsername(s string) bool { return UsernamePattern.MatchString(s) }

// Exported constructors for production wiring (servers and agent tools).
// Tests use the package-local constructors with an httptest base URL and client.
func NewGuerrilla() Provider { return newGuerrilla("") }
func NewMaildrop() Provider  { return newMaildrop("") }

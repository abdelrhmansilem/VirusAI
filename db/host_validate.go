package db

import (
	"errors"
	"fmt"
	"net"
	"strings"
)

// ErrTextInvalid marks a text value that Postgres cannot store. It is reported
// per item, before any statement runs, so one bad value never takes the batch.
var ErrTextInvalid = errors.New("invalid text value")

// ValidateText rejects the bytes a Postgres text column cannot hold. NUL aborts
// the surrounding transaction (SQLSTATE 25P02), which in a batch meant the item
// failed with a database error instead of its real reason and the rest of the
// batch was lost with it. Other control bytes are refused too: they are not
// content, and they only ever arrive from something that was not a field value.
// Tab, newline and carriage return stay allowed - they are legitimate in
// descriptions and titles.
func ValidateText(field, value string) error {
	for i := 0; i < len(value); i++ {
		c := value[i]
		if c == 0x00 {
			return fmt.Errorf("%w: %s contains a NUL byte at offset %d; remove it from the value", ErrTextInvalid, field, i)
		}
		if (c < 0x20 && c != '\t' && c != '\n' && c != '\r') || c == 0x7f {
			return fmt.Errorf("%w: %s contains a control byte (0x%02x) at offset %d; remove it from the value", ErrTextInvalid, field, c, i)
		}
	}
	return nil
}

// ValidateTextFields checks name/value pairs in order and returns the first
// failure, so a caller names the field it rejected.
func ValidateTextFields(pairs ...string) error {
	for i := 0; i+1 < len(pairs); i += 2 {
		if err := ValidateText(pairs[i], pairs[i+1]); err != nil {
			return err
		}
	}
	return nil
}

// ErrHostInvalid marks a value that is about to be stored as a host - an asset
// domain or a scope row - and is not one. The callers report it per item, so one
// bad entry never costs the rest of a batch.
var ErrHostInvalid = errors.New("invalid host")

// NormalizeHost validates a value that is about to be stored as a host and
// returns its normalized form: lowercase, no trailing dot, IP literals in their
// canonical form.
//
// It exists because the database does not refuse a bad host: a NUL byte in the
// value aborts the surrounding transaction (SQLSTATE 25P02), so one poisoned
// string from target content could take down a whole insert_assets batch, and
// values that are not hosts at all - a path, a URL, userinfo, a query, a tab, a
// homoglyph - were stored as scope rows and asset domains that read as though
// they authorized something they do not. The shape is checked here, before any
// statement runs.
//
// A host is either an IP literal or a DNS name: ASCII only (IDN must arrive in
// punycode), no scheme, path, query, userinfo or port, no control bytes, no
// empty label, labels of 1-63 characters that start and end alphanumeric.
func NormalizeHost(raw string) (string, error) {
	v := strings.Trim(raw, " \t\r\n")
	if v == "" {
		return "", fmt.Errorf("%w: the value is empty", ErrHostInvalid)
	}
	for i := 0; i < len(v); i++ {
		c := v[i]
		if c < 0x20 || c == 0x7f {
			return "", fmt.Errorf("%w: %q contains a control byte (0x%02x); a host carries no control characters", ErrHostInvalid, v, c)
		}
		if c >= 0x80 {
			return "", fmt.Errorf("%w: %q contains a non-ASCII byte; register internationalized hosts in their punycode (xn--) form", ErrHostInvalid, v)
		}
	}
	if strings.ContainsAny(v, "/\\?#@") {
		return "", fmt.Errorf("%w: %q is not a bare host; drop the scheme, path, query or userinfo and pass only the host", ErrHostInvalid, v)
	}
	if strings.Contains(v, ":") {
		// An IPv6 literal is the one place a colon belongs.
		if ip := net.ParseIP(v); ip != nil {
			return ip.String(), nil
		}
		return "", fmt.Errorf("%w: %q is not a bare host; drop the port and pass only the host", ErrHostInvalid, v)
	}

	host := strings.ToLower(v)
	host = strings.TrimSuffix(host, ".")
	if host == "" {
		return "", fmt.Errorf("%w: %q has no host left after normalization", ErrHostInvalid, v)
	}
	if ip := net.ParseIP(host); ip != nil {
		return ip.String(), nil
	}
	if strings.HasPrefix(host, ".") || strings.HasSuffix(host, ".") || strings.Contains(host, "..") {
		return "", fmt.Errorf("%w: %q has an empty label; pass a complete host such as example.com", ErrHostInvalid, v)
	}
	if len(host) > 253 {
		return "", fmt.Errorf("%w: %q is longer than 253 characters", ErrHostInvalid, v)
	}
	for _, label := range strings.Split(host, ".") {
		if len(label) == 0 || len(label) > 63 {
			return "", fmt.Errorf("%w: %q has a label that is not 1-63 characters", ErrHostInvalid, v)
		}
		if label[0] == '-' || label[len(label)-1] == '-' {
			return "", fmt.Errorf("%w: %q has a label that starts or ends with a hyphen", ErrHostInvalid, v)
		}
		for i := 0; i < len(label); i++ {
			c := label[i]
			if (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-' {
				continue
			}
			return "", fmt.Errorf("%w: %q has a character that is not valid in a host name (allowed: a-z, 0-9, hyphen between labels)", ErrHostInvalid, v)
		}
	}
	return host, nil
}

package server

// 021 T006: the lab allowlist the lab-only policy reads.
//
// The external engine's container does not inherit this product's scope gate, so
// the only thing standing between it and a network is this list. That makes two
// properties load-bearing:
//
//  1. An empty list authorizes nothing. Fail-closed is the default, not a mode.
//  2. A private or loopback address is not "local, therefore fine". RFC1918,
//     loopback, link-local and the cloud metadata address are exactly what an
//     operator would point a scanner at by accident, so they must be on the list
//     like any other target - `intercept.IsBlockedOrPrivate` is reused here to say
//     so out loud rather than to wave them through.
//
// Entries are exact hosts or CIDRs. No wildcards: `*.example.com` would
// authorize every subdomain that ever exists, which is more than the operator
// wrote down.

import (
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"strconv"
	"strings"

	"github.com/abdelrhmansilem/virusai/db"
	"github.com/abdelrhmansilem/virusai/intercept"
)

// LabAllowlist is a parsed allowlist. The zero value authorizes nothing.
type LabAllowlist struct {
	hosts map[string]struct{}
	nets  []netip.Prefix
}

// ParseLabAllowlist normalises every entry and refuses the ones the matcher
// could never honour: a port, a path, a wildcard, a malformed CIDR. An entry
// that silently never matches is worse than a refused one, because the operator
// believes the target is on the list.
func ParseLabAllowlist(entries []string) (LabAllowlist, error) {
	a := LabAllowlist{hosts: make(map[string]struct{}, len(entries))}
	for _, raw := range entries {
		entry := strings.TrimSpace(raw)
		if entry == "" {
			continue
		}
		if strings.Contains(entry, "*") {
			return a, fmt.Errorf("allowlist entry %q is a wildcard; the list takes exact hosts and CIDRs", entry)
		}
		if strings.Contains(entry, "/") {
			prefix, err := netip.ParsePrefix(entry)
			if err != nil {
				return a, fmt.Errorf("allowlist entry %q is not a CIDR: %w", entry, err)
			}
			// A zero-length prefix is every address. The policy this list serves
			// is "lab only", and no lab is the whole internet: an entry that
			// authorizes everything is refused the same way a wildcard is,
			// because one line of a copied list must not open the fence quietly.
			if prefix.Bits() == 0 {
				return a, fmt.Errorf("allowlist entry %q authorizes every address; a lab list takes a narrower prefix", entry)
			}
			a.nets = append(a.nets, prefix.Masked())
			continue
		}
		host, err := db.NormalizeHost(entry)
		if err != nil {
			return a, fmt.Errorf("allowlist entry %q: %w", entry, err)
		}
		a.hosts[host] = struct{}{}
	}
	return a, nil
}

// Allows reports whether a target host is on the list. A host that cannot be
// normalised is refused rather than passed through: an unparsed value is not an
// authorization.
func (a LabAllowlist) Allows(host string) bool {
	normalised, err := db.NormalizeHost(host)
	if err != nil {
		return false
	}
	if _, ok := a.hosts[normalised]; ok {
		return true
	}
	addr, err := netip.ParseAddr(normalised)
	if err != nil {
		// A name matches only an exact entry: a CIDR authorizes addresses, not
		// whatever a name happens to resolve to.
		return false
	}
	for _, prefix := range a.nets {
		if prefix.Contains(addr.Unmap().WithZone("")) {
			return true
		}
	}
	return false
}

// Len reports how many entries the list holds, for the operator-facing state.
func (a LabAllowlist) Len() int { return len(a.hosts) + len(a.nets) }

// NormalizeStrixTarget turns what an operator typed - a URL, a host:port, a bare
// host or an IP literal - into the bare host the allowlist is matched against.
func NormalizeStrixTarget(raw string) (string, error) {
	v := strings.TrimSpace(raw)
	if v == "" {
		return "", fmt.Errorf("the target is empty")
	}
	if strings.Contains(v, "://") {
		u, err := url.Parse(v)
		if err != nil {
			return "", fmt.Errorf("target %q is not a URL: %w", v, err)
		}
		if u.Hostname() == "" {
			return "", fmt.Errorf("target %q names no host", v)
		}
		return db.NormalizeHost(u.Hostname())
	}
	if host, _, cut := strings.Cut(v, "/"); cut {
		v = host
	}
	// A host:port is the other shape an operator pastes. Strip the port only
	// when it is actually a port, so an IPv6 literal is left intact.
	if strings.HasPrefix(v, "[") {
		if host, _, err := net.SplitHostPort(v); err == nil {
			v = host
		}
	} else if host, port, ok := strings.Cut(v, ":"); ok {
		if _, isPort := strconv.Atoi(port); isPort == nil {
			v = host
		}
	}
	return db.NormalizeHost(v)
}

// RefusalReason explains why a target is not allowed, in the terms the operator
// needs: whether it is off the list, or the kind of address it is.
func (a LabAllowlist) RefusalReason(host string) string {
	normalised, err := db.NormalizeHost(host)
	if err != nil {
		return err.Error()
	}
	if addr, err := netip.ParseAddr(normalised); err == nil && intercept.IsBlockedOrPrivate(addr.String()) {
		return fmt.Sprintf("%s is a private or reserved address; the lab-only policy does not treat those as local, and it is not on the allowlist", normalised)
	}
	return fmt.Sprintf("%s is not on the lab allowlist", normalised)
}

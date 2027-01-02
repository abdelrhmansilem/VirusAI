#!/usr/bin/env python3
"""The bridge-side scope check (021 T018, slice 2).

FR-006 says no subprocess before the scope check passes. The Go fence (T007/T008)
answers for the product, but the bridge is a separate process that would spawn
the engine itself, so it needs its own copy of the rule - and a copy is only
honest if the differences from the original are written down.

Rules mirrored from `server/strix_allowlist.go` and `db/host_validate.go`:

  * entries are exact hosts or CIDRs; a wildcard, a port, a path or a malformed
    prefix is refused rather than kept as an entry that never matches;
  * an empty list authorizes nothing;
  * a private or reserved address is not "local, therefore fine": it must be on
    the list like any other target;
  * a name matches only an exact entry - a CIDR authorizes addresses, not
    whatever a name happens to resolve to (this module never resolves DNS).

Differences from the Go side, all of them deliberate and all of them in the
refusing direction:

  * `is_private_or_reserved` uses `ipaddress.is_global` rather than the Go
    product's curated set (`IsPrivate` plus an explicit loopback/link-local/
    metadata list). `is_global` is stricter for ranges the Go set does not name,
    such as carrier-grade NAT 100.64.0.0/10, so the bridge refuses more than the
    product does;
  * an **empty policy** is refused here as unknown. The Go side fills `""` with
    the `lab-only` default (`StrixConfig.normalize`); the bridge has no defaults
    of its own and will not invent one, so a caller must pass the policy it means;
  * an **IPv4-mapped IPv6 literal** such as `::ffff:10.20.3.4` is refused here.
    The Go matcher unmaps it and can then match a CIDR for the IPv4 form; python
    keeps the mapped form, which `is_global` reports as non-global, so the bridge
    refuses it. It is the same address, and refusing it costs an operator one
    re-typed target;
  * nothing here resolves a name, exactly like the Go matcher, so a name that
    resolves to a private address is caught by the Go side and by the allowlist
    entry, not here.

The check order matches the Go side: policy, then targets, then the scope
assertion, then the allowlist.

Standard library only: this file is imported by a bridge that runs on machines
with python3 and nothing else.
"""

import ipaddress
import urllib.parse

# The three policies of 021 FR-005.
POLICIES = ("lab-only", "proxied", "blocked")

# A host longer than this cannot be a DNS name.
MAX_HOST_LEN = 253


class ScopeRefusal(Exception):
    """A refusal, with the check that produced it and the reason an operator acts on."""

    def __init__(self, check, reason):
        super().__init__(reason)
        self.check = check
        self.reason = reason


def normalize_host(raw):
    """The bare host an allowlist is matched against, or ScopeRefusal.

    Mirrors `db.NormalizeHost`: same rejections, same canonical forms, so an
    entry accepted on one side is accepted on the other.
    """
    if not isinstance(raw, str):
        raise ScopeRefusal("host", "the host is not a string")
    value = raw.strip(" \t\r\n")
    if not value:
        raise ScopeRefusal("host", "the host is empty")
    for ch in value:
        code = ord(ch)
        if code < 0x20 or code == 0x7F:
            raise ScopeRefusal("host", "%r contains a control byte (0x%02x); a host carries no control characters" % (value, code))
        if code >= 0x80:
            raise ScopeRefusal("host", "%r contains a non-ASCII byte; register internationalized hosts in their punycode (xn--) form" % (value,))
    if any(c in value for c in "/\\?#@"):
        raise ScopeRefusal("host", "%r is not a bare host; drop the scheme, path, query or userinfo and pass only the host" % (value,))
    if ":" in value:
        # An IPv6 literal is the one place a colon belongs.
        try:
            return str(ipaddress.ip_address(value))
        except ValueError:
            raise ScopeRefusal("host", "%r is not a bare host; drop the port and pass only the host" % (value,))

    host = value.lower()
    if host.endswith("."):
        host = host[:-1]
    if not host:
        raise ScopeRefusal("host", "%r has no host left after normalization" % (value,))
    try:
        return str(ipaddress.ip_address(host))
    except ValueError:
        pass
    if host.startswith(".") or host.endswith(".") or ".." in host:
        raise ScopeRefusal("host", "%r has an empty label; pass a complete host such as example.com" % (value,))
    if len(host) > MAX_HOST_LEN:
        raise ScopeRefusal("host", "%r is longer than %d characters" % (value, MAX_HOST_LEN))
    for label in host.split("."):
        if not label or len(label) > 63:
            raise ScopeRefusal("host", "%r has a label that is not 1-63 characters" % (value,))
        if label[0] == "-" or label[-1] == "-":
            raise ScopeRefusal("host", "%r has a label that starts or ends with a hyphen" % (value,))
        for ch in label:
            if ch.isascii() and (ch.islower() or ch.isdigit() or ch == "-"):
                continue
            raise ScopeRefusal("host", "%r has a character that is not valid in a host name (allowed: a-z, 0-9, hyphen between labels)" % (value,))
    return host


def is_private_or_reserved(host):
    """Whether an address literal is outside the global internet.

    A name is not an address, so this answers False for it: the allowlist entry
    is what authorizes a name, exactly like the Go side.
    """
    try:
        addr = ipaddress.ip_address(host)
    except ValueError:
        return False
    return not addr.is_global


def normalize_target(raw):
    """Turn what an operator typed - URL, host:port, bare host, IP literal - into a host."""
    if not isinstance(raw, str):
        raise ScopeRefusal("target", "the target is not a string")
    value = raw.strip()
    if not value:
        raise ScopeRefusal("target", "the target is empty")
    if "://" in value:
        parsed = urllib.parse.urlsplit(value)
        if not parsed.hostname:
            raise ScopeRefusal("target", "target %r names no host" % (value,))
        return normalize_host(parsed.hostname)
    if "/" in value:
        value = value.split("/", 1)[0]
    if value.startswith("["):
        # [::1]:8080 - the port is outside the brackets.
        end = value.find("]")
        if end == -1:
            raise ScopeRefusal("target", "target %r is not a bracketed address" % (value,))
        return normalize_host(value[1:end])
    if ":" in value:
        host, _, port = value.partition(":")
        if port.isdigit():
            value = host
    return normalize_host(value)


class Allowlist:
    """Exact hosts and CIDRs. The empty list authorizes nothing."""

    def __init__(self, hosts=None, networks=None):
        self.hosts = frozenset(hosts or ())
        self.networks = tuple(networks or ())

    @classmethod
    def parse(cls, entries):
        """Parse entries, refusing any the matcher could never honour."""
        hosts = set()
        networks = []
        for raw in entries or ():
            entry = (raw or "").strip()
            if not entry:
                continue
            if "*" in entry:
                raise ScopeRefusal("allowlist", "allowlist entry %r is a wildcard; the list takes exact hosts and CIDRs" % (entry,))
            if "/" in entry:
                try:
                    network = ipaddress.ip_network(entry, strict=False)
                except ValueError as exc:
                    raise ScopeRefusal("allowlist", "allowlist entry %r is not a CIDR: %s" % (entry, exc))
                # A zero-length prefix is every address. The policy this list
                # serves is "lab only", and no lab is the whole internet: an
                # entry that authorizes everything is refused the way a wildcard
                # is, so one line of a copied list cannot open the fence quietly.
                if network.prefixlen == 0:
                    raise ScopeRefusal("allowlist", "allowlist entry %r authorizes every address; a lab list takes a narrower prefix" % (entry,))
                networks.append(network)
                continue
            try:
                hosts.add(normalize_host(entry))
            except ScopeRefusal as exc:
                # The entry is the operator's, so the refusal names it: "not a
                # bare host" on its own does not say which line of their file.
                raise ScopeRefusal("allowlist", "allowlist entry %r: %s" % (entry, exc.reason))
        return cls(hosts, networks)

    def __len__(self):
        return len(self.hosts) + len(self.networks)

    def allows(self, host):
        """Whether a target host is on the list. A host that cannot be normalised is refused."""
        try:
            normalised = normalize_host(host)
        except ScopeRefusal:
            return False
        if normalised in self.hosts:
            return True
        try:
            addr = ipaddress.ip_address(normalised)
        except ValueError:
            # A name matches only an exact entry.
            return False
        return any(addr in network for network in self.networks)

    def refusal_reason(self, host):
        try:
            normalised = normalize_host(host)
        except ScopeRefusal as exc:
            return exc.reason
        if is_private_or_reserved(normalised):
            return ("%s is a private or reserved address; the lab-only policy does not treat those as local, "
                    "and it is not on the allowlist" % (normalised,))
        return "%s is not on the lab allowlist" % (normalised,)


def check(targets, scope_assertion, policy, allowlist):
    """Decide whether a scan may start. Returns None or raises ScopeRefusal.

    The order is the cheap refusals first, and nothing here starts anything: the
    caller is the code that would.
    """
    if policy == "blocked":
        raise ScopeRefusal("policy", "the blocked policy refuses every bridge call (021 FR-005)")
    if policy == "proxied":
        raise ScopeRefusal("policy", "the proxied policy is not implemented yet; use lab-only until the proxy routing lands (021 T011-T014)")
    if policy not in POLICIES:
        raise ScopeRefusal("policy", "unknown policy %r" % (policy,))

    normalised = []
    for raw in targets or ():
        if isinstance(raw, str) and not raw.strip():
            continue
        normalised.append(normalize_target(raw))
    if not normalised:
        raise ScopeRefusal("target", "a scan needs at least one target")

    if not isinstance(scope_assertion, str) or not scope_assertion.strip():
        raise ScopeRefusal("assertion", "a scan must carry a scope assertion naming what the operator authorized (021 FR-004)")

    for host in normalised:
        if not allowlist.allows(host):
            raise ScopeRefusal("allowlist", allowlist.refusal_reason(host))
    return None

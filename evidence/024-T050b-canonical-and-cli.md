# 024 T050 follow-up - canonical matching, the honest limit, and the operator's path

Three things the review of #195 asked for.

## a - canonicalisation, on both sides, by the same function

The profile refused `?y=2&x=1` against a rule written `?x=1&y=2`, and the same for
`%31`, a stray `&`, a trailing slash and `/./`. That makes the feature unusable:
the operator writes the endpoint one way and the agent's client sends it another.

`canonicalEndpoint` is now the single function that both the rules and the
requests go through, because comparing two spellings with two functions is
comparing two languages.

| Normalised | Example |
|---|---|
| scheme and host case, default port | `https://API.example.com:443/` = `https://api.example.com/` |
| repeated slashes, `.`, `..`, trailing slash | `//v1//./orders/` = `/v1/orders` |
| percent-escapes of unreserved characters only | `%31` = `1` |
| query order, empty segments dropped | `?y=2&x=1` = `?x=1&y=2` |

A reserved escape is **not** decoded: `%2F` stays `%2F`, because decoding it turns
one path segment into two and that is a different endpoint.

**A repeated query parameter is refused, not compared.** `?a=1&a=2` has no single
meaning - two servers, or two parsers in one server, can disagree about which one
wins - and an ambiguous request is not something a safety layer should accept as
equal to anything. It is refused at load when a rule carries one and refused at
match time when a request does.

The test proves the normalisation does not create false matches: `?a=1&a=2`
against `?a=2&a=1` stays refused, and so do a changed value, a missing parameter,
an added parameter, and `%2F` against `/`.

## b - what the profile does not govern, stated plainly

**The profile governs declared URLs and every redirect hop. A call that never
declares a URL is not governed by it.**

That is the honest limit, and it is the same limit the URL block rules already
have (`intercept/target_gate.go` says so about `exact_url`): a command can build
a URL at run time, and a tool that names no URL never enters this layer. To keep
an agent away from a host, a domain, IP or CIDR rule is still the rule to write.

## c - the operator's path, and why it is not a tool

`SetExactEndpoints` had no caller: the feature existed and nobody could use it.

```
virusai exact-endpoints -task 7 -list
virusai exact-endpoints -task 7 -set rules.txt
virusai exact-endpoints -task 7 -clear
```

`-set` reads one rule per line (blank lines and `#` comments skipped) and
**validates the whole file before writing**, with the same parser the gate uses. A
profile the gate would refuse is never stored, because storing it would leave the
engagement with no usable scope and no obvious reason why.

It is a CLI command and not an agent tool on purpose: if the agent could write its
own profile it could widen the scope it is held to, and the gate would stay honest
while enforcing whatever the run decided it should be. No agent tool writes
`scope_exact_endpoints`.

## Tests

`intercept/exact_scope_test.go`: eight spellings of one endpoint accepted
(order, `%31`, empty segment, case and default port, `.`, `//`, trailing slash,
`..`), four real differences refused (changed value, missing parameter, added
parameter, `%2F`), and repeated parameters refused in a rule and in a request.

`cmd/virusai/exact_endpoints_test.go`: comments and blank lines skipped; a
malformed rule refuses the whole file with the rule named; an empty file refused
(`-clear` is how a profile is removed); and the command refuses a missing `-task`
or `-set` with `-clear` before it opens a database.

## Run

`go test ./intercept ./cmd/virusai ./db ./server` with `VIRUSAI_PG_DSN` and
`VIRUSAI_PG_HOME` on a fresh database; `go build ./...` and `gofmt -l .` clean.

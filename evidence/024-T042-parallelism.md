# 024 T042 - per-host and global parallelism, on the request

FR-009: "per-host parallel 1", "global parallel 2". SC-006's concurrency test.

## The seam was the first decision, and my first answer was wrong

The obvious place was the dial hook (`intercept.PinnedDialer`). It is the wrong
place: a dial runs when a connection is opened, and with keep-alive one
connection carries many requests. A limiter there caps connection setup while
fifty requests go out over the same socket, and it would report itself as
working.

The cap is on requests in flight, so it wraps the round trip. A slot is taken
when the request is handed to the transport and released when its body is closed
or read to the end.

The second wrong answer was "every path goes through the same dial". Tool traffic
does (`server/customtool.go`, `server/tools_proxy/rawhttp.go` both set
`DialContext = intercept.PinnedDialer`), but the browser path builds its own
transport (`server/browser_proxy.go`). A limiter that covers part of the traffic
is worse than none, because the reader assumes it is covered. The browser path is
wrapped with the same constructor, and there is a test that proves it shares the
counter rather than merely being wrapped in something.

## The numbers, in one place

```go
DefaultPerHostParallel = 1
DefaultGlobalParallel  = 2
```

`intercept/parallel.go` owns both, plus the process-wide limiter every outbound
path takes its slots from. T060 persists them as project settings; until then
these are the defaults and there is no second copy of them anywhere.

| Limit | What it stops |
|---|---|
| per host, 1 | a run that opens several sockets to one box, which is a load test the target did not agree to |
| global, 2 | a run that touches fifty hosts and would otherwise put fifty requests in the air at once |

## Shape

- `ParallelLimits.Acquire(ctx, host)` takes a host slot and then a global slot,
  both ctx-aware, and returns a release that is idempotent (`sync.Once`).
- `LimitedTransport(base)` wraps a round tripper in the shared limiter. Every
  call site uses this one constructor: the http tool (over the egress governor),
  the raw http proxy, and the browser pane. No path has its own copy of the rule.
- `HostKey` lower-cases the host and drops `:80`/`:443`, so `example.com` and
  `EXAMPLE.com:443` are one host.
- The release is `defer`-free by construction on the success path: the body owns
  it, so a response nobody has read yet is still a request in flight.

## Tests

`intercept/parallel_test.go`:

| Test | What it proves |
|---|---|
| `TestParallelLimitsPerHost` | six concurrent requests at one host, peak in flight is exactly 1 |
| `TestParallelLimitsGlobal` | six concurrent requests at six distinct hosts with a global cap of 2: peak is never above 2 **and** reaches 2, so the limit was actually exercised |
| `TestParallelLimitsAcquireHonoursContext` | a full host does not hang a cancelled request |
| `TestDefaultLimiterIsShared` | the exported limiter is the shared one and the defaults are FR-009's numbers |

`server/browser_limiter_test.go`:

| Test | What it proves |
|---|---|
| `TestBrowserTransportSharesTheSharedLimiter` | hold the shared per-host slot and the browser transport blocks; release it and the same request goes through |

That last one is the point: it does not assert "the browser is wrapped in
something", it asserts the browser waits on the same counter as everything else.

## Run

`go test ./intercept ./server` with `VIRUSAI_PG_DSN` and `VIRUSAI_PG_HOME` on a
fresh database, on top of `main`:

```
ok  github.com/abdelrhmansilem/virusai/intercept  8.022s
ok  github.com/abdelrhmansilem/virusai/server    63.980s
```

Nothing skipped. `go build ./...` and `gofmt -l .` clean.

## Shared code touched

`server/browser_proxy.go` (one line at the client plus a three-line helper) and
the two tool transports. No behaviour changes beyond the cap.

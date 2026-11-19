// Package tools_proxy implements the proxy_* tool family of phase 014.
//
// The read/decide/rules tools are thin wrappers over the REST handlers that
// already exist in server/ and intercept/ — they are injected as Callers by
// server/assembly.go and are never reimplemented here.
//
// The two operations that have no REST path (replay and raw send) send through
// the same gated client path the operator replay uses and record a fresh
// exchange row. Every target-touching call goes through the ONE scope gate in
// intercept/target_gate.go, reached via intercept.GateRenderedURL and the
// pinned dialer. There is no second host check and no second gate here.
package tools_proxy

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	actool "github.com/Autumn-27/norma/tool"
	"github.com/abdelrhmansilem/virusai/intercept"
	"github.com/abdelrhmansilem/virusai/traffic"
)

const (
	// maxBody is the cap on a request/response body that enters the model context.
	maxBody = 1 << 20 // 1 MiB
	// requestTimeout bounds a replay/send call.
	requestTimeout = 30 * time.Second
	// actorModel is the FR-008 attribution written on every replay/send exchange.
	actorModel = "model"
)

// Exchange is the captured request needed to replay one exchange. It is the
// read side of the traffic store, kept small so a fake can stand in for it in
// tests without a live traffic directory.
type Exchange struct {
	Method  string
	URL     string
	Headers map[string]string
	Body    string
}

// ExchangeStore reads a captured exchange by its id.
type ExchangeStore interface {
	Exchange(ctx context.Context, id string) (Exchange, error)
}

// ExchangeRecorder stores a new exchange row. *traffic.Traffic satisfies it
// through TrafficRecorder; tests use a counting fake.
type ExchangeRecorder interface {
	Record(ctx context.Context, e traffic.ExternalExchange) error
}

// Callers maps the proxy tools onto the handlers that already exist in
// server/ and intercept/. Each field is wired by server/assembly.go to call
// the corresponding handler (see the registration snippet in the phase report).
// No queue, rule or decision logic is rebuilt in this package.
type Callers struct {
	Pending     func(ctx context.Context) (json.RawMessage, error)
	Inspect     func(ctx context.Context, id int64) (json.RawMessage, error)
	Decide      func(ctx context.Context, id int64, action string, edited json.RawMessage) (json.RawMessage, error)
	RulesList   func(ctx context.Context, taskID int64) (json.RawMessage, error)
	RulesAdd    func(ctx context.Context, taskID int64, rule json.RawMessage) (json.RawMessage, error)
	RulesRemove func(ctx context.Context, taskID int64, ruleID int64) (json.RawMessage, error)
}

// Deps is everything the proxy tools need. Constructed once in assembly.go
// with the live handlers and traffic store.
type Deps struct {
	Callers  Callers
	Store    ExchangeStore
	Recorder ExchangeRecorder

	// Gate is the single target gate. Nil means the package default,
	// intercept.GateRenderedURL — the real gate of intercept/target_gate.go.
	// It is a func only so tests can observe it; production leaves it nil.
	Gate func(ctx context.Context, toolName, rawURL string) intercept.TargetResult

	// Send performs one request. Nil means the package's gated client (a
	// http.Client whose dialer is intercept.PinnedDialer). Tests inject a fake.
	Send func(ctx context.Context, toolName string, req *Request) (*Response, error)

	// RecordActivity writes the FR-008/FR-010 attribution row. Optional: the
	// activity wrapper of a later slice can install it. Attribution is also
	// embedded in the stored exchange (see attributionHeaders).
	RecordActivity func(ctx context.Context, tool, taskID, target, outcome string)
}

// gate runs the one scope gate on the URL about to be fetched.
func (d *Deps) gate(ctx context.Context, toolName, rawURL string) intercept.TargetResult {
	if d.Gate != nil {
		return d.Gate(ctx, toolName, rawURL)
	}
	return intercept.GateRenderedURL(ctx, toolName, rawURL)
}

// taskID reads the task id from the target-gate scope carried in ctx. Tools
// always run with that scope, so attribution needs no extra input field.
func taskIDFrom(ctx context.Context) string {
	scope, ok := intercept.TargetScopeFromContext(ctx)
	if !ok {
		return ""
	}
	return scope.TaskID
}

// attributionHeaders are stored with a replay/send exchange so the exchange
// row itself records who caused it, which tool and which task (FR-008). The
// traffic schema has no actor/tool/task columns and may not be changed in this
// slice, so the metadata lives in the stored request head.
func attributionHeaders(tool, taskID string) map[string]string {
	return map[string]string{
		"X-VirusAI-Actor": actorModel,
		"X-VirusAI-Tool":  tool,
		"X-VirusAI-Task":  taskID,
	}
}

// isAttributionHeader reports whether h is one of the metadata headers above.
// The replay-diff test ignores these so the diff measures only the operator's
// request fields.
func isAttributionHeader(h string) bool {
	switch strings.ToLower(strings.TrimSpace(h)) {
	case "x-virusai-actor", "x-virusai-tool", "x-virusai-task":
		return true
	}
	return false
}

// jsonOut marshals v as a tool text result.
func jsonOut(v any) (actool.Result, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return actool.Errorf(err.Error()), nil
	}
	return actool.Text(string(b)), nil
}

// fail is a typed tool error (never a Go error: the harness should show it).
func fail(format string, args ...any) (actool.Result, error) {
	return actool.Errorf(fmt.Sprintf(format, args...)), nil
}

// --- traffic store/recorder adapters ---

// TrafficStore reads exchanges out of a live *traffic.Traffic.
type TrafficStore struct{ tr *traffic.Traffic }

func NewTrafficStore(tr *traffic.Traffic) *TrafficStore { return &TrafficStore{tr: tr} }

func (s *TrafficStore) Exchange(ctx context.Context, id string) (Exchange, error) {
	raw, _, err := s.tr.Get(id)
	if err != nil {
		return Exchange{}, fmt.Errorf("exchange %s: %w", id, err)
	}
	req, err := parseRawRequest(raw)
	if err != nil {
		return Exchange{}, fmt.Errorf("exchange %s: %w", id, err)
	}
	// The raw request head holds only a request URI, not the scheme. The index
	// has the exact captured URL; prefer it so a replay never guesses http vs
	// https or rebuilds a host the operator did not capture.
	var capturedURL string
	_ = s.tr.DB().QueryRowContext(ctx, `SELECT url FROM exchanges WHERE id=?`, id).Scan(&capturedURL)
	url := capturedURL
	if url == "" {
		url = req.url("")
	}
	if url == "" {
		return Exchange{}, fmt.Errorf("exchange %s: no captured URL", id)
	}
	return Exchange{Method: req.Method, URL: url, Headers: req.headerMap(), Body: req.Body}, nil
}

// TrafficRecorder writes exchanges through the same spill/blob/index path as
// proxy captures.
type TrafficRecorder struct{ tr *traffic.Traffic }

func NewTrafficRecorder(tr *traffic.Traffic) *TrafficRecorder { return &TrafficRecorder{tr: tr} }

func (r *TrafficRecorder) Record(_ context.Context, e traffic.ExternalExchange) error {
	return r.tr.RecordExternal(e)
}

// Package tools_browser implements the browser_* tool family of phase 014
// (T-05, spec US2 / FR-004 / FR-005 / FR-010 / FR-012 / FR-014).
//
// The tools never touch Electron or a WebSocket. They talk to the one live
// desktop through an injected Caller, which is also the headless/e2e seam: a
// local Playwright/Chrome CDP client can be injected in tests (FR-014). The
// scope gate is not model-controlled — browser_navigate calls the ONE gate in
// intercept/target_gate.go before any op is sent (FR-005 / SC-005).
package tools_browser

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	actool "github.com/Autumn-27/norma/tool"
	"github.com/abdelrhmansilem/virusai/intercept"
)

const (
	actorModel = "model"
	// maxResultChars caps the text of any single tool result before it enters
	// the model context. The desktop already bounds dom/text/screenshot payloads;
	// this is the last safety net, not the primary limiter.
	maxResultChars = 256 << 10
)

// Caller issues one {op,args} request to the desktop bridge and returns its
// result JSON. It is deliberately a narrow interface: the real implementation
// is (*server.Server).BridgeCall; tests inject a fake, headless CDP client.
type Caller interface {
	Call(ctx context.Context, op string, args json.RawMessage) (json.RawMessage, error)
}

// CallerFunc adapts a function to Caller.
type CallerFunc func(ctx context.Context, op string, args json.RawMessage) (json.RawMessage, error)

func (f CallerFunc) Call(ctx context.Context, op string, args json.RawMessage) (json.RawMessage, error) {
	return f(ctx, op, args)
}

// Coder is implemented by typed errors that carry a machine-readable code.
// Both desktop errors and engine bridge errors are surfaced through this shape.
type Coder interface {
	Code() string
}

// TypedError is the package's typed error. Error() is "code: message" so the
// code is the first token, matching the engine bridgeError and the audit
// wrapper's errorCode extraction.
type TypedError struct {
	code, message string
}

func NewTypedError(code, message string) TypedError { return TypedError{code: code, message: message} }

func (e TypedError) Code() string { return e.code }
func (e TypedError) Error() string {
	if e.message == "" {
		return e.code
	}
	return e.code + ": " + e.message
}

// ErrDesktopUnavailable is FR-012's typed error. It is returned by every tool
// when no desktop is connected so the family stays registered and the agent
// loop continues with one real error instead of a missing tool.
var ErrDesktopUnavailable = TypedError{
	code: "desktop_unavailable", message: "desktop runtime is not connected",
}

// Deps configures the family. Constructed once by the host's browserTools().
type Deps struct {
	Caller Caller

	// Gate is the single target gate. Nil means the package default,
	// intercept.GateRenderedURL — the real gate of intercept/target_gate.go.
	// It is a func only so tests can observe it; production leaves it nil.
	Gate func(ctx context.Context, toolName, rawURL string) intercept.TargetResult

	// TaskID derives the run's task id from the call context. Defaults to "".
	TaskID func(context.Context) string

	// ErrorCode optionally extracts a code from an arbitrary error. The host
	// wires server.BridgeErrorCode here for exactness; the default parses the
	// leading "code:" token and handles TypedError/Coder, which is enough for
	// the headless fake caller and for engine bridgeError.Error().
	ErrorCode func(error) string

	// ScreenshotDir is the local directory where the desktop writes screenshots.
	// It is advisory metadata included in the screenshot op args; the desktop
	// owns the actual path. Empty means the desktop's configured default.
	ScreenshotDir string
}

func (d Deps) gate(ctx context.Context, toolName, rawURL string) intercept.TargetResult {
	if d.Gate != nil {
		return d.Gate(ctx, toolName, rawURL)
	}
	return intercept.GateRenderedURL(ctx, toolName, rawURL)
}

func (d Deps) taskID(ctx context.Context) string {
	if d.TaskID != nil {
		return d.TaskID(ctx)
	}
	return ""
}

// errorCode extracts a machine code from err.
func (d Deps) errorCode(err error) string {
	if err == nil {
		return ""
	}
	if d.ErrorCode != nil {
		if c := d.ErrorCode(err); c != "" {
			return c
		}
	}
	var c Coder
	if errors.As(err, &c) {
		if code := c.Code(); code != "" {
			return code
		}
	}
	// bridgeError.Error() and most typed errors are "code: message".
	s := strings.TrimSpace(err.Error())
	if i := strings.IndexAny(s, " :\n"); i > 0 {
		return s[:i]
	}
	return ""
}

// typed normalises any caller error into a TypedError with a stable code.
func (d Deps) typed(err error) error {
	if err == nil {
		return nil
	}
	var te TypedError
	if errors.As(err, &te) {
		return te
	}
	code := d.errorCode(err)
	if code == "" {
		code = "bridge_error"
	}
	msg := strings.TrimSpace(err.Error())
	if strings.HasPrefix(msg, code+":") {
		msg = strings.TrimSpace(strings.TrimPrefix(msg, code+":"))
	}
	return NewTypedError(code, msg)
}

// call sends one op and returns the raw result. No error is ever thrown past
// this point: every failure is a TypedError that the tool renders as an error
// Result (FR-012: never crash, never hang the agent loop).
func (d Deps) call(ctx context.Context, op string, args any) (json.RawMessage, error) {
	if d.Caller == nil {
		return nil, ErrDesktopUnavailable
	}
	raw, err := json.Marshal(args)
	if err != nil {
		return nil, NewTypedError("bad_request", err.Error())
	}
	res, err := d.Caller.Call(ctx, op, raw)
	if err != nil {
		return nil, d.typed(err)
	}
	return res, nil
}

// asResult renders a call outcome. A desktop error keeps its typed code as the
// first token; an empty result becomes "{}" so the model never sees a blank.
func asResult(res json.RawMessage, err error) (actool.Result, error) {
	if err != nil {
		return actool.Errorf(err.Error()), nil
	}
	if len(res) == 0 {
		return actool.Text("{}"), nil
	}
	s := string(res)
	if len(s) > maxResultChars {
		s = s[:maxResultChars] + "... [truncated]"
	}
	return actool.Text(s), nil
}

// fail is a typed tool error rendered for the model (never a Go error).
func fail(format string, args ...any) (actool.Result, error) {
	return actool.Errorf(fmt.Sprintf(format, args...)), nil
}

// blockResult is the model-facing text for a gate refusal. It carries the
// gate's code verbatim and uses the SAME format as proxy_send/proxy_replay
// (tools_proxy.blockResult), so SC-005 sees one shared error contract.
func blockResult(tool string, res intercept.TargetResult) (actool.Result, error) {
	return fail("%s blocked by target gate: %s (%s:%d)", tool, res.Code, res.Host, res.Port)
}

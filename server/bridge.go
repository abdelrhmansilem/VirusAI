package server

// Loopback bridge between the engine and the Electron main process (phase 014,
// FR-004 / FR-012, plan §2 and §8).
//
// Trust model:
//   - The engine mints a 256-bit run token and hands it to the desktop only
//     through a 0600 file in the data dir. The token is never logged, never
//     written to an activity row and never sent to the renderer.
//   - The desktop dials a WebSocket on the engine's loopback address. The
//     handshake must present the token as `Authorization: Bearer <token>` from
//     a loopback peer. A token in the query string, a non-loopback peer (or a
//     spoofed forwarding header) and a second live socket are all refused.
//   - The socket is the only channel. The engine issues {id,op,args} requests
//     and matches {id,ok,result|error} responses. Every call has a 30s budget.
//   - On disconnect every in-flight call fails fast with `desktop_unavailable`
//     so a browser tool surfaces one real error instead of a missing tool.

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

const (
	// bridgeCallTimeout is the per-call budget. A desktop that stops answering
	// must not hang the agent loop forever.
	bridgeCallTimeout = 30 * time.Second
	// bridgeMaxMessage caps a single WS frame so a compromised renderer cannot
	// make the engine allocate unbounded memory through the main process.
	bridgeMaxMessage = 8 << 20 // 8 MiB (screenshots are capped well below this)
	// bridgeTokenBytes is the run-token entropy: 32 crypto-random bytes.
	bridgeTokenBytes = 32
)

// bridgeError is the typed error returned to callers and sent over the socket.
// Code is the machine-readable contract (desktop_unavailable, bridge_timeout,
// ...); Message is human-facing and must never contain the run token.
type bridgeError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e bridgeError) Error() string { return e.Code + ": " + e.Message }

// ErrDesktopUnavailable is the fail-fast error for every in-flight call when
// the bridge socket drops or no desktop is connected. Tools return this typed
// error so the family stays registered and the model sees a real error once.
var ErrDesktopUnavailable = bridgeError{
	Code:    "desktop_unavailable",
	Message: "desktop runtime is not connected",
}

// BridgeErrorCode extracts a bridge error code from any error. It returns ""
// for unrelated errors.
func BridgeErrorCode(err error) string {
	var be bridgeError
	if errors.As(err, &be) {
		return be.Code
	}
	return ""
}

// bridgeCall is an engine -> desktop request envelope.
type bridgeCall struct {
	ID   string          `json:"id"`
	Op   string          `json:"op"`
	Args json.RawMessage `json:"args"`
}

// bridgeResponse is a desktop -> engine response envelope. Exactly one of
// Result and Error is set (Result when OK, Error when !OK).
type bridgeResponse struct {
	ID     string          `json:"id"`
	OK     bool            `json:"ok"`
	Result json.RawMessage `json:"result,omitempty"`
	Error  *bridgeError    `json:"error,omitempty"`
}

// bridgeState holds the single live socket and its in-flight calls for one
// Server. A package-level map keyed by *Server avoids touching the Server
// struct (owned by server.go); one engine per process makes the lookup cheap.
type bridgeState struct {
	mu      sync.Mutex
	token   string // expected Bearer token, set once at startup
	conn    *websocket.Conn
	pending map[string]chan bridgeResponse
	nextID  uint64
	writeMu sync.Mutex // gorilla-websocket allows one concurrent writer
}

var bridgeStates sync.Map // map[*Server]*bridgeState

func bridgeStateFor(s *Server, create bool) *bridgeState {
	if v, ok := bridgeStates.Load(s); ok {
		return v.(*bridgeState)
	}
	if !create {
		return nil
	}
	v, _ := bridgeStates.LoadOrStore(s, &bridgeState{pending: make(map[string]chan bridgeResponse)})
	return v.(*bridgeState)
}

// SetBridgeToken installs the per-run token the desktop must present. It is
// called from main() before the HTTP listener starts; no handshake can succeed
// until a token is installed.
func (s *Server) SetBridgeToken(token string) {
	st := bridgeStateFor(s, true)
	st.mu.Lock()
	st.token = token
	st.mu.Unlock()
}

// MintBridgeToken returns a fresh 256-bit run token as lowercase hex. The
// entropy comes from crypto/rand; nothing about the token is logged.
func MintBridgeToken() (string, error) {
	buf := make([]byte, bridgeTokenBytes)
	if _, err := io.ReadFull(rand.Reader, buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

// WriteBridgeTokenFile writes the run token to path as JSON of the shape
// {"token":"<hex>"} with mode 0600 and verifies the mode actually took effect.
// The desktop reads the `token` field; the token itself is never logged.
// It is deliberately small so startup and tests share one implementation.
func WriteBridgeTokenFile(path, token string) error {
	doc, err := json.Marshal(map[string]string{"token": token})
	if err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.Write(doc); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	// OpenFile's mode is masked by umask on POSIX; Chmod pins 0600 explicitly.
	if err := os.Chmod(path, 0o600); err != nil {
		return err
	}
	ok, err := BridgeTokenFileModeOK(path)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("bridge token file mode is not 0600")
	}
	return nil
}

// BridgeTokenFileModeOK reports whether path has the 0600 token-file mode.
// Windows cannot express POSIX permission bits (Chmod only toggles read-only),
// so there the check is that the file is readable and writable by its owner.
func BridgeTokenFileModeOK(path string) (bool, error) {
	fi, err := os.Stat(path)
	if err != nil {
		return false, err
	}
	if !fi.Mode().IsRegular() {
		return false, nil
	}
	perm := fi.Mode().Perm()
	if runtime.GOOS == "windows" {
		return perm&0o400 != 0 && perm&0o200 != 0, nil
	}
	return perm == 0o600, nil
}

// RemoveBridgeTokenFile deletes the token file on shutdown. A missing file is
// not an error (the process may be shutting down after an early failure).
func RemoveBridgeTokenFile(path string) error {
	err := os.Remove(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

// bridgeUpgrader does no origin filtering here: the handshake performs its own
// loopback check on RemoteAddr, Host, forwarding headers and Origin. The
// desktop client sets no Origin; a browser page from a foreign origin is
// rejected by bridgePeerIsLoopback.
var bridgeUpgrader = websocket.Upgrader{
	ReadBufferSize:  4096,
	WriteBufferSize: 4096,
	CheckOrigin:     func(_ *http.Request) bool { return true },
}

// bridgePeerIsLoopback validates every source of peer identity. The engine is
// expected to bind only 127.0.0.1, but a local renderer could still spoof
// forwarding headers or Host, so those are checked too and refused when they
// name a non-loopback host.
func bridgePeerIsLoopback(r *http.Request) bool {
	// 1. Remote address (the real TCP peer).
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return false
	}
	ip := net.ParseIP(host)
	if ip == nil || !ip.IsLoopback() {
		return false
	}

	// 2. Host header.
	hostName := r.Host
	if h, _, err := net.SplitHostPort(hostName); err == nil {
		hostName = h
	}
	hostName = strings.Trim(hostName, "[]")
	if !strings.EqualFold(hostName, "localhost") {
		hip := net.ParseIP(hostName)
		if hip == nil || !hip.IsLoopback() {
			return false
		}
	}

	// 3. Forwarding headers: refuse anything that claims a non-loopback hop.
	if v := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); v != "" {
		for _, part := range strings.Split(v, ",") {
			part = strings.TrimSpace(part)
			pip := net.ParseIP(part)
			if pip == nil || !pip.IsLoopback() {
				return false
			}
		}
	}
	if v := strings.TrimSpace(r.Header.Get("Forwarded")); v != "" {
		for _, part := range strings.Split(v, ",") {
			for _, kv := range strings.Split(part, ";") {
				kv = strings.TrimSpace(kv)
				if !strings.HasPrefix(strings.ToLower(kv), "for=") {
					continue
				}
				val := strings.Trim(strings.TrimSpace(kv[len("for="):]), `"`)
				if h, _, err := net.SplitHostPort(val); err == nil {
					val = h
				}
				val = strings.Trim(val, "[]")
				if !strings.EqualFold(val, "localhost") {
					pip := net.ParseIP(val)
					if pip == nil || !pip.IsLoopback() {
						return false
					}
				}
			}
		}
	}

	// 4. Origin, when a browser supplied one.
	if o := strings.TrimSpace(r.Header.Get("Origin")); o != "" {
		u, err := url.Parse(o)
		if err != nil {
			return false
		}
		ohn := strings.ToLower(u.Hostname())
		if ohn != "localhost" {
			oip := net.ParseIP(ohn)
			if oip == nil || !oip.IsLoopback() {
				return false
			}
		}
	}
	return true
}

// desktopBridge is the GET /api/desktop-bridge WebSocket handshake. It is the
// only engine entry point exposed to the desktop main process.
func (s *Server) desktopBridge(w http.ResponseWriter, r *http.Request) {
	st := bridgeStateFor(s, false)
	if st == nil {
		http.Error(w, "bridge not configured", http.StatusServiceUnavailable)
		return
	}
	st.mu.Lock()
	expected := st.token
	st.mu.Unlock()
	if expected == "" {
		http.Error(w, "bridge not configured", http.StatusServiceUnavailable)
		return
	}

	// (a) loopback peer, including spoofed forwarding headers and Host.
	if !bridgePeerIsLoopback(r) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	// (c) no token in the query string. The bridge has no legitimate query
	// parameters, so any query at all is refused (a token cannot hide there).
	if r.URL.RawQuery != "" {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	// (b) exact Bearer token, constant-time compared. No token is ever logged.
	auth := r.Header.Get("Authorization")
	if !strings.HasPrefix(auth, "Bearer ") {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	got := strings.TrimPrefix(auth, "Bearer ")
	if subtle.ConstantTimeCompare([]byte(got), []byte(expected)) != 1 {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	// (d) exactly one live bridge socket.
	st.mu.Lock()
	if st.conn != nil {
		st.mu.Unlock()
		http.Error(w, "bridge already connected", http.StatusConflict)
		return
	}
	conn, err := bridgeUpgrader.Upgrade(w, r, nil)
	if err != nil {
		st.mu.Unlock()
		return
	}
	st.conn = conn
	if st.pending == nil {
		st.pending = make(map[string]chan bridgeResponse)
	}
	st.mu.Unlock()

	conn.SetReadLimit(bridgeMaxMessage)
	defer func() {
		st.failAll()
		_ = conn.Close()
	}()

	for {
		_, data, err := conn.ReadMessage()
		if err != nil {
			return
		}
		var resp bridgeResponse
		if err := json.Unmarshal(data, &resp); err != nil || resp.ID == "" {
			continue // ignore malformed frames; never echo their contents
		}
		st.mu.Lock()
		ch := st.pending[resp.ID]
		delete(st.pending, resp.ID)
		st.mu.Unlock()
		if ch != nil {
			select {
			case ch <- resp:
			default:
			}
		}
	}
}

// failAll drops the socket reference and fails every in-flight call with the
// typed desktop_unavailable error. It is called on disconnect and on any write
// failure; there is no reconnect path by design.
func (st *bridgeState) failAll() {
	st.mu.Lock()
	st.conn = nil
	for id, ch := range st.pending {
		delete(st.pending, id)
		select {
		case ch <- bridgeResponse{ID: id, OK: false, Error: &ErrDesktopUnavailable}:
		default:
		}
	}
	st.mu.Unlock()
}

func (st *bridgeState) dropPending(id string) {
	st.mu.Lock()
	delete(st.pending, id)
	st.mu.Unlock()
}

// BridgeCall issues an op to the connected desktop and waits for its response.
// It is the single entry point the browser tool family (T-05) uses. On timeout
// it returns a typed bridge_timeout; on disconnect ErrDesktopUnavailable.
func (s *Server) BridgeCall(ctx context.Context, op string, args any) (json.RawMessage, error) {
	st := bridgeStateFor(s, false)
	if st == nil || op == "" {
		return nil, ErrDesktopUnavailable
	}
	st.mu.Lock()
	conn := st.conn
	if conn == nil {
		st.mu.Unlock()
		return nil, ErrDesktopUnavailable
	}
	id := strconv.FormatUint(st.nextID, 10) // decimal, unique per process
	st.nextID++
	if st.pending == nil {
		st.pending = make(map[string]chan bridgeResponse)
	}
	ch := make(chan bridgeResponse, 1)
	st.pending[id] = ch
	st.mu.Unlock()

	raw, err := json.Marshal(args)
	if err != nil {
		st.dropPending(id)
		return nil, err
	}
	frame, err := json.Marshal(bridgeCall{ID: id, Op: op, Args: raw})
	if err != nil {
		st.dropPending(id)
		return nil, err
	}

	st.writeMu.Lock()
	err = conn.WriteMessage(websocket.TextMessage, frame)
	st.writeMu.Unlock()
	if err != nil {
		st.dropPending(id)
		st.failAll()
		return nil, ErrDesktopUnavailable
	}

	timer := time.NewTimer(bridgeCallTimeout)
	defer timer.Stop()
	select {
	case resp := <-ch:
		if !resp.OK {
			if resp.Error != nil {
				return nil, bridgeError{Code: resp.Error.Code, Message: resp.Error.Message}
			}
			return nil, bridgeError{Code: "bridge_error", Message: "desktop returned an error"}
		}
		return resp.Result, nil
	case <-ctx.Done():
		st.dropPending(id)
		return nil, ctx.Err()
	case <-timer.C:
		st.dropPending(id)
		return nil, bridgeError{Code: "bridge_timeout", Message: "desktop did not answer in time"}
	}
}

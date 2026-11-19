package server

import (
	"encoding/json"
	"errors"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"github.com/abdelrhmansilem/virusai/pty"
	"github.com/abdelrhmansilem/virusai/server/ptysession"
)

// ptyMaxSessions caps concurrent shells. Each one is a real process on the
// operator's machine, so an unbounded endpoint is a fork bomb with a JWT.
const ptyMaxSessions = 8

// ptyManager is the ONE session implementation. The WebSocket pane below and
// the agent term_* tools (server/orchestration.go termTools) both drive it.
var ptyManager = ptysession.NewManager(ptyMaxSessions)

// ptyUpgrader accepts connections from the local UI only. The server already
// binds 127.0.0.1, but an explicit origin check keeps a malicious page in a
// normal browser tab from opening a shell through the user's session.
var ptyUpgrader = websocket.Upgrader{
	ReadBufferSize:  32 * 1024,
	WriteBufferSize: 32 * 1024,
	CheckOrigin: func(r *http.Request) bool {
		o := r.Header.Get("Origin")
		// Security hardening (FR-SH-008): Non-browser or file:// origins require desktop client verification
		if o == "" || strings.HasPrefix(o, "file://") {
			return r.Header.Get("X-VirusAI-Client") == "desktop"
		}
		u, err := url.Parse(o)
		if err != nil {
			return false
		}
		host := strings.ToLower(u.Hostname())
		if host != "127.0.0.1" && host != "localhost" {
			return false
		}
		// Match origin port with server Host port or allowed local development ports (3000, 8790)
		serverPort := r.Host
		if _, p, err := net.SplitHostPort(r.Host); err == nil {
			serverPort = p
		}
		originPort := u.Port()
		if originPort == "" {
			if u.Scheme == "https" {
				originPort = "443"
			} else {
				originPort = "80"
			}
		}
		return originPort == serverPort || originPort == "3000" || originPort == "8790"
	},
}

// ptyControl is the pane's JSON control frame. The wire shape is unchanged.
type ptyControl struct {
	Type string `json:"type"`
	Cols int    `json:"cols,omitempty"`
	Rows int    `json:"rows,omitempty"`
	Data string `json:"data,omitempty"`
}

// ptyControlSink receives the effects of one decoded control frame. Extracted
// so the pane compatibility test can replay the exact message shapes without
// a live browser.
type ptyControlSink interface {
	Resize(cols, rows int)
	Input(data string)
	Pong(t int64)
}

// applyPTYControl decodes one pane control frame and applies it. Unknown or
// malformed frames are ignored, exactly as before. Returns true when handled.
func applyPTYControl(data []byte, sink ptyControlSink) bool {
	var c ptyControl
	if json.Unmarshal(data, &c) != nil {
		return false
	}
	switch c.Type {
	case "resize":
		sink.Resize(c.Cols, c.Rows)
	case "input":
		sink.Input(c.Data)
	case "ping":
		sink.Pong(time.Now().UnixMilli())
	default:
		return false
	}
	return true
}

// registerPtyRoutes is called from Server.Handler. /api/* is already behind
// requireAuth, so a websocket handshake must carry the session cookie.
func (s *Server) registerPtyRoutes(mux *http.ServeMux) {
	handleRoute(mux, "GET /api/pty", s.ptySession)
	handleRoute(mux, "GET /api/pty/profiles", s.ptyProfiles)
}

// ptyProfiles lists the shells this host can start. The UI builds its profile
// picker from this, so a Windows install never offers bash and vice versa.
func (s *Server) ptyProfiles(w http.ResponseWriter, r *http.Request) {
	type profile struct {
		ID      string `json:"id"`
		Label   string `json:"label"`
		Default bool   `json:"default,omitempty"`
	}
	out := []profile{}
	switch runtime.GOOS {
	case "windows":
		out = append(out,
			profile{ID: "powershell", Label: "PowerShell", Default: true},
			profile{ID: "cmd", Label: "Command Prompt"},
			profile{ID: "wsl", Label: "WSL (Ubuntu)"},
		)
	default:
		shell := os.Getenv("SHELL")
		if shell == "" {
			shell = "/bin/bash"
		}
		out = append(out, profile{ID: "shell", Label: shell, Default: true})
	}
	writeJSON(w, 200, map[string]any{"profiles": out, "os": runtime.GOOS})
}

// paneSink binds control frames to one live manager session.
type paneSink struct {
	id   string
	conn *websocket.Conn
	mgr  *ptysession.Manager
}

func (p paneSink) Resize(cols, rows int) { _ = p.mgr.Resize(p.id, "", cols, rows) }
func (p paneSink) Input(data string)     { _ = p.mgr.Write(p.id, "", data, "operator") }
func (p paneSink) Pong(t int64)          { _ = p.conn.WriteJSON(map[string]any{"type": "pong", "t": t}) }

// ptySession upgrades the request and proxies one shell for its lifetime. The
// wire protocol is byte-identical to the pre-refactor handler: binary frames
// carry raw shell bytes, control frames are the ptyControl JSON shapes, and
// ping answers {"type":"pong","t":<unixms>}.
func (s *Server) ptySession(w http.ResponseWriter, r *http.Request) {
	spec, err := ptySpecFromQuery(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}

	// Capacity check before upgrade so a full host still gets an HTTP 429.
	if !ptyManager.HasCapacity() {
		writeErr(w, http.StatusTooManyRequests, "too many open terminal sessions")
		return
	}

	conn, err := ptyUpgrader.Upgrade(w, r, nil)
	if err != nil {
		return // Upgrade already wrote the HTTP error
	}
	defer conn.Close()

	sess, err := ptyManager.Open("", spec.Cwd, "operator", spec)
	if err != nil {
		if errors.Is(err, ptysession.ErrTooMany) {
			_ = conn.WriteJSON(map[string]any{"type": "error", "error": "too many open terminal sessions"})
		} else {
			_ = conn.WriteJSON(map[string]any{"type": "error", "error": err.Error()})
			log.Printf("[pty] start %s: %v", spec.Command, err)
		}
		return
	}

	log.Printf("[pty] session open: %s", spec.Command)

	done := make(chan struct{})
	var closeOnce sync.Once
	shutdown := func() {
		closeOnce.Do(func() {
			close(done)
			_ = ptyManager.Close(sess.ID, "")
		})
	}
	defer shutdown()

	// shell -> browser: subscribe to the ONE pump and forward raw bytes.
	out, unsub, err := ptyManager.Subscribe(sess.ID, "")
	if err != nil {
		return
	}
	defer unsub()
	go func() {
		for {
			select {
			case data := <-out:
				if werr := conn.WriteMessage(websocket.BinaryMessage, data); werr != nil {
					shutdown()
					return
				}
			case <-done:
				return
			}
		}
	}()

	// browser -> shell
	sink := paneSink{id: sess.ID, conn: conn, mgr: ptyManager}
	for {
		mt, data, err := conn.ReadMessage()
		if err != nil {
			shutdown()
			return
		}
		if mt == websocket.BinaryMessage {
			if err := ptyManager.Write(sess.ID, "", string(data), "operator"); err != nil {
				shutdown()
				return
			}
			continue
		}
		applyPTYControl(data, sink)
	}
}

// ptySpecFromQuery maps a profile name onto a concrete command. The mapping
// itself lives in ptysession.SpecFromProfile so the pane and the tools share
// one implementation; only the HTTP query parsing stays here.
func ptySpecFromQuery(r *http.Request) (pty.Spec, error) {
	q := r.URL.Query()
	return ptysession.SpecFromProfile(q.Get("profile"), q.Get("distro"), ptysession.HomeDir())
}

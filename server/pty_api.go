package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"github.com/abdelrhmansilem/virusai/pty"
)

// ptyMaxSessions caps concurrent shells. Each one is a real process on the
// operator's machine, so an unbounded endpoint is a fork bomb with a JWT.
const ptyMaxSessions = 8

var (
	ptyMu       sync.Mutex
	ptyOpen     int
	ptyDistroRe = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)
)

// ptyUpgrader accepts connections from the local UI only. The server already
// binds 127.0.0.1, but an explicit origin check keeps a malicious page in a
// normal browser tab from opening a shell through the user's session.
var ptyUpgrader = websocket.Upgrader{
	ReadBufferSize:  32 * 1024,
	WriteBufferSize: 32 * 1024,
	CheckOrigin: func(r *http.Request) bool {
		o := r.Header.Get("Origin")
		if o == "" {
			return true // non-browser client (desktop shell, tests)
		}
		if strings.HasPrefix(o, "file://") {
			return true
		}
		u, err := url.Parse(o)
		if err != nil {
			return false
		}
		host := strings.ToLower(u.Hostname())
		return host == "127.0.0.1" || host == "localhost"
	},
}

type ptyControl struct {
	Type string `json:"type"`
	Cols int    `json:"cols,omitempty"`
	Rows int    `json:"rows,omitempty"`
	Data string `json:"data,omitempty"`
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

// ptySession upgrades the request and proxies one shell for its lifetime.
func (s *Server) ptySession(w http.ResponseWriter, r *http.Request) {
	spec, err := ptySpecFromQuery(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}

	ptyMu.Lock()
	if ptyOpen >= ptyMaxSessions {
		ptyMu.Unlock()
		writeErr(w, http.StatusTooManyRequests, "too many open terminal sessions")
		return
	}
	ptyOpen++
	ptyMu.Unlock()
	defer func() {
		ptyMu.Lock()
		ptyOpen--
		ptyMu.Unlock()
	}()

	conn, err := ptyUpgrader.Upgrade(w, r, nil)
	if err != nil {
		return // Upgrade already wrote the HTTP error
	}
	defer conn.Close()

	sess, err := pty.Start(spec)
	if err != nil {
		_ = conn.WriteJSON(map[string]any{"type": "error", "error": err.Error()})
		log.Printf("[pty] start %s: %v", spec.Command, err)
		return
	}
	defer sess.Close()

	log.Printf("[pty] session open: %s", spec.Command)

	done := make(chan struct{})
	var closeOnce sync.Once
	shutdown := func() {
		closeOnce.Do(func() {
			close(done)
			_ = sess.Close()
			_ = conn.Close()
		})
	}
	defer shutdown()

	// shell -> browser
	go func() {
		buf := make([]byte, 32*1024)
		for {
			n, err := sess.Read(buf)
			if n > 0 {
				if werr := conn.WriteMessage(websocket.BinaryMessage, buf[:n]); werr != nil {
					shutdown()
					return
				}
			}
			if err != nil {
				shutdown()
				return
			}
		}
	}()

	// browser -> shell
	for {
		mt, data, err := conn.ReadMessage()
		if err != nil {
			shutdown()
			return
		}
		if mt == websocket.BinaryMessage {
			if _, err := sess.Write(data); err != nil {
				shutdown()
				return
			}
			continue
		}
		var c ptyControl
		if json.Unmarshal(data, &c) != nil {
			continue
		}
		switch c.Type {
		case "resize":
			_ = sess.Resize(c.Cols, c.Rows)
		case "input":
			if _, err := sess.Write([]byte(c.Data)); err != nil {
				shutdown()
				return
			}
		case "ping":
			_ = conn.WriteJSON(map[string]any{"type": "pong", "t": time.Now().UnixMilli()})
		}
	}
}

// ptySpecFromQuery maps a profile name onto a concrete command. Only known
// profiles are startable: the endpoint never accepts an arbitrary command line.
func ptySpecFromQuery(r *http.Request) (pty.Spec, error) {
	q := r.URL.Query()
	name := q.Get("profile")
	if name == "" {
		name = "default"
	}
	home, _ := os.UserHomeDir()
	env := os.Environ()

	switch runtime.GOOS {
	case "windows":
		switch name {
		case "powershell", "default":
			return pty.Spec{
				Command: "powershell.exe",
				Args:    []string{"-NoLogo", "-NoProfile", "-ExecutionPolicy", "Bypass"},
				Cwd:     home,
				Env:     env,
			}, nil
		case "cmd":
			return pty.Spec{Command: "cmd.exe", Args: []string{"/Q"}, Cwd: home, Env: env}, nil
		case "wsl":
			distro := q.Get("distro")
			if distro == "" {
				distro = "Ubuntu"
			}
			if !ptyDistroRe.MatchString(distro) {
				return pty.Spec{}, errors.New("invalid wsl distribution name")
			}
			return pty.Spec{
				Command: "wsl.exe",
				Args:    []string{"-d", distro, "--", "bash", "-l"},
				Cwd:     home,
				Env:     env,
			}, nil
		}
	default:
		if name == "shell" || name == "default" {
			sh := os.Getenv("SHELL")
			if sh == "" {
				sh = "/bin/bash"
			}
			return pty.Spec{Command: sh, Args: []string{"-l"}, Cwd: home, Env: env}, nil
		}
	}
	return pty.Spec{}, fmt.Errorf("unknown shell profile %q", name)
}

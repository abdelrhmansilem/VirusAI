// Package pty starts an interactive shell attached to a pseudo-console.
//
// Windows uses ConPTY (github.com/UserExistsError/conpty); every other platform
// uses creack/pty. The package is deliberately small: one session, byte in,
// byte out, plus resize. The HTTP layer owns the websocket.
package pty

import (
	"errors"
	"fmt"
	"strings"
)

// ErrUnsupported is returned when the host cannot allocate a pseudo-console.
var ErrUnsupported = errors.New("pty: pseudo-console not available on this host")

// Spec describes the shell to start.
type Spec struct {
	Command string
	Args    []string
	Cwd     string
	Env     []string
	Cols    int
	Rows    int
}

// Session is an interactive shell.
type Session interface {
	Read(p []byte) (int, error)
	Write(p []byte) (int, error)
	Resize(cols, rows int) error
	Close() error
}

// Normalize clamps a spec to values the pty layer will accept. Callers pass
// terminal dimensions straight from a browser, so they are untrusted.
func Normalize(s Spec) Spec {
	if s.Cols <= 0 {
		s.Cols = 120
	}
	if s.Rows <= 0 {
		s.Rows = 30
	}
	if s.Cols > 1000 {
		s.Cols = 1000
	}
	if s.Rows > 400 {
		s.Rows = 400
	}
	return s
}

// CommandLine renders argv as one Windows command line. It is only used by the
// Windows backend; the unix backend keeps argv separate.
//
// This follows the Microsoft quoting rules for CreateProcess: a run of
// backslashes is only special when it precedes a quote.
func CommandLine(command string, args []string) string {
	parts := make([]string, 0, len(args)+1)
	parts = append(parts, quoteWinArg(command))
	for _, a := range args {
		parts = append(parts, quoteWinArg(a))
	}
	return strings.Join(parts, " ")
}

func quoteWinArg(s string) string {
	if s == "" {
		return `""`
	}
	if !strings.ContainsAny(s, " \t\"") {
		return s
	}
	var b strings.Builder
	b.WriteByte('"')
	backslashes := 0
	for _, r := range s {
		switch r {
		case '\\':
			backslashes++
			continue
		case '"':
			b.WriteString(strings.Repeat(`\`, backslashes*2+1))
			b.WriteByte('"')
		default:
			if backslashes > 0 {
				b.WriteString(strings.Repeat(`\`, backslashes))
				backslashes = 0
			}
			b.WriteRune(r)
		}
	}
	if backslashes > 0 {
		b.WriteString(strings.Repeat(`\`, backslashes))
	}
	b.WriteByte('"')
	return b.String()
}

// Validate rejects a spec the host cannot satisfy, before any process starts.
func Validate(s Spec) error {
	if strings.TrimSpace(s.Command) == "" {
		return fmt.Errorf("pty: empty command")
	}
	return nil
}

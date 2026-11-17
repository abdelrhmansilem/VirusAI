//go:build !windows

package pty

import (
	"os"
	"os/exec"
	"sync"

	creackpty "github.com/creack/pty"
)

type unixSession struct {
	f    *os.File
	cmd  *exec.Cmd
	once sync.Once
}

// Start launches the command attached to a unix pseudo-terminal.
func Start(spec Spec) (Session, error) {
	spec = Normalize(spec)
	if err := Validate(spec); err != nil {
		return nil, err
	}

	cmd := exec.Command(spec.Command, spec.Args...)
	cmd.Dir = spec.Cwd
	if len(spec.Env) > 0 {
		cmd.Env = spec.Env
	} else {
		cmd.Env = os.Environ()
	}

	f, err := creackpty.StartWithSize(cmd, &creackpty.Winsize{
		Cols: uint16(spec.Cols),
		Rows: uint16(spec.Rows),
	})
	if err != nil {
		return nil, err
	}
	return &unixSession{f: f, cmd: cmd}, nil
}

func (s *unixSession) Read(p []byte) (int, error)  { return s.f.Read(p) }
func (s *unixSession) Write(p []byte) (int, error) { return s.f.Write(p) }

func (s *unixSession) Resize(cols, rows int) error {
	spec := Normalize(Spec{Cols: cols, Rows: rows})
	return creackpty.Setsize(s.f, &creackpty.Winsize{
		Cols: uint16(spec.Cols),
		Rows: uint16(spec.Rows),
	})
}

func (s *unixSession) Close() error {
	var err error
	s.once.Do(func() {
		err = s.f.Close()
		if s.cmd.Process != nil {
			_ = s.cmd.Process.Kill()
		}
	})
	return err
}

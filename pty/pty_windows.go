//go:build windows

package pty

import (
	"context"
	"io"
	"sync"

	"github.com/UserExistsError/conpty"
)

type winSession struct {
	c      *conpty.ConPty
	once   sync.Once
	closed chan struct{}
}

// Start launches the command attached to a ConPTY pseudo-console.
func Start(spec Spec) (Session, error) {
	spec = Normalize(spec)
	if err := Validate(spec); err != nil {
		return nil, err
	}
	if !conpty.IsConPtyAvailable() {
		return nil, ErrUnsupported
	}

	opts := []conpty.ConPtyOption{conpty.ConPtyDimensions(spec.Cols, spec.Rows)}
	if spec.Cwd != "" {
		opts = append(opts, conpty.ConPtyWorkDir(spec.Cwd))
	}
	if len(spec.Env) > 0 {
		opts = append(opts, conpty.ConPtyEnv(spec.Env))
	}

	c, err := conpty.Start(CommandLine(spec.Command, spec.Args), opts...)
	if err != nil {
		return nil, err
	}
	s := &winSession{c: c, closed: make(chan struct{})}
	// Reap the child so a dead shell does not leave a zombie conhost behind.
	go func() {
		_, _ = c.Wait(context.Background())
		close(s.closed)
	}()
	return s, nil
}

func (s *winSession) Read(p []byte) (int, error)  { return s.c.Read(p) }
func (s *winSession) Write(p []byte) (int, error) { return s.c.Write(p) }

func (s *winSession) Resize(cols, rows int) error {
	spec := Normalize(Spec{Cols: cols, Rows: rows})
	return s.c.Resize(spec.Cols, spec.Rows)
}

// Close terminates the console and waits for the pipe reader to unblock.
func (s *winSession) Close() error {
	var err error
	s.once.Do(func() {
		err = s.c.Close()
	})
	if err == io.EOF {
		return nil
	}
	return err
}

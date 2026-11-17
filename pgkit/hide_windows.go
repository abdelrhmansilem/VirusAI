//go:build windows

package pgkit

import (
	"os/exec"
	"syscall"
)

// createNoWindow keeps the PostgreSQL helpers from flashing a console window in
// a GUI-launched desktop app.
const createNoWindow = 0x08000000

func hideWindow(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.HideWindow = true
	cmd.SysProcAttr.CreationFlags |= createNoWindow
}

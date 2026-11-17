//go:build !windows

package pgkit

import "os/exec"

func hideWindow(cmd *exec.Cmd) {}

package ptysession

import (
	"errors"
	"fmt"
	"os"
	"regexp"
	"runtime"

	"github.com/abdelrhmansilem/virusai/pty"
)

var distroRe = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)

// SpecFromProfile maps a shell profile name onto a concrete command. Only
// known profiles are startable: no arbitrary command line is accepted from a
// pane query or a term_open call. This is the single implementation used by
// both the WebSocket pane and the agent tools (FR-006).
//
// cwd is the working directory supplied by the caller: the pane passes the
// operator's home dir, the tools pass the resolved workspace root.
func SpecFromProfile(profile, distro, cwd string) (pty.Spec, error) {
	return specForOS(runtime.GOOS, profile, distro, cwd, os.Getenv)
}

// specForOS is the platform rule as a pure function, so "a Linux first tab is a
// shell, a Windows one is PowerShell" is checkable on any host instead of only
// where CI happens to run (T040).
func specForOS(goos, profile, distro, cwd string, getenv func(string) string) (pty.Spec, error) {
	if profile == "" {
		profile = "default"
	}
	env := os.Environ()

	switch goos {
	case "windows":
		switch profile {
		case "powershell", "default":
			return pty.Spec{
				Command: "powershell.exe",
				Args:    []string{"-NoLogo", "-NoProfile", "-ExecutionPolicy", "Bypass"},
				Cwd:     cwd, Env: env,
			}, nil
		case "cmd":
			return pty.Spec{Command: "cmd.exe", Args: []string{"/Q"}, Cwd: cwd, Env: env}, nil
		case "wsl":
			if distro == "" {
				distro = "Ubuntu"
			}
			if !distroRe.MatchString(distro) {
				return pty.Spec{}, errors.New("invalid wsl distribution name")
			}
			return pty.Spec{
				Command: "wsl.exe",
				Args:    []string{"-d", distro, "--", "bash", "-l"},
				Cwd:     cwd, Env: env,
			}, nil
		}
	default:
		if profile == "shell" || profile == "default" {
			sh := getenv("SHELL")
			if sh == "" {
				sh = "/bin/bash"
			}
			return pty.Spec{Command: sh, Args: []string{"-l"}, Cwd: cwd, Env: env}, nil
		}
	}
	return pty.Spec{}, fmt.Errorf("unknown shell profile %q", profile)
}

// HomeDir returns the operator home directory used by the pane.
func HomeDir() string {
	home, _ := os.UserHomeDir()
	return home
}

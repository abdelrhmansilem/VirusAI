package headless

// Diff mode's history requirement (specs/022-headless-ci T013, FR-009).
//
// Diff mode restricts white-box work to the files a change touched, and it can
// only know what changed if the repository has the history to compare against. On
// a shallow clone - the default in most CI checkouts - the answer would be "every
// file is new", which is not diff mode at all: it is a full scan wearing its name.
// So the mode refuses rather than widening, and the refusal says what to do about
// it (actions/checkout with fetch-depth: 0).

import (
	"bytes"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

// RequireFullHistory refuses a repository whose history is shallow, and refuses
// when it cannot tell: a run that cannot prove the history is complete cannot
// claim to have restricted itself to a change set.
func RequireFullHistory(dir string) error {
	if strings.TrimSpace(dir) == "" {
		return &SetupError{Detail: "diff mode needs a repository directory to read history from"}
	}
	cmd := exec.Command("git", "-C", dir, "rev-parse", "--is-shallow-repository")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		// git missing, not a repository, or an unreadable one: all three mean the
		// history cannot be vouched for, and guessing would be the widening this
		// check exists to prevent.
		return &SetupError{Detail: fmt.Sprintf("diff mode cannot read the git history of %s (%v); check out the full history (fetch-depth: 0) or run a non-diff mode", dir, gitError(err, stderr.String()))}
	}
	switch strings.TrimSpace(string(out)) {
	case "false":
		return nil
	case "true":
		return &SetupError{Detail: fmt.Sprintf("%s is a shallow clone, so diff mode has no history to compare against; check out the full history (actions/checkout with fetch-depth: 0) or run a non-diff mode", dir)}
	default:
		return &SetupError{Detail: fmt.Sprintf("git did not say whether %s is shallow (answered %q); diff mode refuses rather than assume the history is complete", dir, strings.TrimSpace(string(out)))}
	}
}

// gitError keeps the command's own stderr in the message: "exit status 128" alone
// tells an operator nothing about which of the three causes it was.
func gitError(err error, stderr string) error {
	if msg := strings.TrimSpace(stderr); msg != "" {
		return errors.New(msg)
	}
	return err
}

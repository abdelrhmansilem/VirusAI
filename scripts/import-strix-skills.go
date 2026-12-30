// Command import-strix-skills imports the Strix skill pack (phase 005B).
//
// It is a WRAPPER, not the implementation. The importer lives in
// cmd/skillimport, next to the manifest writer, the secret scanner and the
// validators that phase 005A already uses; this file only supplies the pack
// default so the command line in the spec works as written:
//
//	go run scripts/import-strix-skills.go --source /path/to/strix
//
// Two importers would mean two writers of skills/library.json, and they drift
// the first time one of them changes.
package main

import (
	"fmt"
	"os"
	"os/exec"
)

func main() {
	args := os.Args[1:]
	hasPack := false
	for _, a := range args {
		if a == "--pack" || len(a) > 7 && a[:7] == "--pack=" {
			hasPack = true
			break
		}
	}
	full := []string{"run", "./cmd/skillimport"}
	if !hasPack {
		full = append(full, "--pack", "strix")
	}
	full = append(full, args...)

	cmd := exec.Command("go", full...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Stdin = os.Stdin
	if err := cmd.Run(); err != nil {
		if exit, ok := err.(*exec.ExitError); ok {
			os.Exit(exit.ExitCode())
		}
		fmt.Fprintln(os.Stderr, "import-strix-skills:", err)
		os.Exit(2)
	}
}

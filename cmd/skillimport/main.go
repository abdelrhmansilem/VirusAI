package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// defaultPaths match the phase 005A layout so a bare
// `skillimport --verify` from the repository root does the right thing.
const (
	defaultSelection = "specs/005A-skill-library/SELECTION.md"
	defaultDest      = "skills"
	defaultSrcRoot   = "D:/skills/Skills-Repos"
	defaultManifest  = "skills/library.json"
	// shippedMCPs are the MCP server names the platform actually registers
	// (bundled skill frontmatter + server code: ScopeSentry rows, the browser
	// MCP, the rea MCP). Import-time resolution runs against this set; the
	// server's runtime registry is the authoritative source at run time.
	defaultMCPs = "browser,scopesentry,rea"
)

func usage() {
	fmt.Fprintf(os.Stderr, `skillimport — phase 005A skill library importer

Usage:
  skillimport --selection <SELECTION.md> --dest <dir> [--dry-run] [--force] [--name <n>]...
  skillimport --verify
  skillimport --remove <name>
  skillimport --list

Flags:
  --selection PATH   SELECTION.md to read (default %s)
  --dest DIR         destination skills directory (default %s)
  --source-root DIR  corpus root for SELECTION source aliases (default %s)
  --manifest PATH    library.json to maintain (default <dest>/library.json)
  --name NAME        import one skill from the selection (repeatable)
  --all              import every skill in the selection
  --force            re-import even when the destination already has the skill
  --dry-run          validate and report; write nothing
  --mcps LIST        comma-separated registered MCP server names (default %s)
  --verify           recompute hashes and consistency, report drift
  --remove NAME      remove one manifest-known skill (dir + entry)
  --list             print the manifest table
  --pack strix       import the Strix pack (005B) from --source
  --source PATH      Strix repository root or its skills directory
  --source-ref SHA   commit recorded as source_ref (default %s)
  --binaries-file P  committed runtime tool set (default docs/runtime-binaries.txt)
  --binaries LIST    manual override for the runtime tool set

Exit codes: 0 clean, 1 refused items or drift, 2 usage error.
`, defaultSelection, defaultDest, defaultSrcRoot, defaultMCPs, defaultStrixSourceRef)
}

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	fs := flag.NewFlagSet("skillimport", flag.ContinueOnError)
	fs.Usage = func() { usage() }
	selection := fs.String("selection", defaultSelection, "SELECTION.md path")
	dest := fs.String("dest", defaultDest, "destination skills directory")
	srcRoot := fs.String("source-root", defaultSrcRoot, "corpus root for source aliases")
	manifestFlag := fs.String("manifest", "", "library.json path (default <dest>/library.json)")
	var names []string
	fs.Func("name", "import one skill from the selection (repeatable)", func(s string) error {
		names = append(names, s)
		return nil
	})
	all := fs.Bool("all", false, "import every skill in the selection")
	force := fs.Bool("force", false, "re-import even when present")
	dryRun := fs.Bool("dry-run", false, "validate and report, write nothing")
	mcps := fs.String("mcps", defaultMCPs, "registered MCP server names")
	verify := fs.Bool("verify", false, "verify manifest vs disk")
	remove := fs.String("remove", "", "remove one manifest-known skill")
	list := fs.Bool("list", false, "list manifest entries")
	pack := fs.String("pack", "", "source pack to import (005B: strix)")
	source := fs.String("source", "", "pack source path (--pack strix: the Strix repo root or its skills dir)")
	sourceRef := fs.String("source-ref", defaultStrixSourceRef, "source commit recorded in the manifest")
	binariesFile := fs.String("binaries-file", defaultBinariesFile, "committed runtime tool set (authority for the requirement check)")
	binariesFlag := fs.String("binaries", "", "manual override: comma-separated runtime tools, replaces --binaries-file")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() > 0 {
		// Positional names are an alias for repeated --name.
		names = append(names, fs.Args()...)
	}

	manifestPath := *manifestFlag
	if manifestPath == "" {
		manifestPath = filepath.Join(*dest, "library.json")
	}

	switch {
	case *verify:
		if err := runVerify(manifestPath, *dest); err != nil {
			fmt.Fprintln(os.Stderr, "verify:", err)
			return 1
		}
		return 0
	case *remove != "":
		if err := runRemove(manifestPath, *dest, *remove); err != nil {
			fmt.Fprintln(os.Stderr, "remove:", err)
			return 1
		}
		return 0
	case *list:
		if err := runList(manifestPath); err != nil {
			fmt.Fprintln(os.Stderr, "list:", err)
			return 1
		}
		return 0
	case *pack == defaultStrixPack:
		// 005B: the same manifest writer, secret scanner and validators, a
		// different source layout (flat files) and a conversion step.
		opts := strixOptions{
			source:       *source,
			dest:         *dest,
			manifestPath: manifestPath,
			sourceRef:    *sourceRef,
			dryRun:       *dryRun,
			force:        *force,
			binariesFile: *binariesFile,
			binaries:     splitComma(*binariesFlag),
		}
		res, err := runImportStrixPack(opts)
		if err != nil {
			fmt.Fprintln(os.Stderr, "import:", err)
			return 2
		}
		res.print()
		if len(res.Refused) > 0 {
			return 1
		}
		return 0
	case *all || len(names) > 0:
		opts := importOptions{
			selectionPath: *selection,
			dest:          *dest,
			sourceRoot:    *srcRoot,
			manifestPath:  manifestPath,
			names:         names,
			all:           *all,
			force:         *force,
			dryRun:        *dryRun,
			registeredMCP: mcpSet(*mcps),
		}
		res, err := runImport(opts)
		if err != nil {
			fmt.Fprintln(os.Stderr, "import:", err)
			return 2
		}
		res.print()
		if len(res.Refused) > 0 {
			return 1
		}
		return 0
	default:
		usage()
		return 2
	}
}

// splitComma splits a comma list, dropping blanks.
func splitComma(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// mcpSet parses the --mcps list into a lowercase lookup set.
func mcpSet(list string) map[string]bool {
	out := map[string]bool{}
	for _, m := range strings.Split(list, ",") {
		if m = strings.ToLower(strings.TrimSpace(m)); m != "" {
			out[m] = true
		}
	}
	return out
}

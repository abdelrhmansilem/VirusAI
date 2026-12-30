package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// aptProvides maps an apt package to the executable it provides. A package that
// provides no executable a skill would type maps to "" and is skipped. A runtime
// LIBRARY belongs here as "": libcurl4 and libxml2 are the shared objects hurl
// links against, and no skill ever types them as a command.
var aptProvides = map[string]string{
	"ca-certificates":   "",
	"curl":              "curl",
	"git":               "git",
	"unzip":             "unzip",
	"wget":              "wget",
	"vim":               "vim",
	"jq":                "jq",
	"xz-utils":          "xz",
	"dnsutils":          "dig",
	"iputils-ping":      "ping",
	"netcat-openbsd":    "nc",
	"inetutils-telnet":  "telnet",
	"whois":             "whois",
	"ripgrep":           "rg",
	"nmap":              "nmap",
	"chromium":          "chromium",
	"python3":           "python3",
	"python3-pip":       "pip3",
	"build-essential":   "cc",
	"libpcap-dev":       "",
	"libcurl4":          "",
	"libxml2":           "",
	"postgresql-client": "psql",
	"procps":            "ps",
}

// aptExtraProvides names the additional executables an apt package provides when
// the package is explicitly installed. dnsutils carries both dig and nslookup, and
// skills use both.
var aptExtraProvides = map[string][]string{
	"dnsutils": {"nslookup"},
}

// TestDockerfileBinariesAreListed fails when the runtime image installs an
// executable that docs/runtime-binaries.txt does not list.
//
// Without this, the first person to add a tool to the image leaves the list
// behind, the importer marks the skills that use it degraded, and two thirds of
// the pack quietly disappears from every agent - the exact failure the list
// exists to prevent, arriving a month later with nobody watching.
func TestDockerfileBinariesAreListed(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "Dockerfile"))
	if err != nil {
		t.Fatalf("read Dockerfile: %v", err)
	}
	listed, err := loadRuntimeBinaries(filepath.Join("..", "..", defaultBinariesFile))
	if err != nil {
		t.Fatalf("read %s: %v", defaultBinariesFile, err)
	}

	installed := dockerfileBinaries(string(raw))
	if len(installed) == 0 {
		t.Fatal("parsed no binaries out of the Dockerfile; the parser is broken, not the image")
	}
	for _, name := range installed {
		if !listed[name] {
			t.Errorf("the image installs %q but %s does not list it; add it there in the same change", name, defaultBinariesFile)
		}
	}
}

// dockerfileBinaries extracts the executables the Dockerfile installs: apt
// packages from every install block, the pinned release binaries passed to
// fetch, the sqlmap symlink and bbot.
func dockerfileBinaries(dockerfile string) []string {
	seen := map[string]bool{}
	add := func(name string) {
		if name = strings.TrimSpace(name); name != "" && !strings.HasPrefix(name, "-") {
			seen[name] = true
		}
	}

	// apt install blocks: the package list ends at the next shell operator, so
	// a long RUN script after the install is never read as packages.
	for i := 0; i < len(dockerfile); {
		idx := strings.Index(dockerfile[i:], "apt-get install")
		if idx < 0 {
			break
		}
		rest := dockerfile[i+idx:]
		if cut := strings.IndexAny(rest, "&;"); cut >= 0 {
			rest = rest[:cut]
		}
		for _, pkg := range strings.Fields(rest) {
			switch {
			case pkg == "apt-get" || pkg == "install" || pkg == "update":
				continue
			case strings.HasPrefix(pkg, "-"):
				continue
			case strings.HasSuffix(pkg, "\\"):
				continue
			}
			if mapped, ok := aptProvides[pkg]; ok {
				add(mapped)
				for _, extra := range aptExtraProvides[pkg] {
					add(extra)
				}
				continue
			}
			// An unmapped package is listed verbatim so a new install cannot
			// slip past: the test fails until it is mapped or added to
			// runtime-binaries.txt.
			add(pkg)
		}
		i += idx + len("apt-get install")
	}

	// Pinned release binaries: `fetch "<url>" "<asset>" "<sums>" <name>;`
	fetchRe := regexp.MustCompile(`(?m)^\s*"[^"]*"\s+"[^"]*"\s+([a-z0-9][a-z0-9_-]*);`)
	for _, m := range fetchRe.FindAllStringSubmatch(dockerfile, -1) {
		add(m[1])
	}

	// Binaries installed by a dedicated RUN rather than the fetch helper:
	// `install -m 0755 "/tmp/.../bin/hurl" /out/hurl`.
	installRe := regexp.MustCompile(`(?m)^\s*install\s+-m\s+[0-7]+\s+"[^"]+"\s+/out/([a-z0-9][a-z0-9_-]*)\s*;`)
	for _, m := range installRe.FindAllStringSubmatch(dockerfile, -1) {
		add(m[1])
	}

	// The sqlmap symlink is the only source of that executable.
	if strings.Contains(dockerfile, "/usr/local/bin/sqlmap") {
		add("sqlmap")
	}
	// bbot runs from its own venv.
	if strings.Contains(dockerfile, "python -m venv /opt/bbot") {
		add("bbot")
	}
	// The runtime stage is a python image, so python3 is present.
	if strings.Contains(dockerfile, "FROM python:") {
		add("python3")
	}

	out := make([]string, 0, len(seen))
	for name := range seen {
		out = append(out, name)
	}
	return out
}

// notVisibleToTheParser are entries docs/runtime-binaries.txt lists that the
// Dockerfile does not install with apt-get or a pinned release archive: they come
// out of the Node tarball, out of Playwright's browser install, or out of a venv.
// They are named here with their source so a stale entry cannot hide behind "the
// parser cannot see it".
var notVisibleToTheParser = map[string]string{
	"node":       "nodejs.org tarball unpacked into /usr/local",
	"npx":        "ships with the same Node tarball",
	"playwright": "npm install -g playwright",
	"chromium":   "playwright install --with-deps chromium",
	"bash":       "Debian base image",
	"xargs":      "findutils in the Debian base image",
}

// TestListedBinariesAreInstalled is the other direction, and the more dangerous
// one. docs/runtime-binaries.txt is what the importer believes the image has: a
// line for a binary the image no longer installs keeps every skill that names it
// looking available, and the first sign of trouble is an agent running a command
// that answers "command not found" mid-task.
//
// The installed->listed direction catches a forgotten entry; this one catches a
// stale one, which is the same bug arriving from the other side.
func TestListedBinariesAreInstalled(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "Dockerfile"))
	if err != nil {
		t.Fatalf("read Dockerfile: %v", err)
	}
	listed, err := loadRuntimeBinaries(filepath.Join("..", "..", defaultBinariesFile))
	if err != nil {
		t.Fatalf("read %s: %v", defaultBinariesFile, err)
	}
	installed := map[string]bool{}
	for _, name := range dockerfileBinaries(string(raw)) {
		installed[name] = true
	}

	for name := range listed {
		if installed[name] {
			continue
		}
		if _, ok := notVisibleToTheParser[name]; ok {
			continue
		}
		t.Errorf("%s lists %q but the Dockerfile does not install it and it is not in notVisibleToTheParser; a stale entry makes the importer treat the binary as available", defaultBinariesFile, name)
	}
}

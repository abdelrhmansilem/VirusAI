#!/usr/bin/env python3
"""Emit a CycloneDX 1.5 SBOM for this repository (013: Add SBOM generation).

Reads what the repository actually resolved rather than a lockfile guess:

  * Go modules from `go list -m -json all` (the module graph the build uses,
    with `Replace` honoured so the SBOM names what is compiled);
  * npm packages from `npm ls --all --json` in web/ (the tree that is installed).

Writes CycloneDX JSON to stdout, so it composes with `> sbom.cdx.json` and with a
release step later. No third-party tool is required: `syft` and friends are not
in this repository's toolchain, and an SBOM generator that needs a tool nobody has
installed is an SBOM nobody generates.

Exit status: 0 with a BOM on stdout; 2 when a package manager could not be read,
with the reason on stderr and no partial BOM.
"""
import json
import os
import subprocess
import sys
from urllib.parse import quote

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))


def run(cmd, cwd=ROOT):
    try:
        out = subprocess.run(cmd, cwd=cwd, capture_output=True, text=True, check=False)
    except FileNotFoundError:
        return None, "%s is not installed" % cmd[0]
    if out.returncode != 0 and not out.stdout.strip():
        return None, (out.stderr or "").strip() or "%s exited %d" % (" ".join(cmd), out.returncode)
    return out.stdout, None


def go_components():
    raw, err = run(["go", "list", "-m", "-json", "all"])
    if err:
        return [], err
    # `go list -m -json all` emits a stream of objects, not an array.
    decoder = json.JSONDecoder()
    text, idx, modules = raw, 0, []
    while idx < len(text):
        while idx < len(text) and text[idx].isspace():
            idx += 1
        if idx >= len(text):
            break
        obj, end = decoder.raw_decode(text, idx)
        modules.append(obj)
        idx = end
    out = []
    for mod in modules:
        path, version = mod.get("Path", ""), mod.get("Version", "")
        if not path or mod.get("Main"):
            # The main module is the BOM's subject, not one of its components.
            continue
        replace = mod.get("Replace") or {}
        if replace:
            path = replace.get("Path") or path
            version = replace.get("Version") or version
        if not version:
            continue
        out.append({
            "type": "library",
            "name": path,
            "version": version,
            "purl": "pkg:golang/%s@%s" % (path, quote(version, safe="")),
            "bom-ref": "pkg:golang/%s@%s" % (path, version),
        })
    return out, None


def npm_components():
    web = os.path.join(ROOT, "web")
    if not os.path.isdir(os.path.join(web, "node_modules")):
        return [], "web/node_modules is not installed (run npm ci in web/)"
    raw, err = run(["npm", "ls", "--all", "--json", "--silent"], cwd=web)
    if err:
        return [], err
    try:
        tree = json.loads(raw)
    except json.JSONDecodeError as exc:
        return [], "npm ls did not return JSON: %s" % exc
    out, seen = [], set()

    def walk(node):
        for name, dep in (node.get("dependencies") or {}).items():
            version = dep.get("version")
            if version and (name, version) not in seen:
                seen.add((name, version))
                out.append({
                    "type": "library",
                    "name": name,
                    "version": version,
                    "purl": "pkg:npm/%s@%s" % (quote(name, safe=""), quote(version, safe="")),
                    "bom-ref": "pkg:npm/%s@%s" % (name, version),
                })
            walk(dep)

    walk(tree)
    return out, None


def main():
    components, problems = [], []
    for loader in (go_components, npm_components):
        found, err = loader()
        components.extend(found)
        if err:
            problems.append("%s: %s" % (loader.__name__.replace("_components", ""), err))
    if problems:
        for line in problems:
            print("sbom: " + line, file=sys.stderr)
        return 2
    components.sort(key=lambda c: c["bom-ref"])
    bom = {
        "bomFormat": "CycloneDX",
        "specVersion": "1.5",
        "version": 1,
        "metadata": {
            "tools": [{"vendor": "VirusAI", "name": "virusai-sbom", "version": "1"}],
            "component": {"type": "application", "name": "virusai"},
        },
        "components": components,
    }
    json.dump(bom, sys.stdout, indent=2, sort_keys=True)
    sys.stdout.write("\n")
    return 0


if __name__ == "__main__":
    sys.exit(main())

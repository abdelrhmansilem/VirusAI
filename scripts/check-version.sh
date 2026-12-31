#!/usr/bin/env bash
# The release version has one home: the VERSION file at the repository root.
# Everything that ships a number reads it from there, and this script fails the
# build when a surface disagrees with it.
#
# Surfaces checked:
#   VERSION                     the source of truth (no leading v)
#   web/package.json            the web app package version
#   desktop/package.json        the desktop package version
#   CHANGELOG.md                the newest "## [x]" heading must name this version
#                               or be "Unreleased" while the version is not yet tagged
#
# Not checked, on purpose: the engine binary. `build.sh` injects the version with
# -ldflags at build time and defaults to "dev" for a local build, so a checkout is
# never claiming to be a release.
#
# Usage: scripts/check-version.sh [repo-root]
# Exit 0 when every surface agrees, 1 with a line per disagreement.
set -euo pipefail

root=${1:-$(cd "$(dirname "$0")/.." && pwd)}

fail=0
note() { printf '%s\n' "$*" >&2; fail=1; }

if [ ! -f "$root/VERSION" ]; then
  note "VERSION: missing at $root/VERSION"
  exit 1
fi
version=$(tr -d ' \t\r\n' < "$root/VERSION")
if [ -z "$version" ]; then
  note "VERSION: empty"
  exit 1
fi
if ! printf '%s' "$version" | grep -Eq '^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.]+)?$'; then
  note "VERSION: '$version' is not X.Y.Z or X.Y.Z-suffix"
fi

# package_version <file>: the "version" field of a package.json, without jq so the
# check runs anywhere the rest of the shell scripts do.
package_version() {
  sed -n 's/^[[:space:]]*"version":[[:space:]]*"\([^"]*\)".*/\1/p' "$1" | head -n 1
}

for pkg in web/package.json desktop/package.json; do
  if [ ! -f "$root/$pkg" ]; then
    note "$pkg: missing"
    continue
  fi
  got=$(package_version "$root/$pkg")
  if [ "$got" != "$version" ]; then
    note "$pkg: version '$got' does not match VERSION '$version'"
  fi
done

if [ -f "$root/CHANGELOG.md" ]; then
  # The first "## [" heading is the newest entry.
  newest=$(sed -n 's/^## \[\([^]]*\)\].*/\1/p' "$root/CHANGELOG.md" | head -n 1)
  case "$newest" in
    "$version") ;;
    Unreleased)
      note "CHANGELOG.md: newest section is still [Unreleased]; a release needs [## [$version]]"
      ;;
    *)
      note "CHANGELOG.md: newest section is [$newest], not [$version]"
      ;;
  esac
else
  note "CHANGELOG.md: missing"
fi

if [ "$fail" -ne 0 ]; then
  note ""
  note "The version lives in VERSION. Fix the surface that disagrees; do not edit the others to match by hand."
  exit 1
fi
echo "version $version agrees across VERSION, web/package.json, desktop/package.json and CHANGELOG.md"

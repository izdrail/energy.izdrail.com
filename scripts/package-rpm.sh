#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
version=${VERSION:-0.1.2}
root=$(mktemp -d)
trap 'rm -rf "$root"' EXIT
mkdir -p "$root/SOURCES" "$root/SPECS" dist
cp dist/energy-tracker packaging/energy-tracker.service packaging/energy-tracker.desktop packaging/energy-tracker-rapl.conf packaging/energy-tracker.preset README.md "$root/SOURCES/"
cp packaging/icons/energy-tracker.svg "$root/SOURCES/energy-tracker.svg"
cp LICENSE "$root/SOURCES/LICENSE"
cp packaging/rpm/energy-tracker.spec "$root/SPECS/"
rpmbuild -bb --define "_topdir $root" --define "pkgversion $version" "$root/SPECS/energy-tracker.spec"
find "$root/RPMS" -name '*.rpm' -exec cp '{}' dist/ ';'

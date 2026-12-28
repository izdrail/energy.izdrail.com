#!/bin/sh
# Build Source1 for the Fedora review spec: the vendored Go module tree as a .tar.bz2.
# Equivalent to go-vendor-tools' `go_vendor_archive create energy-tracker.spec`.
# Run at the released version, so the archive matches Source0.
set -eu
cd "$(dirname "$0")/.."
version=${VERSION:-0.1.3}
go mod vendor
tar -cjf "energy-tracker-$version-vendor.tar.bz2" vendor
echo "wrote energy-tracker-$version-vendor.tar.bz2"

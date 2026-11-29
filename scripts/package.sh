#!/usr/bin/env bash
# Builds dist/energy-tracker-<ver>-linux-amd64.tar.gz and a .deb from dist/energy-tracker.
set -euo pipefail
cd "$(dirname "$0")/.."
ver="${VERSION:-0.1.0}"
bin=dist/energy-tracker
[ -x "$bin" ] || { echo "build $bin first"; exit 1; }
stage=$(mktemp -d)
mkdir -p "$stage/energy-tracker-$ver"
cp "$bin" scripts/install.sh scripts/uninstall.sh packaging/energy-tracker.service packaging/energy-tracker.desktop packaging/energy-tracker-rapl.conf README.md "$stage/energy-tracker-$ver/"
tar -C "$stage" -czf "dist/energy-tracker-$ver-linux-amd64.tar.gz" "energy-tracker-$ver"
d="$stage/deb"
install -Dm755 "$bin" "$d/usr/bin/energy-tracker"
install -Dm644 packaging/energy-tracker.service "$d/usr/lib/systemd/user/energy-tracker.service"
install -Dm644 packaging/energy-tracker.desktop "$d/usr/share/applications/energy-tracker.desktop"
install -Dm644 packaging/energy-tracker-rapl.conf "$d/usr/share/doc/energy-tracker/energy-tracker-rapl.conf.example"
install -d "$d/DEBIAN"
cat > "$d/DEBIAN/control" <<CTL
Package: energy-tracker
Version: $ver
Section: utils
Priority: optional
Architecture: amd64
Depends: libc6, libgl1, libx11-6
Recommends: nvidia-utils
Maintainer: Stefan Bogdanescu <bogdan.izdrail@gmail.com>
Description: CPU and GPU energy and electricity cost tracker
 Records CPU (RAPL) and NVIDIA GPU energy use in SQLite and shows hourly,
 daily and per-session usage and cost at your UK tariff.
CTL
dpkg-deb --root-owner-group --build "$d" "dist/energy-tracker_${ver}_amd64.deb" >/dev/null
ls -l dist

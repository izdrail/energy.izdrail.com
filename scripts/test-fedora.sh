#!/bin/sh
# Run inside fedora:latest as root. Does not need privileged Docker or host devices.
set -eu
cd "$(dirname "$0")/.."
dnf install -y golang gcc mesa-libGL-devel libX11-devel libXcursor-devel libXrandr-devel libXinerama-devel libXi-devel libXxf86vm-devel libxkbcommon-devel wayland-devel rpm-build systemd-rpm-macros systemd xorg-x11-server-Xvfb mesa-dri-drivers xorg-x11-xauth ImageMagick
export GOTOOLCHAIN=auto
mkdir -p dist
go vet ./...
go test ./... -race -count=1
CGO_ENABLED=1 go build -trimpath -o dist/energy-tracker ./cmd/energy-tracker
VERSION=${VERSION:-0.1.1} scripts/package-rpm.sh
rpm=$(find dist -name '*.rpm' | head -1)
if rpm -q energy-tracker >/dev/null 2>&1; then
  dnf reinstall -y "./$rpm"
else
  dnf install -y "./$rpm"
fi
rpm -V energy-tracker
energy-tracker probe
mkdir -p /tmp/energy-xdg
chmod 700 /tmp/energy-xdg
export XDG_RUNTIME_DIR=/tmp/energy-xdg
systemd-analyze --user verify /usr/lib/systemd/user/energy-tracker.service
# Run GUI with software rendering, no real desktop/hardware claims.
set +e
LIBGL_ALWAYS_SOFTWARE=1 timeout 12s xvfb-run -a -s "-screen 0 1280x900x24" sh -c 'energy-tracker gui & pid=$!; sleep 5; kill -0 "$pid" || exit 1; magick import -window root dist/fedora-gui.png; wait "$pid"' > dist/fedora-gui.log 2>&1
code=$?
set -e
[ "$code" = 124 ] || { cat dist/fedora-gui.log; exit 1; }
[ -s dist/fedora-gui.png ] || { cat dist/fedora-gui.log; exit 1; }
dnf remove -y energy-tracker
! test -e /usr/bin/energy-tracker
! test -e /usr/lib/systemd/user/energy-tracker.service
printf '%s\n' 'Fedora RPM install/uninstall and headless GUI start passed. Real sensors/session/SELinux not validated.'

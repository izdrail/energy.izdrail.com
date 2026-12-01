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
VERSION=${VERSION:-0.1.2} scripts/package-rpm.sh
rpm=$(find dist -name '*.rpm' | head -1)
if rpm -q energy-tracker >/dev/null 2>&1; then
  dnf reinstall -y "./$rpm"
else
  dnf install -y "./$rpm"
fi
rpm -V energy-tracker
test -f /usr/lib/systemd/user-preset/90-energy-tracker.preset
energy-tracker probe
mkdir -p /tmp/energy-xdg
chmod 700 /tmp/energy-xdg
export XDG_RUNTIME_DIR=/tmp/energy-xdg
systemd-analyze --user verify /usr/lib/systemd/user/energy-tracker.service
# Daemon: start it as the service would, check the socket, and check that `doctor` reports the truth.
energy-tracker daemon > dist/fedora-daemon.log 2>&1 &
dpid=$!
i=0; while [ ! -S "$XDG_RUNTIME_DIR/energy-tracker.sock" ] && [ "$i" -lt 50 ]; do sleep 0.2; i=$((i+1)); done
[ -S "$XDG_RUNTIME_DIR/energy-tracker.sock" ] || { cat dist/fedora-daemon.log; exit 1; }
energy-tracker doctor | grep -q 'background service is running'
kill "$dpid"; wait "$dpid" || true
# Failure path: the real reason must reach the user (data dir that cannot be created).
set +e
XDG_DATA_HOME=/proc/energy-nope energy-tracker doctor > dist/fedora-doctor-fail.log 2>&1
dcode=$?
set -e
[ "$dcode" = 1 ] && grep -q 'did not start' dist/fedora-doctor-fail.log && grep -q 'socket:' dist/fedora-doctor-fail.log || { cat dist/fedora-doctor-fail.log; exit 1; }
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
printf '%s\n' 'Fedora RPM install/uninstall and daemon start and socket, doctor failure report, and headless GUI start passed. Real sensors/session/SELinux not validated.'

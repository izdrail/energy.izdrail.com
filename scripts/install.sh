#!/usr/bin/env bash
# Per-user install (no root): binary in ~/.local/bin, systemd user service, desktop entry.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
bin="${1:-$here/energy-tracker}"
[ -x "$bin" ] || bin="$here/../dist/energy-tracker"
install -Dm755 "$bin" "$HOME/.local/bin/energy-tracker"
install -Dm644 "$here/energy-tracker.service" "$HOME/.config/systemd/user/energy-tracker.service" 2>/dev/null || \
  install -Dm644 "$here/../packaging/energy-tracker.service" "$HOME/.config/systemd/user/energy-tracker.service"
sed -i "s|/usr/bin/energy-tracker|$HOME/.local/bin/energy-tracker|" "$HOME/.config/systemd/user/energy-tracker.service"
install -Dm644 "$here/../packaging/energy-tracker.desktop" "$HOME/.local/share/applications/energy-tracker.desktop" 2>/dev/null || \
  install -Dm644 "$here/energy-tracker.desktop" "$HOME/.local/share/applications/energy-tracker.desktop"
sed -i "s|/usr/bin/energy-tracker|$HOME/.local/bin/energy-tracker|" "$HOME/.local/share/applications/energy-tracker.desktop"
systemctl --user daemon-reload
systemctl --user enable --now energy-tracker.service
echo "Installed. Open 'Energy Tracker' from your launcher, or run: energy-tracker gui"
echo "CPU energy may need the optional RAPL permission rule: see README (Permissions)."

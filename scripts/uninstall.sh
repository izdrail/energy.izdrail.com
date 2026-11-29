#!/usr/bin/env bash
# Removes the per-user install. Your data in ~/.local/share/energy-tracker is kept unless you pass --purge.
set -euo pipefail
systemctl --user disable --now energy-tracker.service 2>/dev/null || true
rm -f "$HOME/.local/bin/energy-tracker" "$HOME/.config/systemd/user/energy-tracker.service" "$HOME/.local/share/applications/energy-tracker.desktop"
systemctl --user daemon-reload 2>/dev/null || true
if [ "${1:-}" = "--purge" ]; then rm -rf "$HOME/.local/share/energy-tracker" "$HOME/.config/energy-tracker"; echo "Data removed."; else echo "Data kept in ~/.local/share/energy-tracker (use --purge to delete)."; fi

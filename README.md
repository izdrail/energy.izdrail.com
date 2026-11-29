# Energy Tracker

Linux desktop app that records CPU and GPU energy use in the background, prices it at your UK tariff, and shows per-session, hourly, daily and lifetime usage, plus a European household price comparison.

## Screenshot

**PREVIEW: simulated sensors, not hardware readings.** This is the real Fyne dashboard rendered by the GUI acceptance test, using synthetic CPU/GPU samples and session history. It does not show personal usage, validate hardware accuracy, or establish a current electricity tariff.

![Energy Tracker dashboard preview with simulated CPU and GPU energy, cost, power and sensor status](docs/screenshots/dashboard.png)

## Download

Release assets (`.tar.gz`, Fedora `.rpm`, `SHA256SUMS.txt`) are published on the GitHub Releases page once a `v*` tag is pushed: https://github.com/izdrail/energy.izdrail.com/releases. The repo is private, so downloads need a signed-in GitHub account with access. A download page is in `docs/index.html`.

## Status (read this first)

- Built and unit-tested in CI. The GUI is verified with a headless renderer and **simulated sensors** (screenshots in `docs/screenshots` are PREVIEW, not hardware readings).
- **Real-hardware validation has NOT been done.** RAPL and nvidia-smi parsing follow the Linux interfaces and a read-only probe taken from a laptop (i7-11800H, RTX 3050) but the full app has not been run against live sensors. Treat numbers as unvalidated until you compare against a wall meter or `nvidia-smi`.
- System tray and autostart are implemented but untested on a real desktop.
- AMD and Intel GPUs are not supported yet (no sensor is created; the UI says so).

## How it works

Two parts that share a SQLite file:

- `energy-tracker daemon` (systemd user service) samples sensors every `sample_seconds` (default 2), keeps sessions and per-interval samples, recovers after a crash, and takes commands (start/pause/resume/stop) over a unix socket.
- `energy-tracker gui` (Fyne) reads history from SQLite and live state from the daemon. Closing the window hides it; tracking continues.

```
hw (Sensor interface: RAPL, NVIDIA)  ->  tracker (state machine, energy maths)  ->  store (SQLite)
pricing (Ofgem reference, Eurostat, manual) ->  ui (dashboard, analytics, prices, settings)
config (JSON)   ipc (unix socket)   app (wiring)
```

### Energy accuracy rules

- CPU: RAPL `package-N` zones only (core/uncore/psys are skipped to avoid double counting; the `intel-rapl-mmio` duplicate of a package is ignored). Cumulative counter, wraparound handled with `max_energy_range_uj`. Labelled "measured".
- GPU: `nvidia-smi` power draw, integrated over time (trapezoid). Labelled "measured power, integrated". Never labelled as a counter.
- Nothing is labelled measured unless it came from a sensor. Unreadable sensors show as unavailable, are never counted as 0 W, and an outage is never bridged with a guessed delta.
- Sleep/stall gaps longer than 5 sampling intervals and backwards clock changes are not integrated.
- Cost uses the tariff in force at each sample, so tariff changes mid-session are exact. The standing charge is shown separately and never attributed to CPU/GPU.

### Prices

- UK default: Ofgem price cap reference (average, default tariff, direct debit, no VAT in the Oct 2026 to Mar 2027 period): 26.32 p/kWh from 1 Oct 2026, 32.69 p/kWh from 1 Jan 2027. Sources: ofgem.gov.uk "Changes to energy price cap" pages (URLs in `internal/pricing/uk.go`). This is a typical default tariff, not your contract. Set your own rate in Settings. Outside the known periods the app does not guess.
- EU: Eurostat `nrg_pc_204` household retail prices (band 2,500-4,999 kWh/yr, all taxes, EUR, half-yearly). Fetched live from the free Eurostat API, with a bundled snapshot (2026-S1) as fallback. These are retail prices, not wholesale. Non-euro countries are shown in EUR as published by Eurostat. Countries without data are not listed; enter them manually.
- GBP equivalents use ECB reference rates (frankfurter.dev, bundled snapshot dated 27 Nov 2026). If a rate is missing, no GBP value is shown.
- No paid services are used.

## Build

Requires Go (see `go.mod`), gcc, and for the GUI: `libgl1-mesa-dev xorg-dev libxkbcommon-dev libwayland-dev`.

```
go test ./...
go build -o dist/energy-tracker ./cmd/energy-tracker        # with GUI
go build -tags nogui -o dist/energy-tracker ./cmd/energy-tracker   # daemon only, no cgo GUI libs
scripts/package.sh                                           # tar.gz + .deb into dist/
```

## Install

Portable: extract the tarball and run `./install.sh` (per-user: `~/.local/bin`, systemd user service, launcher entry). Remove with `./uninstall.sh` (`--purge` also deletes data).
Package: `sudo apt install ./energy-tracker_0.1.0_amd64.deb`, then `systemctl --user enable --now energy-tracker`.

## Permissions (CPU energy)

Linux restricts `energy_uj` to root (a response to the PLATYPUS power side-channel). Without access the app shows "CPU RAPL unreadable" and a **Fix CPU access** button on the dashboard. The button asks for your admin password (polkit/pkexec), then runs `energy-tracker rapl-setup <your uid>` as root: it writes `/etc/tmpfiles.d/energy-tracker-rapl.conf` (top-level `intel-rapl:N` / `amd-rapl:N` counters only, owned by your user, mode 0400), applies it immediately and restarts the daemon. No re-login needed. Undo: delete that file and reboot. Manual alternative: `sudo energy-tracker rapl-setup $(id -u)`. Never run the GUI as root.

## Background service

The GUI starts the daemon itself when it is not running (`systemctl --user start energy-tracker`, falling back to a detached `energy-tracker daemon`). The dashboard also has a **Start background service** button. `install.sh` enables the user service at login.

## Configuration

`~/.config/energy-tracker/config.json` (also editable in Settings): tariff p/kWh, standing charge, effective date, currency, sampling interval, retention days, autostart, manual country prices. Data: `~/.local/share/energy-tracker/energy.db`. CSV export: `energy-tracker export > sessions.csv`. `energy-tracker probe` prints discovered sensors and a reading.

## Known limitations

- Settings changes to tariff/interval need a service restart to apply to the running daemon.
- The daemon reads whole-package CPU energy only; GPU memory/board overheads beyond what nvidia-smi reports are not included.
- Whole-machine consumption (PSU losses, display, drives) is out of scope: this tracks CPU + GPU only.

## Fedora

Fedora packages are built natively in `fedora:latest`. Install the RPM with
`sudo dnf install ./energy-tracker-*.x86_64.rpm`. The portable tarball is also an
option, but its glibc and graphics-library requirements must match the host.
The RPM declares OpenGL/X11/XWayland and Wayland runtime libraries. On a Wayland
desktop the current Fyne build uses XWayland; install your desktop's XWayland
support. NVIDIA's `nvidia-smi` comes from your chosen driver stack and is optional.
Do not install a random NVIDIA package just to satisfy this app.

Enable background tracking in your logged-in session:
`systemctl --user enable --now energy-tracker.service`.
The RPM does not start a service or enable lingering automatically. Remove with
`sudo dnf remove energy-tracker`; your per-user data remains untouched. Disable
the user service before removal. The tarball's install/uninstall scripts target
`~/.local` and are separate from the system RPM installation.

### Optional RAPL permissions on Fedora

Only opt in if you accept granting local users in a dedicated group access to
CPU energy counters (power side-channel implications):

```
sudo groupadd -f energytracker
sudo usermod -aG energytracker "$USER"
sudo cp /usr/share/doc/energy-tracker/energy-tracker-rapl.conf.example /etc/tmpfiles.d/energy-tracker-rapl.conf
sudo systemd-tmpfiles --create /etc/tmpfiles.d/energy-tracker-rapl.conf
```

Log out/in for group membership. Sensor paths depend on hardware; inspect
`energy-tracker probe` and `/sys/class/powercap` before adapting the example.
No permissions are changed by package install. Remove the opt-in rule and reboot
to undo permissions. Never run the GUI as root just to read RAPL.

SELinux: keep enforcing enabled. A container smoke test does not establish that a
real Fedora desktop policy permits every sensor or service action. If access is
denied, inspect `journalctl --user -u energy-tracker` and ask an administrator to
review matching AVCs with `sudo ausearch -m AVC -ts recent`. Do not disable SELinux,
use broad allow rules or relabel sysfs. File a report with the denial and Fedora
version, excluding private paths. Real Fedora tray, login/autostart, RAPL and GPU
telemetry still require on-device acceptance; CI only checks packaging, missing-
sensor behavior and software-rendered Xvfb GUI startup.

# Energy Tracker

Linux desktop app that records CPU and GPU energy use in the background, prices it at your UK tariff, and shows per-session, hourly, daily and lifetime usage, plus a European household price comparison.

## Download

Release assets (`.deb`, `.tar.gz`, `SHA256SUMS.txt`) are published on the GitHub Releases page once a `v*` tag is pushed: https://github.com/izdrail/energy.izdrail.com/releases. The repo is private, so downloads need a signed-in GitHub account with access. A download page is in `docs/index.html`.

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

Linux restricts `energy_uj` to root (a response to the PLATYPUS power side-channel). Without access the app shows "CPU RAPL unreadable". Options:

1. Opt in: create group `energytracker`, add your user, install `energy-tracker-rapl.conf` into `/etc/tmpfiles.d/`, reboot. This makes the counters readable to that group on this machine. Remove the file to undo.
2. Run the daemon as root (not recommended).

## Configuration

`~/.config/energy-tracker/config.json` (also editable in Settings): tariff p/kWh, standing charge, effective date, currency, sampling interval, retention days, autostart, manual country prices. Data: `~/.local/share/energy-tracker/energy.db`. CSV export: `energy-tracker export > sessions.csv`. `energy-tracker probe` prints discovered sensors and a reading.

## Known limitations

- Settings changes to tariff/interval need a service restart to apply to the running daemon.
- The daemon reads whole-package CPU energy only; GPU memory/board overheads beyond what nvidia-smi reports are not included.
- Whole-machine consumption (PSU losses, display, drives) is out of scope: this tracks CPU + GPU only.

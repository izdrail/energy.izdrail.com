# COPR setup (Stefan, ~10 min, needs his Fedora account)
1. Create or log in to a Fedora Account: https://accounts.fedoraproject.org. Accept the FPCA agreement.
2. Open https://copr.fedorainfracloud.org, log in, "New Project": name energy-tracker; chroots fedora-rawhide, fedora-43, fedora-42 (x86_64); enable "internet access during build" OFF (vendor tarball is used).
3. Add a build: "Upload" tab, give it energy-tracker-0.1.2-1.src.rpm (host builds it: `rpmbuild -bs energy-tracker.spec` with Sources in ~/rpmbuild/SOURCES). The repo is public now, but the build needs the vendor tarball, so Upload the SRPM.
4. After the build succeeds: `sudo dnf copr enable <fasuser>/energy-tracker && sudo dnf install energy-tracker`.
5. First run: use the app's "Fix CPU access" button (or `sudo energy-tracker rapl-setup $(id -u)`) if you want CPU counters; the package installs no group and no permissions rule. `systemctl --user enable --now energy-tracker` starts the service now.
Notes: license is MIT (metainfo metadata_license stays CC0-1.0), acceptable for official Fedora.

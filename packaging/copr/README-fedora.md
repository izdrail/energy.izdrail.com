# Fedora packaging hand-off (files go in packaging/ upstream)
Placeholders to fill: CC0-1.0 (spec, metainfo), packager name/email in %changelog. Upstream needs a LICENSE file and a public repo.
Also needed upstream: packaging/energy-tracker.metainfo.xml, packaging/energy-tracker-rapl.conf (exists as Source3 today), an icon (energy-tracker.svg/png, install to hicolor), and a Fedora CI job (container, rpmbuild, install, start daemon, check socket).

## Build the vendor tarball (once per release)
    git archive --prefix=energy.izdrail.com-0.1.2/ -o energy.izdrail.com-0.1.2.tar.gz v0.1.2
    go mod vendor && tar -czf energy-tracker-0.1.2-vendor.tar.gz vendor
(Fedora policy prefers distro Go packages; vendoring is accepted for apps with many deps but must list bundled libs with Provides: bundled(golang(...)). Use `go_vendor_archive`/`go-vendor-tools` for the official review.)

## Local test on Fedora
    sudo dnf install rpm-build rpmdevtools mock && mock -r fedora-rawhide-x86_64 --buildsrpm --spec energy-tracker.spec --sources . --resultdir out && mock -r fedora-rawhide-x86_64 out/*.src.rpm
    rpmlint out/*.rpm

## COPR (no review needed, usable right away)
1. Create a Fedora Account (accounts.fedoraproject.org), log in at copr.fedorainfracloud.org, create project energy-tracker, chroots fedora-rawhide, fedora-43, fedora-42 x86_64.
2. Upload the SRPM (or use SCM source: clone URL of the public repo, spec path packaging/rpm/energy-tracker.spec).
3. Users: `sudo dnf copr enable <fasuser>/energy-tracker && sudo dnf install energy-tracker`, then `systemctl --user enable --now energy-tracker`.
Upload the SRPM to COPR (the vendor tarball is a separate source).

## Official Fedora review
1. Needs FAS account, public source, open-source license, rpmlint clean, builds in mock.
2. File a Bugzilla "Review Request" (product Fedora, component Package Review) with the spec and SRPM URLs (see review-request.txt). First-time packagers need a sponsor: ask on the Fedora devel list or fedora-devel Matrix.
3. After approval, request a repo with `fedpkg request-repo energy-tracker <bug>` and build in Koji.

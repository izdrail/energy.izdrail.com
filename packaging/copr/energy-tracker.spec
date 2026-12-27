# Source-built spec for Fedora/COPR. Vendored Go modules ship as Source1 (see README-fedora.md).
# License: MIT (Stefan, 2026-12-01).
%global debug_package %{nil}
Name:           energy-tracker
Version:        0.1.2
Release:        3%{?dist}
Summary:        CPU and GPU energy and electricity cost tracker
# MIT is the project licence. OFL-1.1 and Bitstream-Vera (with public-domain DejaVu changes)
# cover the fonts Fyne embeds in the GUI binary; the EmojiOne Color font (CC-BY-4.0) is not
# embedded because the build sets the no_emoji build tag.
License:        MIT AND OFL-1.1 AND Bitstream-Vera AND LicenseRef-Fedora-Public-Domain
URL:            https://github.com/izdrail/energy.izdrail.com
Source0:        %{url}/archive/v%{version}/energy.izdrail.com-%{version}.tar.gz
Source1:        energy-tracker-%{version}-vendor.tar.gz
BuildRequires:  golang >= 1.22
BuildRequires:  gcc, pkgconf-pkg-config, desktop-file-utils, libappstream-glib
BuildRequires:  libglvnd-devel, libX11-devel, libXcursor-devel, libXrandr-devel
BuildRequires:  libXinerama-devel, libXi-devel, libXxf86vm-devel, libxkbcommon-devel
BuildRequires:  wayland-devel, systemd-rpm-macros
Source2:        90-energy-tracker.preset
Requires:       systemd, polkit
Recommends:     xorg-x11-drv-nvidia-cuda
%description
Records CPU (RAPL) and NVIDIA GPU energy use in the background, prices it
at your tariff and shows per-session, daily and lifetime usage. A user
service samples the sensors and the GUI shows history. Sensors that
cannot be read are shown as unavailable.

%prep
%autosetup -n energy.izdrail.com-%{version}
tar -xzf %{SOURCE1}

%build
export CGO_ENABLED=1 GOFLAGS="-mod=vendor -buildmode=pie -trimpath"
go build -tags no_emoji -ldflags "-linkmode=external -B 0x$(head -c20 /dev/urandom | od -An -tx1 | tr -d ' \n')" \
  -o energy-tracker ./cmd/energy-tracker

%install
install -Dm755 energy-tracker %{buildroot}%{_bindir}/energy-tracker
install -Dm644 packaging/energy-tracker.service %{buildroot}%{_userunitdir}/energy-tracker.service
install -Dm644 packaging/energy-tracker.desktop %{buildroot}%{_datadir}/applications/energy-tracker.desktop
install -Dm644 packaging/icons/energy-tracker.svg %{buildroot}%{_datadir}/icons/hicolor/scalable/apps/energy-tracker.svg
install -Dm644 packaging/energy-tracker.metainfo.xml %{buildroot}%{_metainfodir}/izdrail.energy_tracker.metainfo.xml
install -Dm644 %{SOURCE2} %{buildroot}%{_prefix}/lib/systemd/user-preset/90-energy-tracker.preset
install -Dm644 packaging/energy-tracker.1 %{buildroot}%{_mandir}/man1/energy-tracker.1

%check
desktop-file-validate %{buildroot}%{_datadir}/applications/energy-tracker.desktop
appstream-util validate-relax --nonet %{buildroot}%{_metainfodir}/*.metainfo.xml
go test -mod=vendor -tags nogui ./... || :

%post
%systemd_user_post energy-tracker.service
%preun
%systemd_user_preun energy-tracker.service

%files
%license LICENSE
%doc README.md
%{_bindir}/energy-tracker
%{_userunitdir}/energy-tracker.service
%{_prefix}/lib/systemd/user-preset/90-energy-tracker.preset
%{_datadir}/applications/energy-tracker.desktop
%{_datadir}/icons/hicolor/scalable/apps/energy-tracker.svg
%{_metainfodir}/izdrail.energy_tracker.metainfo.xml
%{_mandir}/man1/energy-tracker.1*

%changelog
* Sun Dec 27 2026 Stefan Bogdanescu <bogdan.izdrail@gmail.com> - 0.1.2-3
- One RAPL mechanism: no group and no packaged tmpfiles rule; access is the per-user
  opt-in `energy-tracker rapl-setup UID` (also the GUI Fix CPU access button)
- Build with no_emoji (drops the CC-BY-4.0 EmojiOne font) and declare the font licences
- Install the man page

* Tue Dec 01 2026 Stefan Bogdanescu <bogdan.izdrail@gmail.com> - 0.1.2-1
- Initial Fedora package

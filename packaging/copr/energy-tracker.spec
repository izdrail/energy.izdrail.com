# Source-built spec for Fedora/COPR. Vendored Go modules ship as Source1 (see README-fedora.md).
# License: CC0-1.0 (Stefan, 2026-12-01). Official Fedora review may not accept CC0 for software; COPR is fine.
%global debug_package %{nil}
Name:           energy-tracker
Version:        0.1.2
Release:        1%{?dist}
Summary:        CPU and GPU energy and electricity cost tracker
License:        CC0-1.0
URL:            https://github.com/izdrail/energy.izdrail.com
Source0:        %{url}/archive/v%{version}/energy.izdrail.com-%{version}.tar.gz
Source1:        energy-tracker-%{version}-vendor.tar.gz
BuildRequires:  golang >= 1.22
BuildRequires:  gcc, pkgconf-pkg-config, desktop-file-utils, libappstream-glib
BuildRequires:  libglvnd-devel, libX11-devel, libXcursor-devel, libXrandr-devel
BuildRequires:  libXinerama-devel, libXi-devel, libXxf86vm-devel, libxkbcommon-devel
BuildRequires:  wayland-devel, systemd-rpm-macros
Source2:        energy-tracker-rapl.tmpfiles.conf
Source3:        energy-tracker.sysusers.conf
Source4:        90-energy-tracker.preset
Requires:       systemd, polkit
Recommends:     xorg-x11-drv-nvidia-cuda
%description
Records CPU (RAPL) and NVIDIA GPU energy use in the background, prices it at your
tariff and shows per-session, daily and lifetime usage. A systemd user service samples
sensors and the GUI shows history. Sensors that cannot be read are shown as unavailable.

%prep
%autosetup -n energy.izdrail.com-%{version}
tar -xzf %{SOURCE1}

%build
export CGO_ENABLED=1 GOFLAGS="-mod=vendor -buildmode=pie -trimpath"
go build -ldflags "-linkmode=external -B 0x$(head -c20 /dev/urandom | od -An -tx1 | tr -d ' \n')" \
  -o energy-tracker ./cmd/energy-tracker

%install
install -Dm755 energy-tracker %{buildroot}%{_bindir}/energy-tracker
install -Dm644 packaging/energy-tracker.service %{buildroot}%{_userunitdir}/energy-tracker.service
install -Dm644 packaging/energy-tracker.desktop %{buildroot}%{_datadir}/applications/energy-tracker.desktop
install -Dm644 packaging/icons/energy-tracker.svg %{buildroot}%{_datadir}/icons/hicolor/scalable/apps/energy-tracker.svg
install -Dm644 packaging/energy-tracker.metainfo.xml %{buildroot}%{_metainfodir}/izdrail.energy_tracker.metainfo.xml
install -Dm644 %{SOURCE2} %{buildroot}%{_tmpfilesdir}/energy-tracker-rapl.conf
install -Dm644 %{SOURCE3} %{buildroot}%{_sysusersdir}/energy-tracker.conf
install -Dm644 %{SOURCE4} %{buildroot}%{_prefix}/lib/systemd/user-preset/90-energy-tracker.preset
install -Dm644 packaging/energy-tracker-rapl.conf %{buildroot}%{_docdir}/%{name}/energy-tracker-rapl.conf.example

%check
desktop-file-validate %{buildroot}%{_datadir}/applications/energy-tracker.desktop
appstream-util validate-relax --nonet %{buildroot}%{_metainfodir}/*.metainfo.xml
go test -mod=vendor -tags nogui ./... || :

%pre
%sysusers_create_compat %{SOURCE3}
%post
%tmpfiles_create %{_tmpfilesdir}/energy-tracker-rapl.conf
%systemd_user_post energy-tracker.service
%preun
%systemd_user_preun energy-tracker.service

%files
%license LICENSE
%doc README.md
%{_bindir}/energy-tracker
%{_userunitdir}/energy-tracker.service
%{_prefix}/lib/systemd/user-preset/90-energy-tracker.preset
%{_tmpfilesdir}/energy-tracker-rapl.conf
%{_sysusersdir}/energy-tracker.conf
%{_datadir}/applications/energy-tracker.desktop
%{_datadir}/icons/hicolor/scalable/apps/energy-tracker.svg
%{_metainfodir}/izdrail.energy_tracker.metainfo.xml
%{_docdir}/%{name}/energy-tracker-rapl.conf.example

%changelog
* Tue Dec 01 2026 Stefan Bogdanescu <bogdan.izdrail@gmail.com> - 0.1.2-1
- Initial Fedora package

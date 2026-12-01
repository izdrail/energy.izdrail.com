Name: energy-tracker
Version: %{?pkgversion}%{!?pkgversion:0.1.2}
Release: 1%{?dist}
Summary: CPU and GPU energy and electricity cost tracker
License: MIT
URL: https://github.com/izdrail/energy.izdrail.com
Source0: energy-tracker
Source1: energy-tracker.service
Source2: energy-tracker.desktop
Source9: energy-tracker.svg
Source8: LICENSE
Source3: energy-tracker-rapl.conf
Source4: README.md
Source5: energy-tracker.preset
BuildRequires: gcc, golang, pkgconf-pkg-config, systemd-rpm-macros
Requires: glibc, libGL, libX11, libXcursor, libXrandr, libXinerama, libXi, libXxf86vm
Requires: libxkbcommon, libwayland-client, libwayland-cursor, libwayland-egl, xorg-x11-server-Xwayland, systemd
# NVIDIA tooling is optional and provided by the chosen NVIDIA driver stack.
%global debug_package %{nil}
%description
Local CPU/GPU energy monitoring with a desktop GUI and user service.
Hardware without readable sensors remains available with explicit unavailable states.
%prep
%build
%install
install -Dm755 %{SOURCE0} %{buildroot}%{_bindir}/energy-tracker
install -Dm644 %{SOURCE1} %{buildroot}%{_userunitdir}/energy-tracker.service
install -Dm644 %{SOURCE2} %{buildroot}%{_datadir}/applications/energy-tracker.desktop
install -Dm644 %{SOURCE8} %{buildroot}%{_licensedir}/energy-tracker/LICENSE
install -Dm644 %{SOURCE9} %{buildroot}%{_datadir}/icons/hicolor/scalable/apps/energy-tracker.svg
install -Dm644 %{SOURCE3} %{buildroot}%{_docdir}/energy-tracker/energy-tracker-rapl.conf.example
install -Dm644 %{SOURCE4} %{buildroot}%{_docdir}/energy-tracker/README.md
install -Dm644 %{SOURCE5} %{buildroot}%{_prefix}/lib/systemd/user-preset/90-energy-tracker.preset
%post
%systemd_user_post energy-tracker.service
%preun
%systemd_user_preun energy-tracker.service
%files
%license %{_licensedir}/energy-tracker/LICENSE
%{_bindir}/energy-tracker
%{_userunitdir}/energy-tracker.service
%{_prefix}/lib/systemd/user-preset/90-energy-tracker.preset
%{_datadir}/applications/energy-tracker.desktop
%{_datadir}/icons/hicolor/scalable/apps/energy-tracker.svg
%{_docdir}/energy-tracker/*

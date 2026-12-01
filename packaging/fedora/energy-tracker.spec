# Fedora review spec (go-vendor-tools).
%bcond check 1
%global goipath         energy.izdrail.com
%global tag             v%{version}
%global gomodulesmode   GO111MODULE=on
%global forgeurl        https://github.com/izdrail/energy.izdrail.com
Version:                0.1.2
%gometa -L -f
Name:           energy-tracker
Release:        2%{?dist}
Summary:        CPU and GPU energy and electricity cost tracker
# MIT for the project; the rest is the go_vendor_license expression for the vendor archive
License:        Apache-2.0 AND BSD-2-Clause AND BSD-3-Clause AND ISC AND LicenseRef-Fedora-Public-Domain AND MIT AND Zlib AND (BSD-3-Clause OR Unlicense)
URL:            %{forgeurl}
Source0:        %{forgesource}
Source1:        energy-tracker-%{version}-vendor.tar.bz2
Source2:        go-vendor-tools.toml
Source3:        energy-tracker-rapl.tmpfiles.conf
Source4:        energy-tracker.sysusers.conf
BuildRequires:  go-rpm-macros, go-vendor-tools, systemd-rpm-macros
BuildRequires:  gcc, pkgconf-pkg-config, desktop-file-utils, libappstream-glib
BuildRequires:  libglvnd-devel, libX11-devel, libXcursor-devel, libXrandr-devel
BuildRequires:  libXinerama-devel, libXi-devel, libXxf86vm-devel, libxkbcommon-devel, wayland-devel
Requires:       polkit
%{?sysusers_requires_compat}
%description
Energy Tracker records CPU (RAPL) and NVIDIA GPU energy use in the
background through a user service, prices it at the user's tariff and
shows per-session, daily and lifetime usage in a GUI. Sensors that cannot
be read are shown as unavailable.

%prep
%goprep -A
%setup -q -T -D -a1 %{forgesetupargs}
%generate_buildrequires
%go_vendor_license_buildrequires -c %{S:2}

%build
%define currentgoldflags -X main.version=%{version}
%gobuild -o %{gobuilddir}/bin/energy-tracker ./cmd/energy-tracker
%{go_vendor_license_report -c %{S:2}} || :

%install
%go_vendor_license_install -c %{S:2}
install -Dpm0755 %{gobuilddir}/bin/energy-tracker %{buildroot}%{_bindir}/energy-tracker
install -Dpm0644 packaging/energy-tracker.service %{buildroot}%{_userunitdir}/energy-tracker.service
install -Dpm0644 packaging/energy-tracker.desktop %{buildroot}%{_datadir}/applications/energy-tracker.desktop
install -Dpm0644 packaging/energy-tracker.metainfo.xml %{buildroot}%{_metainfodir}/izdrail.energy_tracker.metainfo.xml
install -Dpm0644 %{S:3} %{buildroot}%{_tmpfilesdir}/energy-tracker-rapl.conf
install -Dpm0644 %{S:4} %{buildroot}%{_sysusersdir}/energy-tracker.conf

%check
%go_vendor_license_check -c %{S:2}
desktop-file-validate %{buildroot}%{_datadir}/applications/energy-tracker.desktop
appstream-util validate-relax --nonet %{buildroot}%{_metainfodir}/*.metainfo.xml
%if %{with check}
%gotest -tags nogui ./...
%endif

%pre
%sysusers_create_compat %{S:4}

%post
%tmpfiles_create %{_tmpfilesdir}/energy-tracker-rapl.conf
%systemd_user_post energy-tracker.service

%preun
%systemd_user_preun energy-tracker.service

%files -f %{go_vendor_license_filelist}
%doc README.md
%{_bindir}/energy-tracker
%{_userunitdir}/energy-tracker.service
%{_datadir}/applications/energy-tracker.desktop
%{_metainfodir}/izdrail.energy_tracker.metainfo.xml
%{_tmpfilesdir}/energy-tracker-rapl.conf
%{_sysusersdir}/energy-tracker.conf

%changelog
* Tue Dec 01 2026 Stefan Bogdanescu <bogdan.izdrail@gmail.com> - 0.1.2-2
- Add %%systemd_user_post and %%systemd_user_preun for the user unit (fedora-review)

* Tue Dec 01 2026 Stefan Bogdanescu <bogdan.izdrail@gmail.com> - 0.1.2-1
- Initial package

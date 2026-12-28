# Fedora review spec. Go modules are vendored (Source1); see packaging/fedora/README.md.
%bcond check 1
%global goipath         energy.izdrail.com
%global tag             v%{version}
%global gomodulesmode   GO111MODULE=on
%global forgeurl        https://github.com/izdrail/energy.izdrail.com
Version:                0.1.3
%gometa -L -f
Name:           energy-tracker
Release:        1%{?dist}
Summary:        CPU and GPU energy and electricity cost tracker
# MIT is the project licence. The long expression is the go_vendor_license result for the
# vendor archive (Source1). Its last two terms are not from that scan: they cover the fonts
# Fyne embeds in the GUI binary (Noto Sans and Inter under OFL-1.1, DejaVu Sans Mono for
# Powerline under Bitstream Vera with public-domain DejaVu changes). go mod vendor does not
# copy their licence files, so they ship as Source4/Source5. The EmojiOne Color font
# (CC-BY-4.0) is not embedded because %build sets the no_emoji build tag.
License:        Apache-2.0 AND Bitstream-Vera AND BSD-2-Clause AND BSD-3-Clause AND ISC AND LicenseRef-Fedora-Public-Domain AND MIT AND OFL-1.1 AND Zlib AND (BSD-3-Clause OR Unlicense)
URL:            %{forgeurl}
Source0:        %{forgesource}
# Source1 is generated, not published. From the unpacked Source0 tree, go-vendor-tools'
#   go_vendor_archive create energy-tracker.spec
# runs `go mod vendor` and writes energy-tracker-<version>-vendor.tar.bz2 containing
# vendor/. scripts/vendor-archive.sh does the same by hand for environments without
# go-vendor-tools. Either way it is regenerated at the released version, so it always
# matches Source0.
Source1:        energy-tracker-%{version}-vendor.tar.bz2
Source2:        go-vendor-tools.toml
Source3:        energy-tracker.1
Source4:        LICENSE-OFL-1.1-Noto-Inter.txt
Source5:        LICENSE-DejaVu-Powerline.txt
BuildRequires:  go-rpm-macros
BuildRequires:  go-vendor-tools
BuildRequires:  systemd-rpm-macros
BuildRequires:  gcc
BuildRequires:  pkgconf-pkg-config
BuildRequires:  desktop-file-utils
BuildRequires:  libappstream-glib
BuildRequires:  libglvnd-devel
BuildRequires:  libX11-devel
BuildRequires:  libXcursor-devel
BuildRequires:  libXrandr-devel
BuildRequires:  libXinerama-devel
BuildRequires:  libXi-devel
BuildRequires:  libXxf86vm-devel
BuildRequires:  libxkbcommon-devel
BuildRequires:  wayland-devel
Requires:       hicolor-icon-theme
Requires:       polkit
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
export GO_LDFLAGS="-X main.version=%{version}"
# no_emoji drops the EmojiOne Color font (CC-BY-4.0) from the binary; the GUI does not use
# emoji, and any emoji in user data fall back to the system emoji font.
export GO_BUILDTAGS="no_emoji"
%gobuild -o %{gobuilddir}/bin/energy-tracker ./cmd/energy-tracker
%{go_vendor_license_report -c %{S:2}} || :

%install
%go_vendor_license_install -c %{S:2}
install -Dpm0755 %{gobuilddir}/bin/energy-tracker %{buildroot}%{_bindir}/energy-tracker
install -Dpm0644 packaging/energy-tracker.service %{buildroot}%{_userunitdir}/energy-tracker.service
install -Dpm0644 packaging/energy-tracker.desktop %{buildroot}%{_datadir}/applications/energy-tracker.desktop
install -Dpm0644 packaging/icons/energy-tracker.svg %{buildroot}%{_datadir}/icons/hicolor/scalable/apps/energy-tracker.svg
install -Dpm0644 packaging/energy-tracker.metainfo.xml %{buildroot}%{_metainfodir}/izdrail.energy_tracker.metainfo.xml
install -Dpm0644 %{S:3} %{buildroot}%{_mandir}/man1/energy-tracker.1
install -Dpm0644 %{S:4} %{buildroot}%{_licensedir}/%{name}/fonts/LICENSE-OFL-1.1-Noto-Inter.txt
install -Dpm0644 %{S:5} %{buildroot}%{_licensedir}/%{name}/fonts/LICENSE-DejaVu-Powerline.txt

%check
# No %go_vendor_license_check here: it compares the License tag with the vendor-archive scan
# for equality, and the tag also carries the two font terms that the scan cannot see. After
# refreshing Source1, run `go_vendor_license report` by hand and compare.
desktop-file-validate %{buildroot}%{_datadir}/applications/energy-tracker.desktop
appstream-util validate-relax --nonet %{buildroot}%{_metainfodir}/*.metainfo.xml
%if %{with check}
%gotest -tags "nogui no_emoji" ./...
%endif

%post
%systemd_user_post energy-tracker.service

%preun
%systemd_user_preun energy-tracker.service

%files -f %{go_vendor_license_filelist}
%doc README.md
%{_bindir}/energy-tracker
%{_userunitdir}/energy-tracker.service
%{_datadir}/applications/energy-tracker.desktop
%{_datadir}/icons/hicolor/scalable/apps/energy-tracker.svg
%{_metainfodir}/izdrail.energy_tracker.metainfo.xml
%{_mandir}/man1/energy-tracker.1*
%license %{_licensedir}/%{name}/fonts/LICENSE-OFL-1.1-Noto-Inter.txt
%license %{_licensedir}/%{name}/fonts/LICENSE-DejaVu-Powerline.txt

%changelog
* Mon Dec 28 2026 Stefan Bogdanescu <bogdan.izdrail@gmail.com> - 0.1.3-1
- Update to upstream 0.1.3: the README no longer documents a group or a packaged
  tmpfiles rule for RAPL access, and the application warning names the per-user
  opt-in `energy-tracker rapl-setup UID`
- No other packaging changes; Source1 regenerated at 0.1.3

* Sun Dec 27 2026 Stefan Bogdanescu <bogdan.izdrail@gmail.com> - 0.1.2-3
- Cover the Fyne-embedded fonts in License (OFL-1.1, Bitstream Vera, public-domain DejaVu
  changes), build with no_emoji to drop the CC-BY-4.0 EmojiOne font, and ship the font
  licence texts
- Install the application icon to the hicolor scalable apps directory and require
  hicolor-icon-theme
- One RAPL mechanism: the package no longer creates a group or installs a tmpfiles rule, so
  installing never relaxes the PLATYPUS mitigation; access is the per-user opt-in
  `energy-tracker rapl-setup UID` (also the GUI Fix CPU access button)
- Add a man page, explain how Source1 is generated, one BuildRequires per line, and drop
  the sysusers compat macros that produced an empty %pre

* Tue Dec 01 2026 Stefan Bogdanescu <bogdan.izdrail@gmail.com> - 0.1.2-2
- Add %%systemd_user_post and %%systemd_user_preun for the user unit (fedora-review)

* Tue Dec 01 2026 Stefan Bogdanescu <bogdan.izdrail@gmail.com> - 0.1.2-1
- Initial package

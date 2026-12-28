# Fedora review package

`energy-tracker.spec` is the package that goes to Fedora review (Bugzilla 2588044). It uses
go-vendor-tools: the Go modules ship as the generated vendor archive `Source1`, and
`%go_vendor_license_*` handles the licence files and the `bundled(golang(...))` provides.

## Sources to stage in SOURCES/

| Source | File in this repo |
| --- | --- |
| Source0 | downloaded by the forge macros from `https://github.com/izdrail/energy.izdrail.com/archive/v0.1.3/` |
| Source1 | `energy-tracker-0.1.3-vendor.tar.bz2`, generated (see below) |
| Source2 | `packaging/fedora/go-vendor-tools.toml` |
| Source3 | `packaging/energy-tracker.1` |
| Source4 | `packaging/fedora/licenses/LICENSE-OFL-1.1-Noto-Inter.txt` |
| Source5 | `packaging/fedora/licenses/LICENSE-DejaVu-Powerline.txt` |

## Generate Source1

From the unpacked Source0 tree (or a checkout of the same tag):

```
go_vendor_archive create energy-tracker.spec      # go-vendor-tools
```

Without go-vendor-tools, `scripts/vendor-archive.sh` does the same thing with `go mod vendor`.
Either way the archive holds `vendor/` and is regenerated at the released version, so it always
matches Source0.

## Build and check

```
rpmbuild -bs energy-tracker.spec
rpmbuild --rebuild energy-tracker-0.1.3-3.*.src.rpm     # or: rpmbuild -ba energy-tracker.spec
rpmlint energy-tracker-0.1.3-3.*.src.rpm *.rpm
```

`%check` does not run `%go_vendor_license_check`: that macro compares the `License:` tag with the
vendor-archive scan for equality, and the tag also carries the two font terms the scan cannot see
(the Fyne-embedded fonts are not part of the vendor tree). After refreshing Source1, run
`go_vendor_license report` by hand and compare with the tag.

## Licences

MIT for the code. The long expression in `License:` is the go-vendor-tools result for the vendor
archive; `OFL-1.1`, `Bitstream-Vera` and `LicenseRef-Fedora-Public-Domain` cover the fonts Fyne
embeds in the GUI binary (Noto Sans and Inter are OFL-1.1, DejaVu Sans Mono for Powerline is
Bitstream Vera with public-domain DejaVu changes). The build sets the `no_emoji` build tag, so the
EmojiOne Color font (CC-BY-4.0) is not embedded.

#!/bin/sh
# Builds a .deb and a .tar.gz in dist/ from build/bin/ResistanceScope (from `wails build -tags webkit2_41`).
# The app uses the system's WebKitGTK instead of bundling a browser, so the .deb declares it as a dependency.
set -eu
cd "$(dirname "$0")/.."
version="${1:?usage: package-linux.sh <version>}"
bin="build/bin/ResistanceScope"
[ -x "$bin" ] || { echo "missing $bin: run wails build first" >&2; exit 1; }
mkdir -p dist
pkg="resistancescope_${version}_amd64"
root="$(mktemp -d)/$pkg"
install -Dm755 "$bin" "$root/usr/bin/resistancescope"
install -Dm644 build/appicon.png "$root/usr/share/icons/hicolor/512x512/apps/resistancescope.png"
install -Dm644 THIRD-PARTY-NOTICES.md "$root/usr/share/doc/resistancescope/THIRD-PARTY-NOTICES.md"
install -Dm644 /dev/stdin "$root/usr/share/applications/resistancescope.desktop" <<DESK
[Desktop Entry]
Type=Application
Name=ResistanceScope
Comment=Offline, educational explorer for antibiotic-resistance genes
Exec=resistancescope
Icon=resistancescope
Categories=Education;Science;
Terminal=false
DESK
install -d "$root/DEBIAN"
cat > "$root/DEBIAN/control" <<CTRL
Package: resistancescope
Version: $version
Architecture: amd64
Maintainer: reeper316099
Depends: libgtk-3-0, libwebkit2gtk-4.1-0
Section: science
Priority: optional
Description: Offline, educational explorer for antibiotic-resistance genes
 Counts come from public sequence databases; not for clinical decisions.
CTRL
dpkg-deb --build --root-owner-group "$root" "dist/$pkg.deb"
tar -C "$(dirname "$root")" -czf "dist/ResistanceScope-$version-linux-amd64.tar.gz" --transform "s,^$pkg/usr/bin/resistancescope,ResistanceScope," "$pkg/usr/bin/resistancescope" "$pkg/usr/share/doc"
ls -l dist

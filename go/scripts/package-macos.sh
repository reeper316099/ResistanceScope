#!/bin/sh
# Turns build/bin/ResistanceScope.app (from `wails build -platform darwin/universal`) into a DMG and a ZIP in dist/.
# The app is only ad-hoc signed (no Apple Developer certificate is configured), so macOS asks the user to approve it
# the first time; see the README, "Unsigned apps".
set -eu
cd "$(dirname "$0")/.."
version="${1:?usage: package-macos.sh <version>}"
app="build/bin/ResistanceScope.app"
[ -d "$app" ] || { echo "missing $app: run wails build first" >&2; exit 1; }
mkdir -p dist
name="ResistanceScope-$version-mac-universal"
# Notices travel with the app (required by the libraries' licences).
cp THIRD-PARTY-NOTICES.md "$app/Contents/Resources/THIRD-PARTY-NOTICES.md"
codesign --force --deep --sign - "$app"
codesign --verify --deep --strict "$app"
stage="$(mktemp -d)"
cp -R "$app" "$stage/"
ln -s /Applications "$stage/Applications"
rm -f "dist/$name.dmg" "dist/$name.zip"
hdiutil create -quiet -volname "ResistanceScope $version" -srcfolder "$stage" -ov -format UDZO "dist/$name.dmg"
ditto -c -k --keepParent "$app" "dist/$name.zip"
rm -rf "$stage"
ls -l dist

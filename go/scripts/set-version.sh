#!/bin/sh
# Writes a release version (e.g. 1.2.3, without a leading "v") into wails.json so the installers carry it.
set -eu
cd "$(dirname "$0")/.."
v="${1#v}"
case "$v" in
  [0-9]*.[0-9]*.[0-9]*) ;;
  *) echo "usage: set-version.sh 1.2.3" >&2; exit 2 ;;
esac
sed -i.bak "s/\"productVersion\": \"[^\"]*\"/\"productVersion\": \"$v\"/" wails.json && rm -f wails.json.bak
grep -n productVersion wails.json

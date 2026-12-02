#!/bin/sh
# Copies the repository's data/ folder into the Go package that embeds it. Run before building or testing.
# (Plain cp, so it also works on the Windows CI runner, which has no rsync.)
set -eu
cd "$(dirname "$0")/.."
mkdir -p embeddata/data
find embeddata/data -mindepth 1 ! -name .gitkeep -exec rm -rf {} + 2>/dev/null || true
cp -R ../data/. embeddata/data/
echo "synced $(find embeddata/data -name '*.json' | wc -l | tr -d ' ') data files"

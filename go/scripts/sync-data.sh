#!/bin/sh
# Copies the repository's data/ folder into the Go package that embeds it. Run before building or testing.
set -eu
cd "$(dirname "$0")/.."
rsync -a --delete --exclude .gitkeep ../data/ embeddata/data/
echo "synced $(find embeddata/data -name '*.json' | wc -l | tr -d ' ') data files"

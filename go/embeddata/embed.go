// Package embeddata embeds the shipped data files (manifest.json, index.json, organisms/*.json) into the
// binary. The data/ folder inside this package is a build-time copy of the repository's data/ folder:
// run go/scripts/sync-data.sh first (CI and the release workflow do).
package embeddata

import (
	"embed"
	"io/fs"
)

//go:embed all:data
var files embed.FS

// Data returns the data files rooted at data/.
func Data() fs.FS {
	sub, err := fs.Sub(files, "data")
	if err != nil {
		panic(err)
	}
	return sub
}

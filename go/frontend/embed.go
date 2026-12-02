// Package frontend embeds the web page (plain HTML, CSS and JavaScript: no bundler, no Node).
package frontend

import (
	"embed"
	"io/fs"
)

//go:embed all:web
var files embed.FS

// Web returns the page files rooted at web/.
func Web() fs.FS {
	sub, err := fs.Sub(files, "web")
	if err != nil {
		panic(err)
	}
	return sub
}

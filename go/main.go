// ResistanceScope (Go edition): an offline, educational explorer for antibiotic-resistance genes.
package main

import (
	"embed"
	"log"
	"os"
	"time"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	app := &App{start: time.Now()}
	err := wails.Run(&options.App{
		Title:     "ResistanceScope",
		Width:     1280,
		Height:    800,
		MinWidth:  1000,
		MinHeight: 700,
		// RS_BACKGROUND=1 keeps the window hidden so automated runs never steal focus.
		StartHidden: os.Getenv("RS_BACKGROUND") == "1",
		AssetServer: &assetserver.Options{Assets: assets},
		OnStartup:   app.startup,
		Bind:        []interface{}{app},
	})
	if err != nil {
		log.Fatal(err)
	}
}

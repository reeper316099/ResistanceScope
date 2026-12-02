// ResistanceScope (Go edition): an offline, educational explorer for antibiotic-resistance genes.
package main

import (
	"context"
	"log"
	"os"
	"path/filepath"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/logger"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/mac"
	wruntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/reeper316099/ResistanceScope/go/core"
	"github.com/reeper316099/ResistanceScope/go/embeddata"
	"github.com/reeper316099/ResistanceScope/go/frontend"
	"github.com/reeper316099/ResistanceScope/go/shell"
)

// Version is set at build time with -ldflags "-X main.Version=...".
var Version = "0.2.0-dev"

// nativeDialogs implements shell.Dialogs with the operating system's own dialogs.
type nativeDialogs struct{ ctx context.Context }

func (d *nativeDialogs) SaveFile(name, kind string) (string, error) {
	filter := wruntime.FileFilter{DisplayName: "CSV", Pattern: "*.csv"}
	if kind == "png" {
		filter = wruntime.FileFilter{DisplayName: "PNG image", Pattern: "*.png"}
	}
	opts := wruntime.SaveDialogOptions{DefaultFilename: name, Filters: []wruntime.FileFilter{filter}, CanCreateDirectories: true}
	if home, err := os.UserHomeDir(); err == nil {
		opts.DefaultDirectory = filepath.Join(home, "Downloads")
	}
	// The user always picks the destination in the native dialog; we never write silently.
	path, err := wruntime.SaveFileDialog(d.ctx, opts)
	if err != nil {
		return "", err
	}
	if path == "" {
		return "", shell.ErrCancelled
	}
	return path, nil
}

func (d *nativeDialogs) OpenURL(url string) error {
	wruntime.BrowserOpenURL(d.ctx, url)
	return nil
}

func stateFile() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "ResistanceScope", "window-state.json")
}

func main() {
	dialogs := &nativeDialogs{}
	api, err := shell.NewApi(core.NewStore(embeddata.Data()), dialogs, Version, os.Getenv("RS_METRICS") == "1")
	if err != nil {
		log.Fatalf("The app's data could not be loaded: %v\n(Did you run go/scripts/sync-data.sh before building?)", err)
	}

	// RS_BACKGROUND=1 keeps the window hidden so automated runs never steal focus.
	background := os.Getenv("RS_BACKGROUND") == "1"
	state := shell.LoadWindowState(stateFile())
	var ctx context.Context

	err = wails.Run(&options.App{
		Title:            "ResistanceScope",
		Width:            state.Width,
		Height:           state.Height,
		MinWidth:         shell.MinWidth,
		MinHeight:        shell.MinHeight,
		StartHidden:      background,
		WindowStartState: startState(state),
		LogLevel:         logger.ERROR,
		// One asset handler for everything: read-only, strict CSP, no data folder exposed.
		AssetServer: &assetserver.Options{Handler: shell.AssetHandler(frontend.Web())},
		Menu:        buildMenu(func(action string) { wruntime.EventsEmit(ctx, "rs:menu", action) }, func(url string) { api.OpenExternal(url) }, func() { wruntime.Quit(ctx) }),
		OnStartup: func(c context.Context) {
			ctx = c
			dialogs.ctx = c
		},
		OnBeforeClose: func(c context.Context) bool {
			w, h := wruntime.WindowGetSize(c)
			max := wruntime.WindowIsMaximised(c)
			if max { // keep the last normal size
				w, h = state.Width, state.Height
			}
			shell.SaveWindowState(stateFile(), shell.WindowState{Width: w, Height: h, Maximised: max})
			return false
		},
		SingleInstanceLock: &options.SingleInstanceLock{
			UniqueId: "com.reeper316099.resistancescope",
			OnSecondInstanceLaunch: func(options.SecondInstanceData) {
				if !background && ctx != nil {
					wruntime.WindowUnminimise(ctx)
					wruntime.WindowShow(ctx)
				}
			},
		},
		Mac: &mac.Options{
			About: &mac.AboutInfo{Title: "ResistanceScope", Message: "Offline, educational explorer for antibiotic-resistance genes.\nNot for clinical use."},
		},
		Bind: []interface{}{api},
	})
	if err != nil {
		log.Fatal(err)
	}
}

func startState(s shell.WindowState) options.WindowStartState {
	if s.Maximised {
		return options.Maximised
	}
	return options.Normal
}

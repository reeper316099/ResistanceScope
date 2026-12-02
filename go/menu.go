package main

import (
	"runtime"

	"github.com/wailsapp/wails/v2/pkg/menu"
	"github.com/wailsapp/wails/v2/pkg/menu/keys"
)

const githubURL = "https://github.com/reeper316099/ResistanceScope"

// buildMenu creates the native menu. Items that need the page send a fixed action name (the page only
// accepts names from its own list); help links go through the Go allowlist.
func buildMenu(send func(action string), open func(url string), quit func()) *menu.Menu {
	act := func(a string) menu.Callback { return func(*menu.CallbackData) { send(a) } }
	link := func(u string) menu.Callback { return func(*menu.CallbackData) { open(u) } }

	m := menu.NewMenu()
	if runtime.GOOS == "darwin" {
		m.Append(menu.AppMenu())
	}
	file := m.AddSubmenu("File")
	file.AddText("Export CSV…", keys.CmdOrCtrl("e"), act("export-csv"))
	file.AddText("Export PNG…", keys.Combo("e", keys.CmdOrCtrlKey, keys.ShiftKey), act("export-png"))
	if runtime.GOOS != "darwin" {
		file.AddSeparator()
		file.AddText("Quit", keys.CmdOrCtrl("q"), func(*menu.CallbackData) { quit() })
	}
	if runtime.GOOS == "darwin" {
		m.Append(menu.EditMenu()) // copy and paste shortcuts need the standard Edit menu on macOS
	}
	view := m.AddSubmenu("View")
	view.AddText("Search", keys.CmdOrCtrl("k"), act("focus-search"))
	view.AddSeparator()
	view.AddText("Organism view", keys.CmdOrCtrl("1"), act("view-organism"))
	view.AddText("Gene view", keys.CmdOrCtrl("2"), act("view-gene"))
	view.AddText("Drug class view", keys.CmdOrCtrl("3"), act("view-drug-class"))
	view.AddText("Overview", keys.CmdOrCtrl("4"), act("view-overview"))
	view.AddSeparator()
	view.AddText("Back", keys.OptionOrAlt("left"), act("history-back"))
	view.AddText("Forward", keys.OptionOrAlt("right"), act("history-forward"))
	view.AddSeparator()
	view.AddText("Toggle Dark Mode", keys.CmdOrCtrl("d"), act("toggle-dark-mode"))

	help := m.AddSubmenu("Help")
	help.AddText("About ResistanceScope", nil, act("about"))
	help.AddText("Data sources", nil, link(githubURL+"/blob/main/DATA-SOURCES.md"))
	help.AddText("GitHub repository", nil, link(githubURL))
	help.AddText("Report an issue", nil, link(githubURL+"/issues"))
	return m
}

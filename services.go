package main

import (
	"os"
	"path/filepath"

	"relay/modules/finder"
)

// services are Relay's items of the Services menu, held for as long as the
// app runs.
var services finder.Services

// startServices takes the folders of the Services menu.
func startServices() {
	sv, err := finder.NewServices()
	if err != nil {
		return // the rest of Relay needs none
	}
	services = sv
	sv.Start(openFolders)
}

// lastWindow is the window used last, or a new one when none is open.
func lastWindow() *window {
	if w := lastFront; w != nil && windows[w.win] != nil && !w.isQuick() {
		return w
	}
	if open := ordinary(); len(open) > 0 {
		return open[0]
	}
	return newWindow()
}

// openFolders opens a tab at each of the folders, or a project for it, in
// the window used last.
func openFolders(kind string, folders []string) {
	w := lastWindow()
	w.win.Show()
	w.win.Focus()
	w.win.Update(func() {
		for _, dir := range folders {
			if info, err := os.Stat(dir); err == nil && !info.IsDir() {
				dir = filepath.Dir(dir)
			}
			if kind == "project" {
				w.newTab(w.addProject(dir))
			} else {
				w.newTabAt(nil, dir)
			}
		}
	})
}
